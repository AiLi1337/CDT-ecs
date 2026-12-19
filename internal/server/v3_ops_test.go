package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func newV3TestServer(t *testing.T, handler http.HandlerFunc) (*Server, *http.Cookie, func()) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAdminPassword("TestPass123!"); err != nil {
		t.Fatal(err)
	}
	var ts *httptest.Server
	var svc *cloud.Service
	if handler != nil {
		ts = httptest.NewServer(handler)
		svc = cloud.NewRPCService("LTAI5tTestV3Key00", "SecretV3TestKey00", "cn-hongkong")
		for _, cli := range []*cloud.RPCClient{svc.ECS, svc.VPC, svc.EIP, svc.CMS, svc.CDT, svc.BSS} {
			cli.Endpoint = ts.URL + "/"
			cli.HTTPClient = ts.Client()
		}
	}
	srv := &Server{Store: st, DataDir: dir, Cloud: svc}
	if err := st.CreateSession("test-sess-v3", "test-csrf-v3", time.Hour); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "ecs_session", Value: "test-sess-v3"}
	cleanup := func() {
		if ts != nil {
			ts.Close()
		}
		_ = st.Close()
	}
	return srv, cookie, cleanup
}

func doAPIJSON(t *testing.T, srv *Server, cookie *http.Cookie, action string, payload map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api?action="+action, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "test-csrf-v3")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestV3CloudAssistantOptInAndWhitelistSecurity(t *testing.T) {
	srv, cookie, cleanup := newV3TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("Action") == "" {
			_ = r.ParseForm()
			q = r.Form
		}
		switch q.Get("Action") {
		case "RunCommand":
			_, _ = w.Write([]byte(`{"RequestId":"r1","InvokeId":"t-hz01","CommandId":"c-hz01"}`))
		case "DescribeInvocationResults":
			_, _ = w.Write([]byte(`{"Invocation":{"InvocationResults":{"InvocationResult":[{"InvokeId":"t-hz01","InstanceId":"i-ca1","InvocationStatus":"Success","ExitCode":0,"Output":"dXAgMSBkYXk="}]}}}`))
		default:
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		}
	})
	defer cleanup()

	_ = srv.Store.UpsertAccount(app.Account{
		AccessKeyID: "LTAI5tTestV3Key00", AccessKeySecret: "SecretV3TestKey00",
		RegionID: "cn-hongkong", InstanceID: "i-ca1", InstanceName: "ca-box", InstanceStatus: "Running",
	})
	accs, _ := srv.Store.LoadAccounts(false)
	id := accs[0].ID

	// 1. Must be rejected when cloud_assistant_enabled is OFF (default).
	code, _ := doAPIJSON(t, srv, cookie, "cloud_assistant_exec", map[string]any{"accountId": id, "template": "diag_readonly"})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 when cloud assistant disabled, got %d", code)
	}

	// 2. Enable opt-in -> arbitrary template MUST still be rejected!
	_ = srv.Store.SetSetting("cloud_assistant_enabled", "1")
	code, _ = doAPIJSON(t, srv, cookie, "cloud_assistant_exec", map[string]any{"accountId": id, "template": "rm -rf /"})
	if code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-whitelist template, got %d", code)
	}

	// 3. Built-in whitelist template succeeds and decodes output!
	code, out := doAPIJSON(t, srv, cookie, "cloud_assistant_exec", map[string]any{"accountId": id, "template": "diag_readonly"})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("expected 200 for diag_readonly, got %d %+v", code, out)
	}
}

func TestV3SecurityGroupJITRuleAndMetricsFallback(t *testing.T) {
	var sawAuth, sawRevoke bool
	srv, cookie, cleanup := newV3TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch q.Get("Action") {
		case "DescribeSecurityGroupAttribute":
			_, _ = w.Write([]byte(`{"Permissions":{"Permission":[{"SecurityGroupRuleId":"sgr-1","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"0.0.0.0/0","Policy":"Accept","Priority":"1"},{"SecurityGroupRuleId":"sgr-2","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"203.0.113.5/32","Policy":"Accept","Priority":"1"}]}}`))
		case "AuthorizeSecurityGroup":
			sawAuth = true
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		case "RevokeSecurityGroup":
			sawRevoke = true
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		default:
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		}
	})
	defer cleanup()

	_ = srv.Store.UpsertAccount(app.Account{
		AccessKeyID: "LTAI5tTestV3Key00", AccessKeySecret: "SecretV3TestKey00",
		RegionID: "cn-hongkong", InstanceID: "i-sg1", InstanceStatus: "Running", SecurityGroupID: "sg-1",
	})
	accs, _ := srv.Store.LoadAccounts(false)
	id := accs[0].ID

	// GET rules flags 0.0.0.0/0 on port 22 as riskyPublic.
	code, out := doAPIJSON(t, srv, cookie, "get_security_group_rules", map[string]any{"accountId": id, "direction": "ingress"})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("get_security_group_rules failed: %d %+v", code, out)
	}
	rules := out["rules"].([]any)
	if len(rules) != 2 || rules[0].(map[string]any)["riskyPublic"] != true {
		t.Fatalf("expected 0.0.0.0/0 port 22 flagged riskyPublic, got %+v", rules)
	}

	// ADD temporary JIT rule (60 min) -> persists to sg_temp_rules.
	code, out = doAPIJSON(t, srv, cookie, "add_security_group_rule", map[string]any{
		"accountId": id, "direction": "ingress", "ipProtocol": "tcp", "portRange": "22", "cidr": "203.0.113.5/32", "ttlMinutes": 60,
	})
	if code != http.StatusOK || !sawAuth {
		t.Fatalf("add_security_group_rule failed: %d %+v", code, out)
	}
	temps, _ := srv.Store.ListSGTempRules(id)
	if len(temps) != 1 || temps[0].RuleID != "sgr-2" {
		t.Fatalf("expected sg_temp_rules persisted with ruleId sgr-2, got %+v", temps)
	}

	// REVOKE rule cleans both cloud & local temp rule.
	code, _ = doAPIJSON(t, srv, cookie, "revoke_security_group_rule", map[string]any{"accountId": id, "direction": "ingress", "ruleId": "sgr-2"})
	if code != http.StatusOK || !sawRevoke {
		t.Fatalf("revoke_security_group_rule failed: %d", code)
	}
	temps, _ = srv.Store.ListSGTempRules(id)
	if len(temps) != 0 {
		t.Fatalf("expected sg_temp_rules cleaned on revoke, got %+v", temps)
	}

	// Probe telemetry piggyback & get_instance_metrics fallback.
	probe, _ := srv.Store.EnsureProbeWithMode(id, "i-sg1", false, "cdt")
	month := app.BillingNow(time.Now()).Format("2006-01")
	pReq := httptest.NewRequest(http.MethodPost, "/api/probe/report", strings.NewReader(`{"month":"`+month+`","iface":"eth0","hostname":"node1","source":"procfs","tx_bytes":1048576,"rx_bytes":524288,"rate_bps":1000,"cpu_pct":18.5,"mem_pct":42.3,"disk_pct":31,"load1":0.45,"uptime_sec":86400}`))
	pReq.Header.Set("Authorization", "Bearer "+probe.Token)
	pRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK {
		t.Fatalf("probe report failed: %d %s", pRec.Code, pRec.Body.String())
	}
	code, mOut := doAPIJSON(t, srv, cookie, "get_instance_metrics", map[string]any{"accountId": id})
	if code != http.StatusOK {
		t.Fatalf("get_instance_metrics failed: %d %+v", code, mOut)
	}
	mData := mOut["data"].(map[string]any)
	if mData["source"] != "probe" || mData["cpuPct"] != 18.5 || mData["memPct"] != 42.3 {
		t.Fatalf("expected probe telemetry in metrics, got %+v", mData)
	}
}

func TestV3BackupDryRunPreviewAndSHA256Guard(t *testing.T) {
	srv, cookie, cleanup := newV3TestServer(t, nil)
	defer cleanup()
	_ = srv.Store.UpsertAccount(app.Account{AccessKeyID: "AK1", AccessKeySecret: "SK1", RegionID: "cn-hongkong", InstanceID: "i-bkp1"})

	// Create encrypted backup.
	raw, _ := json.Marshal(map[string]any{"password": "BackupPass123!"})
	req := httptest.NewRequest(http.MethodPost, "/api?action=create_backup", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "test-csrf-v3")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create_backup failed: %d %s", rec.Code, rec.Body.String())
	}
	blob := rec.Body.Bytes()

	// Upload to preview_backup (read-only dry-run).
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("password", "BackupPass123!")
	fw, _ := mw.CreateFormFile("backup", "test.ecsbkp")
	_, _ = io.Copy(fw, bytes.NewReader(blob))
	_ = mw.Close()

	preReq := httptest.NewRequest(http.MethodPost, "/api?action=preview_backup", &buf)
	preReq.Header.Set("Content-Type", mw.FormDataContentType())
	preReq.Header.Set("X-CSRF-Token", "test-csrf-v3")
	preReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	preReq.AddCookie(cookie)
	preRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(preRec, preReq)
	if preRec.Code != http.StatusOK {
		t.Fatalf("preview_backup failed: %d %s", preRec.Code, preRec.Body.String())
	}
	var preOut map[string]any
	_ = json.Unmarshal(preRec.Body.Bytes(), &preOut)
	data := preOut["data"].(map[string]any)
	if data["valid"] != true || data["archiveSha256"] == "" {
		t.Fatalf("expected valid preview with sha256, got %+v", data)
	}
}
