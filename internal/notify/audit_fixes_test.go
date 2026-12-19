package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestSyncDNSPodApexAtUpdateAndDeleteWithTTL(t *testing.T) {
	var createdTTL int64
	var createdSub string
	var deletedID uint64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := r.Header.Get("X-TC-Action")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeRecordList":
			if body["Subdomain"] != "@" {
				t.Errorf("expected Subdomain=@, got %v", body["Subdomain"])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Response": map[string]any{
					"RecordList": []map[string]any{
						{"RecordId": 9001, "Name": "@", "Type": "A", "Value": "198.51.100.1", "TTL": 600},
					},
				},
			})
		case "CreateRecord":
			createdSub, _ = body["SubDomain"].(string)
			createdTTL = int64(body["TTL"].(float64))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Response": map[string]any{"RecordId": 9002},
			})
		case "DeleteRecord":
			deletedID = uint64(body["RecordId"].(float64))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Response": map[string]any{"RequestId": "ok"},
			})
		default:
			t.Errorf("unexpected DNSPod action: %s", action)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	cli := &dnspodClient{secretID: "sid", secretKey: "skey", endpoint: srv.URL, httpCli: srv.Client()}
	if err := syncDNSPod(context.Background(), cli, "example.com", "@", []string{"198.51.100.2"}, 180); err != nil {
		t.Fatalf("syncDNSPod apex failed: %v", err)
	}
	if createdSub != "@" || createdTTL != 180 {
		t.Fatalf("unexpected CreateRecord sub=%q ttl=%d", createdSub, createdTTL)
	}
	if deletedID != 9001 {
		t.Fatalf("expected old apex RecordId 9001 deleted, got %d", deletedID)
	}
}

func TestSyncDNSPodSameIPUpdatesTTLInPlaceWithoutDuplicateCreate(t *testing.T) {
	created := 0
	modified := 0
	var modifiedTTL int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := r.Header.Get("X-TC-Action")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeRecordList":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Response": map[string]any{
					"RecordList": []map[string]any{
						{"RecordId": 55, "Name": "node", "Type": "A", "Value": "198.51.100.5", "TTL": 600},
					},
				},
			})
		case "CreateRecord":
			created++
			w.WriteHeader(400)
		case "ModifyRecord":
			modified++
			modifiedTTL = int64(body["TTL"].(float64))
			_ = json.NewEncoder(w).Encode(map[string]any{"Response": map[string]any{"RecordId": 55}})
		default:
			t.Errorf("unexpected DNSPod action: %s", action)
		}
	}))
	defer srv.Close()

	cli := &dnspodClient{secretID: "sid", secretKey: "skey", endpoint: srv.URL, httpCli: srv.Client()}
	// 1. Sub-600 TTL against 600s existing record must NOT fight free-tier floor or duplicate-create.
	if err := syncDNSPod(context.Background(), cli, "example.com", "node", []string{"198.51.100.5"}, 120); err != nil {
		t.Fatalf("sub-600 TTL sync failed: %v", err)
	}
	if created != 0 || modified != 0 {
		t.Fatalf("expected no duplicate create or free-tier floor fight, created=%d modified=%d", created, modified)
	}
	// 2. Raising TTL to 1200 must call ModifyRecord in place (never CreateRecord).
	if err := syncDNSPod(context.Background(), cli, "example.com", "node", []string{"198.51.100.5"}, 1200); err != nil {
		t.Fatalf("in-place TTL modify failed: %v", err)
	}
	if created != 0 || modified != 1 || modifiedTTL != 1200 {
		t.Fatalf("expected 1 in-place ModifyRecord(1200), created=%d modified=%d ttl=%d", created, modified, modifiedTTL)
	}
}

func TestWebhookSummaryVariableQuoteEscapingAndPresetOverride(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	var received map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = nil
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("invalid JSON payload sent by webhook: %v", err)
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	// 1. Custom template using #SUMMARY# with trailing quote in event value must produce valid JSON.
	err := WebhookEvent(context.Background(), EventConfig{
		WebhookEnabled: true,
		WebhookPreset:  "custom",
		WebhookURL:     srv.URL,
		WebhookMethod:  "POST",
		WebhookType:    "JSON",
		WebhookBody:    `{"title":"#TITLE#","summary":"#SUMMARY#"}`,
	}, Event{
		Title:   `Alert "High"`,
		Summary: `Node said "hi"`,
		Text:    "full text",
	})
	if err != nil {
		t.Fatalf("custom webhook failed: %v", err)
	}
	if received["title"] != `Alert "High"` || received["summary"] != `Node said "hi"` {
		t.Fatalf("unexpected custom webhook JSON: %#v", received)
	}

	// 2. Switching to built-in preset (wecom) must override stale custom WebhookBody.
	err = WebhookEvent(context.Background(), EventConfig{
		WebhookEnabled: true,
		WebhookPreset:  "wecom",
		WebhookURL:     srv.URL,
		WebhookBody:    `{"stale":"should-not-be-used"}`,
	}, Event{
		Title:   "Hello",
		Summary: "Sum",
		Text:    "WeCom Body",
	})
	if err != nil {
		t.Fatalf("wecom preset webhook failed: %v", err)
	}
	if received["msgtype"] != "text" {
		t.Fatalf("expected canonical wecom payload, got %#v", received)
	}
}
