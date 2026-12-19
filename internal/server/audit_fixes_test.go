package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type zeroGroupBillingCloud struct {
	featureStubCloud
	details []cloud.BillingDetail
}

func (c *zeroGroupBillingCloud) GetBillingDetails(context.Context, string, string, string) ([]cloud.BillingDetail, error) {
	return c.details, nil
}

func TestV1InstanceActionParsesInt64AccountID(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-v1", GroupKey: "g1", MaxTraffic: 200,
		InstanceStatus: "Running", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	rawKey, _, err := st.CreateAPIKey("ctrl", "read,control")
	if err != nil {
		t.Fatal(err)
	}
	fc := &featureStubCloud{}
	srv := New(st, t.TempDir(), "", "tok", fc)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/instances/"+strconv.FormatInt(accs[0].ID, 10)+"/action", bytes.NewBufferString(`{"action":"stop"}`))
	req.Header.Set("Authorization", "Bearer "+rawKey)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/v1/instances/{id}/action, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSaveIntegrationsOmittingSecretPreservesStoredSecret(t *testing.T) {
	srv, st := logsTestServer(t)
	if err := srv.saveConfig(map[string]any{
		"Ddns":         map[string]any{"provider": "dnspod", "dnspod": map[string]any{"id": "id1", "secret": "keep-me-dns"}},
		"RemoteBackup": map[string]any{"provider": "webdav", "user": "u1", "secret": "keep-me-bkp", "password": "keep-me-pass", "url": "https://example.invalid/b", "time": "03:00"},
	}); err != nil {
		t.Fatal(err)
	}
	// Partial update omitting secret/password fields while keeping same account/user must preserve stored secrets.
	if err := srv.saveConfig(map[string]any{
		"Ddns":         map[string]any{"provider": "dnspod", "dnspod": map[string]any{"id": "id1"}},
		"RemoteBackup": map[string]any{"provider": "webdav", "user": "u1", "url": "https://example.invalid/b", "time": "04:00"},
	}); err != nil {
		t.Fatal(err)
	}
	gotDNS, _ := st.OpenSecret(st.GetSetting("ddns_secret_dnspod", ""))
	gotBkp, _ := st.OpenSecret(st.GetSetting("backup_secret", ""))
	gotPwd, _ := st.OpenSecret(st.GetSetting("backup_password", ""))
	if gotDNS != "keep-me-dns" || gotBkp != "keep-me-bkp" || gotPwd != "keep-me-pass" {
		t.Fatalf("omitted secrets were wiped: dns=%q bkp=%q pwd=%q", gotDNS, gotBkp, gotPwd)
	}
}

func TestOperationLockedRejectsControlRebootModifyBandwidth(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-lock", GroupKey: "g1", MaxTraffic: 200,
		InstanceStatus: "Releasing", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	srv := New(st, t.TempDir(), "", "tok", &featureStubCloud{})

	for _, fn := range []struct {
		name string
		run  func(w http.ResponseWriter)
	}{
		{"control", func(w http.ResponseWriter) { srv.control(w, map[string]any{"accountId": accs[0].ID, "action": "start"}) }},
		{"reboot", func(w http.ResponseWriter) { srv.rebootInstance(w, map[string]any{"accountId": accs[0].ID}) }},
		{"modifyBandwidth", func(w http.ResponseWriter) { srv.modifyBandwidth(w, map[string]any{"accountId": accs[0].ID, "bandwidth": 50}) }},
	} {
		rec := httptest.NewRecorder()
		fn.run(rec)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s expected 409 for Releasing instance, got %d: %s", fn.name, rec.Code, rec.Body.String())
		}
	}
}

func TestBillDetailsWorksForZeroInstanceAccountGroup(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("enable_billing", "1")
	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "empty-g", AccessKeyID: "ak", AccessKeySecret: "sk",
		RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200,
	}}); err != nil {
		t.Fatal(err)
	}
	cli := &zeroGroupBillingCloud{
		details: []cloud.BillingDetail{{ProductName: "EIP", Currency: "USD", Amount: 0.25}},
	}
	srv := New(st, t.TempDir(), "", "tok", cli)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/index.php?action=get_bill_details", nil)
	srv.billDetails(rec, req, map[string]any{"group_key": "empty-g", "days": 1})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for zero-instance account group bill details, got %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["success"] != true {
		t.Fatalf("unexpected bill details response: %+v", out)
	}
}

func TestBackupExportImportPreservesWhitespacePassword(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetAdminPassword("admin1234")
	httpSrv := httptest.NewServer(New(st, t.TempDir(), "", "tok", nil).Handler())
	defer httpSrv.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	loginResp, _ := client.Post(httpSrv.URL+"/index.php?action=login", "application/json", bytes.NewBufferString(`{"password":"admin1234"}`))
	csrf := loginResp.Header.Get("X-CSRF-Token")
	loginResp.Body.Close()

	spacedPass := "  spaced-pass-123  "
	payload, _ := json.Marshal(map[string]string{"password": spacedPass})
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/index.php?action=create_backup", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	bkp, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create_backup failed: %d", resp.StatusCode)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("password", spacedPass)
	part, _ := mw.CreateFormFile("backup", "b.ecsbkp")
	_, _ = part.Write(bkp)
	mw.Close()

	rReq, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/index.php?action=restore_backup", &buf)
	rReq.Header.Set("Content-Type", mw.FormDataContentType())
	rReq.Header.Set("X-CSRF-Token", csrf)
	rResp, err := client.Do(rReq)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rResp.Body)
	rResp.Body.Close()
	if rResp.StatusCode != http.StatusOK {
		t.Fatalf("restore_backup failed with exact whitespace password: %d %s", rResp.StatusCode, string(body))
	}
}
