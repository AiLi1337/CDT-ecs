package store

import (
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestCalibrateProbeRequiresPriorReportInSameMonth(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", InstanceID: "i-p1", GroupKey: "g1", MaxTraffic: 200}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID
	if _, err := st.EnsureProbe(accID, "i-p1", false); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")

	// Uninitialized probe (LastReportAt == 0) must NOT be calibrated before its first report.
	if err := st.CalibrateProbe(accID, month, 80*(1<<30)); err != nil {
		t.Fatal(err)
	}
	p, _ := st.GetProbeByAccount(accID)
	if p.CalibrationOffsetBytes != 0 {
		t.Fatalf("expected uninitialized probe offset=0, got %v", p.CalibrationOffsetBytes)
	}

	// Once probe reports in the same month, calibration should work normally.
	if _, err := st.RecordProbeReport(accID, month, "eth0", "h", "vnstat", 30*(1<<30), 0, 1000, now); err != nil {
		t.Fatal(err)
	}
	if err := st.CalibrateProbe(accID, month, 80*(1<<30)); err != nil {
		t.Fatal(err)
	}
	p, _ = st.GetProbeByAccount(accID)
	if p.EffectiveGB < 79.9 || p.EffectiveGB > 80.1 {
		t.Fatalf("expected calibrated effectiveGB ~80, got %v", p.EffectiveGB)
	}
}

func TestSpotPurgeAndRebindPreservesKeepaliveDNSAndTimetableWithoutCorruptingNullHours(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", InstanceID: "i-old", GroupKey: "g1", MaxTraffic: 200, CloudPresence: "present"}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	oldID := accs[0].ID

	if _, err := st.SaveSpotTemplate(app.SpotTemplate{AccountID: oldID, GroupKey: "g1", InstanceID: "i-old", Enabled: true, RegionID: "cn-hongkong", InstanceType: "ecs.e-c1m1.large", OSKey: "debian_12"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveKeepalive(app.KeepaliveRule{AccountID: oldID, Enabled: true, StartTime: "08:00", EndTime: "22:00", StartDay: 1, EndDay: 20}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveDNSRecord(app.DNSRecord{Record: "spot.example.com", TargetKind: "account", TargetID: oldID, TTL: 120}); err != nil {
		t.Fatal(err)
	}
	// Rotation group with nil Plan.Hours and member timetable fields!
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "shift-timetable",
		Enabled: true,
		Mode:    "shift",
		Members: []app.RotationMember{{
			AccountID: oldID,
			Priority:  1,
			SlotName:  "早班",
			StartTime: "06:00",
			EndTime:   "18:00",
			StartDay:  1,
			EndDay:    15,
			OffAction: "stop",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	removed, err := st.PurgeCloudMissing("ak", "cn-hongkong", "i-old")
	if err != nil || !removed {
		t.Fatalf("PurgeCloudMissing failed: removed=%v err=%v", removed, err)
	}

	// Simulate spot rebuild creating new account row.
	if err := st.UpsertAccount(app.Account{AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", InstanceID: "i-new", GroupKey: "g1", MaxTraffic: 200, CloudPresence: "present"}); err != nil {
		t.Fatal(err)
	}
	accs, _ = st.LoadAccounts(false)
	newID := accs[0].ID

	if err := st.Rebind(oldID, newID); err != nil {
		t.Fatalf("Rebind failed: %v", err)
	}

	// Verify Keepalive migrated.
	ka, err := st.GetKeepalive(newID)
	if err != nil || ka == nil || ka.StartTime != "08:00" || ka.EndTime != "22:00" || ka.EndDay != 20 {
		t.Fatalf("keepalive not preserved on Rebind: %+v err=%v", ka, err)
	}
	// Verify DNS record migrated.
	recs, err := st.ListDNSRecordsForTarget("account", newID)
	if err != nil || len(recs) != 1 || recs[0].Record != "spot.example.com" {
		t.Fatalf("DNS record not preserved on Rebind: %+v err=%v", recs, err)
	}
	// Verify Rotation group timetable fields preserved AND Plan.Hours NOT corrupted to [null]!
	restored, err := st.GetRotationGroup(rg.ID)
	if err != nil || restored == nil || len(restored.Members) != 1 {
		t.Fatalf("rotation group not restored: %+v err=%v", restored, err)
	}
	m := restored.Members[0]
	if m.AccountID != newID || m.SlotName != "早班" || m.StartTime != "06:00" || m.EndTime != "18:00" || m.StartDay != 1 || m.EndDay != 15 || m.OffAction != "stop" {
		t.Fatalf("rotation member timetable fields lost: %+v", m)
	}
	if len(restored.Plan.Hours) != 0 {
		t.Fatalf("expected empty Plan.Hours, got corrupted %+v", restored.Plan.Hours)
	}
	// Saving the restored rotation group again must succeed cleanly!
	if _, err := st.SaveRotationGroup(*restored); err != nil {
		t.Fatalf("SaveRotationGroup failed after Rebind: %v", err)
	}
}

func TestAccountHistoryUsesBeijingTimezone(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", InstanceID: "i-tz", GroupKey: "g1", MaxTraffic: 200}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	// Recent UTC time whose Beijing date is tomorrow vs UTC (20:00 UTC == 04:00 next day CST).
	nowUTC := time.Now().UTC()
	ts := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 20, 0, 0, 0, time.UTC)
	if ts.After(nowUTC) {
		ts = ts.AddDate(0, 0, -1)
	}
	if err := st.AddTrafficHistory(accs[0].ID, 12.34, ts); err != nil {
		t.Fatal(err)
	}
	hist, err := st.AccountHistory(accs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	daily := hist["history_30d"].([]map[string]any)
	wantDate := app.BillingNow(ts).Format("2006-01-02")
	if len(daily) != 1 || daily[0]["date"] != wantDate {
		t.Fatalf("expected Beijing date %s, got %+v", wantDate, daily)
	}
}

func TestSetGroupScheduleBlockedFalseClearsTrafficStops(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", InstanceID: "i-ts", GroupKey: "g1", MaxTraffic: 200}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	now := time.Now()
	if err := st.ArmTrafficStop(accs[0], now); err != nil {
		t.Fatal(err)
	}
	if err := st.SetGroupScheduleBlocked("g1", false); err != nil {
		t.Fatal(err)
	}
	stop, err := st.TrafficStop(accs[0], now)
	if err != nil || stop.RequestedAt != 0 {
		t.Fatalf("expected traffic_stops cleared on unblock, got %+v err=%v", stop, err)
	}
}

func TestSaveSpotTemplateOSChangeClearsImageIDAndUpdatesWindowsPort(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tpl, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.e-c1m1.large",
		OSKey: "debian_12", ImageID: "debian_12_img", LoginPort: 22,
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl.OSKey = "windows_2022"
	updated, err := st.SaveSpotTemplate(*tpl)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ImageID != "" {
		t.Fatalf("expected stale ImageID cleared when OSKey changed, got %q", updated.ImageID)
	}
	if updated.LoginPort != 3389 {
		t.Fatalf("expected Windows default login port 3389, got %d", updated.LoginPort)
	}
}
