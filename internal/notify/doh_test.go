package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVerifyDNSOverDoHDirectAndProxied(t *testing.T) {
	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{
				{"type": 1, "TTL": 120, "data": "203.0.113.11"},
				{"type": 1, "TTL": 60, "data": "203.0.113.22"},
			},
		})
	}))
	defer srv1.Close()

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Status": 0,
			"Answer": []map[string]any{
				{"type": 1, "TTL": 90, "data": "203.0.113.22"},
				{"type": 1, "TTL": 120, "data": "203.0.113.11"},
			},
		})
	}))
	defer srv2.Close()

	eps := []dohEndpoint{
		{Name: "MockAli", URL: srv1.URL},
		{Name: "MockCF", URL: srv2.URL},
	}

	// 1. Direct match (order-insensitive multi-IP)
	res, err := verifyDNSOverDoHWithEndpoints(context.Background(), srv1.Client(), eps, "hk.example.com", []string{"203.0.113.22", "203.0.113.11"}, false)
	if err != nil || !res.Propagated || len(res.Resolvers) != 2 || !res.Resolvers[0].Matched || !res.Resolvers[1].Matched {
		t.Fatalf("expected full propagation match, got %+v err=%v", res, err)
	}

	// 2. Direct mismatch
	resMismatch, err := verifyDNSOverDoHWithEndpoints(context.Background(), srv1.Client(), eps, "hk.example.com", []string{"198.51.100.99"}, false)
	if err != nil || resMismatch.Propagated {
		t.Fatalf("expected mismatch, got %+v err=%v", resMismatch, err)
	}

	// 3. Cloudflare proxied accepts non-empty edge A records
	resProxied, err := verifyDNSOverDoHWithEndpoints(context.Background(), srv1.Client(), eps, "hk.example.com", []string{"198.51.100.99"}, true)
	if err != nil || !resProxied.Propagated {
		t.Fatalf("expected proxied propagation=true, got %+v err=%v", resProxied, err)
	}
}
