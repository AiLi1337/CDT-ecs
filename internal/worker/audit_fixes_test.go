package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/inventory"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type spotStopFallbackCloud struct {
	fakeCloud
	stopModes     []string
	forceFlags    []bool
	rejectEcoStop bool
	balance       float64
	monthlyCost   float64
	balanceCalls  int
	overviewCalls int
}

func (c *spotStopFallbackCloud) StopInstanceWithOptions(_ context.Context, _, _, mode string, forceStop bool) error {
	c.stopModes = append(c.stopModes, mode)
	c.forceFlags = append(c.forceFlags, forceStop)
	if c.rejectEcoStop && mode == "StopCharging" {
		return &cloud.APIError{Code: "OperationDenied.ChargeTypeViolation", Message: "Spot instance does not support StopCharging"}
	}
	c.stopped++
	return nil
}
func (c *spotStopFallbackCloud) RebootInstance(context.Context, string, string, bool) error { return nil }
func (c *spotStopFallbackCloud) ModifyBandwidth(context.Context, string, string, string, string, int) error {
	return nil
}
func (c *spotStopFallbackCloud) DescribeInstanceVncURL(context.Context, string, string) (string, error) {
	return "", nil
}
func (c *spotStopFallbackCloud) BlockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (c *spotStopFallbackCloud) UnblockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (c *spotStopFallbackCloud) WaitInstanceReady(context.Context, string, string, time.Duration) error {
	return nil
}
func (c *spotStopFallbackCloud) WaitEIPStatus(context.Context, string, string, string, time.Duration) error {
	return nil
}
func (c *spotStopFallbackCloud) GetAccountBalance(context.Context, string) (float64, string, error) {
	c.balanceCalls++
	return c.balance, "USD", nil
}
func (c *spotStopFallbackCloud) GetBillOverview(context.Context, string, string) (float64, string, error) {
	c.overviewCalls++
	return c.monthlyCost, "USD", nil
}

func TestStoppedInstanceCrossMonthNoCMSDataAutoStarts(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-roll", GroupKey: "g1", MaxTraffic: 200,
		InstanceStatus: "Stopped", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	cli := &fakeCloud{
		describeStatus: "Stopped",
		outboundErr:    cloud.ErrMetricNoData,
		cdtTraffic:     0,
	}
	w := &Worker{Store: st, Cloud: cli}
	day1 := time.Date(2026, 8, 1, 0, 15, 0, 0, app.BeijingLocation)
	w.processMonitorAccount(context.Background(), accs[0], day1, 95, "stop_and_notify", "KeepCharging", false, true, 60)
	if cli.started != 1 {
		t.Fatalf("expected Stopped instance with ErrMetricNoData on Day 1 to auto-start, started=%d", cli.started)
	}
}

func TestTrafficAndBudgetBreakerFallBackFromStopChargingToKeepCharging(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{"shutdown_mode": "StopCharging", "force_stop": "0", "notify_email_enabled": "0"})
	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		MaxTraffic: 200, MonthlyBudgetLimit: 10, BudgetAction: "stop_and_notify",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-spot", GroupKey: "g1", MaxTraffic: 200,
		InstanceStatus: "Running", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	cli := &spotStopFallbackCloud{rejectEcoStop: true, balance: 50, monthlyCost: 25}
	w := &Worker{Store: st, Cloud: cli}

	// 1. Traffic breaker fallback StopCharging -> KeepCharging.
	a1 := accs[0]
	_, acted, stopErr := w.stopAtLimit(context.Background(), cli, &a1, time.Now(), "StopCharging", false, "traffic")
	if stopErr != nil || !acted || a1.StoppedMode != "KeepCharging" {
		t.Fatalf("expected traffic stop fallback to KeepCharging, acted=%v mode=%s err=%v", acted, a1.StoppedMode, stopErr)
	}

	// 2. Budget breaker fallback StopCharging -> KeepCharging.
	_ = st.SetInstanceStatus(accs[0].ID, "Running")
	_ = st.SetGroupScheduleBlocked("g1", false)
	cli.stopModes = nil
	accs, _ = st.LoadAccounts(false)
	w.refreshBillingAccounts(context.Background(), accs, time.Now())
	if len(cli.stopModes) != 2 || cli.stopModes[0] != "StopCharging" || cli.stopModes[1] != "KeepCharging" {
		t.Fatalf("expected budget stop StopCharging->KeepCharging fallback, got modes=%v", cli.stopModes)
	}
}

func TestSharedPoolProbeConfirmsAndStopsNonProbedPeer(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200}}); err != nil {
		t.Fatal(err)
	}
	for _, iid := range []string{"i-probed", "i-peer"} {
		if err := st.UpsertAccount(app.Account{
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: iid, GroupKey: "g1", MaxTraffic: 200, InstanceStatus: "Running", CloudPresence: "present",
		}); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := st.LoadAccounts(false)
	var probed, peer app.Account
	for _, a := range accs {
		if a.InstanceID == "i-probed" {
			probed = a
		} else {
			peer = a
		}
	}
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")
	_, _ = st.EnsureProbe(probed.ID, probed.InstanceID, false)
	_, _ = st.RecordProbeReport(probed.ID, month, "eth0", "n1", "vnstat", 195*(1<<30), 0, 1000, now.Add(-15*time.Second))

	w := &Worker{Store: st}
	cli := &fakeCloud{cdtTraffic: 196}
	// First sample from peer A (or second report): peer B has NO probe of its own, yet confirm must approve stopping peer B!
	if !w.confirm(context.Background(), peer, cli, 195, 190, "探针", now) {
		t.Fatal("expected shared CDT pool probe from peer A to confirm stopping non-probed peer B")
	}
}

func TestDeleteInstancePreservesReleasingLockAndPassesForceStop(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-del", GroupKey: "g1", MaxTraffic: 200, InstanceStatus: "Releasing", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	cli := &spotStopFallbackCloud{fakeCloud: fakeCloud{describeStatus: "Running"}}
	w := &Worker{Store: st, Cloud: cli}

	job := &store.Job{EntityKey: strconv.FormatInt(accs[0].ID, 10), Payload: `{"accountId":1,"forceStop":true}`}
	if err := w.deleteInstance(context.Background(), job); err == nil {
		t.Fatal("expected retry error while waiting for instance to stop")
	}
	if len(cli.forceFlags) != 1 || !cli.forceFlags[0] {
		t.Fatalf("expected forceStop=true forwarded to StopInstanceWithOptions, got %v", cli.forceFlags)
	}
	reloaded, _ := st.Account(accs[0].ID, true)
	if reloaded.InstanceStatus != "Releasing" {
		t.Fatalf("expected local status to stay Releasing during delete stop wait, got %q", reloaded.InstanceStatus)
	}
}

type eipWizardAuditCloud struct {
	fakeCloud
	profile        app.EIPProfile
	allocOpts      []cloud.EIPAllocateOptions
	assocFailCount int
	released       []string
}

func (c *eipWizardAuditCloud) InspectEIPProfile(context.Context, string, string) (*app.EIPProfile, error) {
	cp := c.profile
	return &cp, nil
}
func (c *eipWizardAuditCloud) AllocateEIPWithProfile(_ context.Context, opts cloud.EIPAllocateOptions) (string, string, error) {
	c.allocOpts = append(c.allocOpts, opts)
	return "eip-new-1", "198.51.100.88", nil
}
func (c *eipWizardAuditCloud) AddCommonBandwidthPackageIP(context.Context, string, string, string) error {
	return nil
}
func (c *eipWizardAuditCloud) RemoveCommonBandwidthPackageIP(context.Context, string, string, string) error {
	return nil
}
func (c *eipWizardAuditCloud) AssociateEIP(context.Context, string, string, string) error {
	if c.assocFailCount > 0 {
		c.assocFailCount--
		return &cloud.APIError{Code: "IncorrectEipStatus", Message: "Current status of EIP is InUse"}
	}
	return nil
}
func (c *eipWizardAuditCloud) ReleaseEIP(_ context.Context, _, allocID string) error {
	c.released = append(c.released, allocID)
	return nil
}

func TestEIPReplacementPreservesChargeTypeIdempotentRetrySoftBreakerGuardAndRollbackManaged(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-eip", GroupKey: "g1", MaxTraffic: 200,
		PublicIPMode: "eip", EIPAllocationID: "eip-old-1", EIPAddress: "198.51.100.10", EIPManaged: false,
		InstanceStatus: "Running", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	cli := &eipWizardAuditCloud{
		profile: app.EIPProfile{
			AllocationID:       "eip-old-1",
			IPAddress:          "198.51.100.10",
			RegionID:           "cn-hongkong",
			ISP:                "BGP",
			InternetChargeType: "PayByBandwidth",
			ChargeType:         "PostPaid",
			Bandwidth:          "20",
			AllocBandwidth:     "20",
			InstanceID:         "i-eip",
		},
		assocFailCount: 1, // simulates IncorrectEipStatus on AssociateEIP retry
	}
	w := &Worker{Store: st, Cloud: cli}

	prev, err := w.PreviewEIPReplacement(context.Background(), accID)
	if err != nil || !prev.CanReplace {
		t.Fatalf("preview failed: %+v err=%v", prev, err)
	}

	// Soft-breaker guard on StartEIPReplacement even with a previously issued confirmToken!
	_ = st.SetSoftBreaker(accID, "eip_unbound", "{}")
	if _, err := w.StartEIPReplacement(context.Background(), accID, true, prev.ConfirmToken, true); err == nil {
		t.Fatal("expected StartEIPReplacement to reject instance under soft breaker")
	}
	_ = st.SetSoftBreaker(accID, "", "")

	// Execute replacement with PayByBandwidth & IncorrectEipStatus tolerance.
	task, err := w.StartEIPReplacement(context.Background(), accID, true, prev.ConfirmToken, true)
	if err != nil || task.State != "old_kept" {
		t.Fatalf("expected old_kept, got %+v err=%v", task, err)
	}
	if len(cli.allocOpts) != 1 || cli.allocOpts[0].InternetChargeType != "PayByBandwidth" {
		t.Fatalf("expected InternetChargeType=PayByBandwidth preserved, got %+v", cli.allocOpts)
	}

	// Rollback must restore original eip_managed=false!
	rb, err := w.RollbackEIPReplacement(context.Background(), accID, true)
	if err != nil || rb.State != "rolled_back" {
		t.Fatalf("expected rolled_back, got %+v err=%v", rb, err)
	}
	after, _ := st.Account(accID, false)
	if after.EIPManaged {
		t.Fatal("expected rollback to restore original eip_managed=false")
	}

	// Failed task during switching (before instance switched to new EIP) must reject ReleaseRetainedOldEIP.
	failedTask, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       accID,
		InstanceID:      "i-eip",
		RegionID:        "cn-hongkong",
		State:           "failed",
		OldAllocationID: "eip-old-1",
		OldIP:           "198.51.100.10",
		NewAllocationID: "eip-new-2",
		NewIP:           "198.51.100.99",
		Steps:           []app.EIPStep{{Stage: "switching", Status: "error", Message: "associate failed"}},
	}, nil)
	if err != nil || failedTask == nil {
		t.Fatalf("create failed task: %v", err)
	}
	if _, err := w.ReleaseRetainedOldEIP(context.Background(), accID, true); err == nil {
		t.Fatal("expected ReleaseRetainedOldEIP to reject failed switching task where old EIP is still bound")
	}
}

func TestDailySummarySupportsBarkAndUsesBeijingTimezone(t *testing.T) {
	barkCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		barkCalled = true
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "message": "success"})
	}))
	defer srv.Close()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	encKey, _ := st.Seal("bark-device-key")
	_ = st.SetSettings(map[string]string{
		"notify_email_enabled":   "0",
		"notify_daily_enabled":   "1",
		"notify_daily_time":      "09:00",
		"notify_bark_enabled":    "1",
		"notify_bark_url":        srv.URL,
		"notify_bark_device_key": encKey,
	})
	w := &Worker{Store: st}
	// 01:30 UTC == 09:30 Beijing Time: must fire even when host clock is UTC!
	utcTime := time.Date(2026, 8, 15, 1, 30, 0, 0, time.UTC)
	w.runDailyTrafficSummary(context.Background(), utcTime)
	if !barkCalled {
		t.Fatal("expected daily summary to dispatch to Bark at 09:30 CST (01:30 UTC)")
	}
	if got := st.GetSetting(dailyTrafficLastDate, ""); got != "2026-08-14" {
		t.Fatalf("expected reportDate 2026-08-14, got %q", got)
	}
}

func TestDDNSDryRunCutKeyAndRoundRobinPeerSync(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{"ddns_enabled": "1", "ddns_domain": "example.com"})
	for i, ip := range []string{"198.51.100.1", "198.51.100.2"} {
		_ = st.UpsertAccount(app.Account{
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-" + strconv.Itoa(i), GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: ip, CloudPresence: "present",
		})
	}
	accs, _ := st.LoadAccounts(false)
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "rr", Enabled: true, Mode: "balance",
		DomainRecord: "rr.example.com", DNSMode: "round_robin",
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1}, {AccountID: accs[1].ID, Priority: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", time.Now())

	var calls [][]string
	w := &Worker{Store: st, SyncDNSFunc: func(_ context.Context, _ string, ips []string, _ bool) error {
		calls = append(calls, append([]string(nil), ips...))
		return nil
	}}

	// 1. Dry-run must NOT call DNS sync.
	_ = st.SetSetting("dry_run", "1")
	_ = w.SyncBoundDNSForAccount(context.Background(), accs[1], true, false)
	if len(calls) != 0 {
		t.Fatalf("expected DryRun to suppress DNS sync, got %+v", calls)
	}
	_ = st.SetSetting("dry_run", "0")

	// 2. Active cutKey handoff window must NOT overwrite shared domain.
	_ = st.SetSetting(cutKey(rg.ID), "1")
	_ = w.SyncBoundDNSForAccount(context.Background(), accs[1], true, false)
	if len(calls) != 0 {
		t.Fatalf("expected cutKey to suppress DNS overwrite, got %+v", calls)
	}
	_ = st.SetSetting(cutKey(rg.ID), "")

	// 3. Non-active round_robin peer IP change must sync BOTH running IPs!
	accs[1].PublicIP = "198.51.100.99"
	_ = w.SyncBoundDNSForAccount(context.Background(), accs[1], true, false)
	if len(calls) != 1 || len(calls[0]) != 2 || calls[0][0] != "198.51.100.1" || calls[0][1] != "198.51.100.99" {
		t.Fatalf("expected round_robin sync with both peer IPs, got %+v", calls)
	}
}

func TestEmptyAccountGroupRefreshesBilling(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveGroups([]app.AccountGroup{
		{
			GroupKey: "empty-grp", AccessKeyID: "ak-empty", AccessKeySecret: "sk-empty",
			RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200,
		},
		{
			GroupKey: "empty-cn", AccessKeyID: "ak-china", AccessKeySecret: "sk-china",
			RegionID: "cn-hangzhou", SiteType: "china", MaxTraffic: 200,
		},
	}); err != nil {
		t.Fatal(err)
	}
	cli := &spotStopFallbackCloud{balance: 18.5, monthlyCost: 4.2}
	w := &Worker{Store: st, Cloud: cli}
	w.refreshBillingAccounts(context.Background(), nil, time.Now())
	if cli.balanceCalls != 2 || cli.overviewCalls != 2 {
		t.Fatalf("expected both empty groups refreshed once, balanceCalls=%d overviewCalls=%d", cli.balanceCalls, cli.overviewCalls)
	}
	cached, ok := st.GetSharedBillingCache("ak-empty|international", "balance", "", time.Hour)
	if !ok || numberValue(cached["balance"]) != 18.5 {
		t.Fatalf("expected shared balance cache populated for international empty group, got %+v ok=%v", cached, ok)
	}
	cachedCN, okCN := st.GetSharedBillingCache("ak-china|china", "balance", "", time.Hour)
	if !okCN || numberValue(cachedCN["balance"]) != 18.5 {
		t.Fatalf("expected shared balance cache populated under ak-china|china, got %+v ok=%v", cachedCN, okCN)
	}
}

func TestCreateECSUsesTaskRegionID(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200}})
	p := map[string]any{"accountGroupKey": "g1", "regionId": "ap-southeast-1", "instanceType": "ecs.test", "zoneId": "z1", "imageId": "img", "publicIpMode": "ecs_public_ip", "systemDiskSize": 40}
	_ = st.CreateTask("task-reg", "prev", "g1", "ap-southeast-1", "ecs.test", p)
	_ = st.EnqueueJob("task-reg", "create_ecs", "task-reg", p)
	job, _ := st.ClaimJob(time.Minute)
	if err := (&Worker{Store: st, Cloud: &fakeCloud{}}).execute(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	if len(accs) != 1 || accs[0].RegionID != "ap-southeast-1" {
		t.Fatalf("expected persisted account RegionID=ap-southeast-1, got %+v", accs)
	}
}

type publicNetEmptyCloud struct {
	fakeCloud
}

func (c *publicNetEmptyCloud) DescribeInstancePublicNetworks(context.Context, string, []string) (map[string]cloud.InstancePublicNetwork, error) {
	return map[string]cloud.InstancePublicNetwork{}, nil
}

func TestSoftBreakerEIPManagedPreservedAcrossReconcileAndRecover(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	grp := app.AccountGroup{GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200}
	_ = st.SaveGroups([]app.AccountGroup{grp})
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-sb", GroupKey: "g1", MaxTraffic: 200,
		PublicIPMode: "eip", EIPAllocationID: "eip-m1", EIPAddress: "198.51.100.77", EIPManaged: true,
		InstanceStatus: "Running", CloudPresence: "present",
	})
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]
	cli := &publicNetEmptyCloud{
		fakeCloud: fakeCloud{
			inventoryInstances: []cloud.Instance{{ID: "i-sb", Status: "Running"}},
		},
	}
	w := &Worker{Store: st, Cloud: cli}
	if _, acted, err := w.executeProtectionAction(context.Background(), cli, &acc, time.Now(), "unbind_eip_and_notify", "KeepCharging", false, "limit"); err != nil || !acted {
		t.Fatalf("unbind_eip failed: acted=%v err=%v", acted, err)
	}
	// Run 10-minute reconcile while EIP is detached under soft breaker!
	if _, err := inventory.SyncGroup(context.Background(), st, grp, cli, time.Now(), nil); err != nil {
		t.Fatal(err)
	}
	mid, _ := st.Account(acc.ID, false)
	if !mid.EIPManaged || mid.EIPAllocationID != "eip-m1" {
		t.Fatalf("reconcile wiped eip_managed during soft breaker: %+v", mid)
	}
	if err := RecoverSoftBreaker(context.Background(), st, cli, mid); err != nil {
		t.Fatal(err)
	}
	after, _ := st.Account(acc.ID, false)
	if !after.EIPManaged || after.EIPAllocationID != "eip-m1" || after.SoftBreakerState != "" {
		t.Fatalf("expected EIPManaged restored after RecoverSoftBreaker, got %+v", after)
	}
}

func TestTelegramStopFallsBackAndDryRunBlocksPurgeAndControl(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{"shutdown_mode": "StopCharging"})
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-tg", GroupKey: "g1", MaxTraffic: 200,
		InstanceStatus: "Running", CloudPresence: "present",
	})
	accs, _ := st.LoadAccounts(false)
	cli := &spotStopFallbackCloud{rejectEcoStop: true}
	w := &Worker{Store: st, Cloud: cli}

	if err := w.controlTelegramAccount(context.Background(), accs[0].ID, "stop"); err != nil {
		t.Fatalf("expected Telegram stop fallback to succeed, got %v", err)
	}
	if len(cli.stopModes) != 2 || cli.stopModes[1] != "KeepCharging" {
		t.Fatalf("expected StopCharging->KeepCharging fallback, got %v", cli.stopModes)
	}

	// Dry-run must block control, delete, and missing-instance purge!
	_ = st.SetSetting("dry_run", "1")
	if err := w.controlTelegramAccount(context.Background(), accs[0].ID, "stop"); err == nil {
		t.Fatal("expected DryRun to block Telegram control")
	}
	if err := w.enqueueTelegramDelete(accs[0].ID); err == nil {
		t.Fatal("expected DryRun to block Telegram delete")
	}
	cli.describeErr = &cloud.APIError{Code: "InvalidInstanceId.NotFound", Message: "not found"}
	_ = w.refreshTelegramAccount(context.Background(), accs[0].ID)
	stillThere, err := st.Account(accs[0].ID, false)
	if err != nil || stillThere == nil {
		t.Fatal("DryRun refreshTelegramAccount should NOT purge instance")
	}
}
