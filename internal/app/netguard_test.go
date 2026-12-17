package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIsPublicRoutableIPBlocksMetadataAndPrivateRanges(t *testing.T) {
	blocked := []string{
		"0.0.0.0",
		"127.0.0.1",
		"10.0.0.1",
		"172.17.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.100.100.200",
		"100.64.0.1",
		"100.127.255.254",
		"::1",
		"fe80::1",
		"fd00::1",
		"::ffff:100.100.100.200",
		"::ffff:169.254.169.254",
		"::ffff:127.0.0.1",
	}
	for _, raw := range blocked {
		if IsPublicRoutableIP(net.ParseIP(raw)) {
			t.Fatalf("expected %s to be blocked as non-public IP", raw)
		}
	}

	allowed := []string{
		"8.8.8.8",
		"1.1.1.1",
		"203.0.113.10",
		"198.51.100.20",
		"2606:4700:4700::1111",
	}
	for _, raw := range allowed {
		if !IsPublicRoutableIP(net.ParseIP(raw)) {
			t.Fatalf("expected %s to be allowed as public IP", raw)
		}
	}
}

func TestSafeHTTPClientBlocksMetadataLoopbackAndRedirectDowngrades(t *testing.T) {
	SetAllowLoopbackForTest(false)

	client := NewSafeHTTPClient(2*time.Second, true)
	for _, target := range []string{
		"http://127.0.0.1:80/test",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://172.17.0.1:2375/containers/json",
		"http://[::ffff:100.100.100.200]/latest/meta-data/",
	} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		if _, err := client.Do(req); err == nil {
			t.Fatalf("expected SSRF target %s to be blocked", target)
		}
	}

	// Even when loopback is enabled for unit tests, cloud metadata 100.100.100.200 and 169.254.169.254 stay blocked
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://100.100.100.200/latest/meta-data/ram/security-credentials/", http.StatusFound)
	}))
	defer redirectSrv.Close()

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, redirectSrv.URL, nil)
	if _, err := client.Do(req); err == nil {
		t.Fatal("expected redirect to Alibaba Cloud metadata IP 100.100.100.200 to be blocked")
	}
}

func TestValidRegionIDAndRedactLogMessage(t *testing.T) {
	for _, okRegion := range []string{"cn-hongkong", "ap-southeast-1", "us-west-1", "cn-shanghai-finance-1"} {
		if !ValidRegionID(okRegion) {
			t.Fatalf("expected valid region %q", okRegion)
		}
	}
	for _, badRegion := range []string{"", "CN-HONGKONG", "evil.example/?x=", "user@evil.example#", "../etc", "cn hongkong"} {
		if ValidRegionID(badRegion) {
			t.Fatalf("expected malicious region %q to be rejected", badRegion)
		}
	}

	raw := `Post "https://api.telegram.org/bot123456789:AAH_super_secret_bot_token_99/getUpdates": AccessKeySecret=myaksecret123 token=ecsp_abcdef1234567890 key=ecsk_abcdef1234567890`
	redacted := RedactLogMessage(raw)
	for _, secret := range []string{"AAH_super_secret_bot_token_99", "myaksecret123", "ecsp_abcdef1234567890", "ecsk_abcdef1234567890"} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("secret %q leaked in redacted log: %s", secret, redacted)
		}
	}
}
