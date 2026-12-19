package worker

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

var healthProbeMu sync.Map // map[int64]*sync.Mutex

func groupHealthMutex(groupID int64) *sync.Mutex {
	v, _ := healthProbeMu.LoadOrStore(groupID, &sync.Mutex{})
	return v.(*sync.Mutex)
}

func rotHealthKey(groupID int64) string     { return fmt.Sprintf("rot_health_%d", groupID) }
func rotHealthFailKey(groupID int64) string { return fmt.Sprintf("rot_health_fail_%d", groupID) }

type healthFailRecord struct {
	AccountID int64 `json:"accountId"`
	Until     int64 `json:"until"`
}

func GetRotationHealthStatus(st *store.Store, groupID int64) *app.RotationHealthStatus {
	if st == nil || groupID <= 0 {
		return nil
	}
	raw := st.GetSetting(rotHealthKey(groupID), "")
	if raw == "" {
		return nil
	}
	var status app.RotationHealthStatus
	if json.Unmarshal([]byte(raw), &status) != nil {
		return nil
	}
	return &status
}

func (w *Worker) saveRotationHealthStatus(groupID int64, status app.RotationHealthStatus) {
	if w.Store == nil {
		return
	}
	if raw, err := json.Marshal(status); err == nil {
		_ = w.Store.SetSetting(rotHealthKey(groupID), string(raw))
	}
}

func (w *Worker) healthFailedAccountID(groupID int64, now time.Time) int64 {
	if w.Store == nil {
		return 0
	}
	raw := w.Store.GetSetting(rotHealthFailKey(groupID), "")
	if raw == "" {
		return 0
	}
	var rec healthFailRecord
	if json.Unmarshal([]byte(raw), &rec) != nil || rec.Until <= now.Unix() {
		return 0
	}
	return rec.AccountID
}

func (w *Worker) markHealthFailedAccount(groupID, accountID int64, now time.Time) {
	if w.Store == nil {
		return
	}
	// Hold health-fail exclusion for 30 minutes so the rotation group moves cleanly
	// to a standby instead of immediately bouncing back to a broken instance.
	rec := healthFailRecord{AccountID: accountID, Until: now.Unix() + 1800}
	if raw, err := json.Marshal(rec); err == nil {
		_ = w.Store.SetSetting(rotHealthFailKey(groupID), string(raw))
	}
}

func (w *Worker) clearHealthFailedAccount(groupID int64) {
	if w.Store != nil {
		_ = w.Store.SetSetting(rotHealthFailKey(groupID), "")
	}
}

// probeEndpoint checks a public routable IPv4 via TCP, HTTP, or HTTPS and returns latency in ms.
func probeEndpoint(ctx context.Context, ipStr string, hc app.RotationHealthCheck) (int64, error) {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil || ip.To4() == nil || !app.IsPublicRoutableIP(ip) {
		return 0, fmt.Errorf("目标实例缺少有效公网 IPv4 地址")
	}
	if hc.Port < 1 || hc.Port > 65535 {
		return 0, fmt.Errorf("探活端口无效")
	}
	timeout := time.Duration(hc.TimeoutSec) * time.Second
	if timeout < 2*time.Second || timeout > 30*time.Second {
		timeout = 5 * time.Second
	}
	start := time.Now()
	proto := strings.ToLower(strings.TrimSpace(hc.Protocol))
	if proto == "" || proto == "tcp" {
		d := net.Dialer{Timeout: timeout}
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(hc.Port)))
		if err != nil {
			return time.Since(start).Milliseconds(), fmt.Errorf("TCP %d 不可达: %v", hc.Port, err)
		}
		_ = conn.Close()
		return time.Since(start).Milliseconds(), nil
	}
	path := strings.TrimSpace(hc.Path)
	if path == "" {
		path = "/"
	} else if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	targetURL := fmt.Sprintf("%s://%s%s", proto, net.JoinHostPort(ip.String(), strconv.Itoa(hc.Port)), path)
	tr := &http.Transport{
		DialContext: (&net.Dialer{Timeout: timeout}).DialContext,
		TLSClientConfig: &tls.Config{
			// Instance health checks target raw IPs whose TLS cert CN usually matches a domain.
			InsecureSkipVerify: true, //nolint:gosec
		},
		DisableKeepAlives: true,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "ECS-Controller-HealthProbe/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return time.Since(start).Milliseconds(), fmt.Errorf("%s 请求失败: %v", strings.ToUpper(proto), err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	lat := time.Since(start).Milliseconds()
	if resp.StatusCode >= 500 {
		return lat, fmt.Errorf("%s 返回异常状态码 %d", strings.ToUpper(proto), resp.StatusCode)
	}
	return lat, nil
}

// watchRotationHealth periodically probes enabled rotation groups with HealthCheck.Enabled.
func (w *Worker) watchRotationHealth(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			w.runRotationHealthChecks(ctx, now)
		}
	}
}

func (w *Worker) runRotationHealthChecks(ctx context.Context, now time.Time) {
	if w.Store == nil {
		return
	}
	groups, err := w.Store.ListRotationGroups()
	if err != nil || len(groups) == 0 {
		return
	}
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}

	for _, rg := range groups {
		if ctx.Err() != nil {
			return
		}
		if !rg.Enabled || rg.Plan.HealthCheck == nil || !rg.Plan.HealthCheck.Enabled {
			continue
		}
		hc := *rg.Plan.HealthCheck
		interval := hc.IntervalSec
		if interval < 30 {
			interval = 60
		}
		prev := GetRotationHealthStatus(w.Store, rg.ID)
		if prev != nil && prev.LastCheckAt > 0 && now.Unix()-prev.LastCheckAt < int64(interval) {
			continue
		}
		w.probeOneRotationGroup(ctx, rg, accMap, now, false)
	}
}

// ProbeRotationHealthNow runs an on-demand health check for a rotation group's active node.
func (w *Worker) ProbeRotationHealthNow(ctx context.Context, groupID int64) (*app.RotationHealthStatus, error) {
	rg, err := w.Store.GetRotationGroup(groupID)
	if err != nil || rg == nil {
		return nil, fmt.Errorf("编排组不存在")
	}
	if rg.Plan.HealthCheck == nil || !rg.Plan.HealthCheck.Enabled {
		return nil, fmt.Errorf("该编排组尚未启用周期性业务探活")
	}
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return nil, err
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	st := w.probeOneRotationGroup(ctx, *rg, accMap, time.Now(), true)
	return &st, nil
}

func (w *Worker) probeOneRotationGroup(ctx context.Context, rg app.RotationGroup, accMap map[int64]app.Account, now time.Time, manual bool) app.RotationHealthStatus {
	mu := groupHealthMutex(rg.ID)
	mu.Lock()
	defer mu.Unlock()
	hc := *rg.Plan.HealthCheck
	failThreshold := hc.FailThreshold
	if failThreshold < 1 {
		failThreshold = 3
	}
	prev := GetRotationHealthStatus(w.Store, rg.ID)
	if prev == nil {
		prev = &app.RotationHealthStatus{}
	}

	// Pick the active member (or first running member if ActiveAccountID not set yet).
	var target app.Account
	found := false
	if rg.ActiveAccountID > 0 {
		if a, ok := accMap[rg.ActiveAccountID]; ok {
			target, found = a, true
		}
	}
	if !found {
		for _, m := range rg.Members {
			if m.Disabled {
				continue
			}
			if a, ok := accMap[m.AccountID]; ok && a.InstanceStatus == "Running" {
				target, found = a, true
				break
			}
		}
	}
	if !found || target.InstanceStatus != "Running" || rg.Phase == "gap" || rg.Phase == "window_off" || rg.Phase == "budget_exhausted" {
		st := app.RotationHealthStatus{
			State:         "paused",
			FailThreshold: failThreshold,
			LastCheckAt:   now.Unix(),
			LastOKAt:      prev.LastOKAt,
			LastError:     "当前无运行中的值班实例，暂停探活",
		}
		w.saveRotationHealthStatus(rg.ID, st)
		return st
	}
	if w.Store.Paused(target.ID, now) || w.Store.AccountHasCriticalEIPSwitch(target.ID) || w.Store.GetSetting(cutKey(rg.ID), "") != "" {
		st := app.RotationHealthStatus{
			State:           "paused",
			TargetAccountID: target.ID,
			TargetIP:        effectiveAccountIP(target),
			FailThreshold:   failThreshold,
			LastCheckAt:     now.Unix(),
			LastOKAt:        prev.LastOKAt,
			LastError:       "值班实例维护中或正在切换，暂停探活",
		}
		w.saveRotationHealthStatus(rg.ID, st)
		return st
	}

	ip := effectiveAccountIP(target)
	lat, pErr := probeEndpoint(ctx, ip, hc)
	st := app.RotationHealthStatus{
		TargetAccountID: target.ID,
		TargetIP:        ip,
		LatencyMS:       lat,
		FailThreshold:   failThreshold,
		LastCheckAt:     now.Unix(),
		LastOKAt:        prev.LastOKAt,
	}
	if pErr == nil {
		st.State = "ok"
		st.ConsecutiveFail = 0
		st.LastOKAt = now.Unix()
		st.LastError = ""
		w.saveRotationHealthStatus(rg.ID, st)
		if w.healthFailedAccountID(rg.ID, now) == target.ID {
			w.clearHealthFailedAccount(rg.ID)
		}
		if prev.ConsecutiveFail >= failThreshold && prev.TargetAccountID == target.ID {
			w.Store.AddLog("info", fmt.Sprintf("编排组 [%s] 业务探活已恢复正常 (%s · %d ms)", rg.Name, accountLabel(target), lat))
		}
		return st
	}

	consec := 1
	if prev.TargetAccountID == target.ID {
		consec = prev.ConsecutiveFail + 1
	}
	st.ConsecutiveFail = consec
	st.LastError = pErr.Error()
	if consec < failThreshold {
		st.State = "degraded"
		w.saveRotationHealthStatus(rg.ID, st)
		return st
	}
	st.State = "failed"
	w.saveRotationHealthStatus(rg.ID, st)

	if manual {
		return st
	}

	alertKey := fmt.Sprintf("rot_health_alert_%d_%d", rg.ID, target.ID)
	if w.Store.AlertOnce(alertKey, 1800, now) {
		w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 值班节点 %s 业务探活连续失败 %d/%d 次: %s", rg.Name, accountLabel(target), consec, failThreshold, pErr.Error()))
		w.dispatchEvent(ctx, notify.Event{
			Title:     "业务探活异常告警",
			Summary:   fmt.Sprintf("编排组 %s 值班节点 %s 连续探活失败 (%d/%d)", rg.Name, accountLabel(target), consec, failThreshold),
			AccountID: accountLabel(target),
			Text:      fmt.Sprintf("【ECS 控制台】周期性业务探活异常\n编排组: %s\n值班节点: %s (%s)\n探活目标: %s://%s:%d%s\n连续失败: %d / %d\n错误: %s\n执行策略: %s\n时间: %s", rg.Name, accountLabel(target), target.InstanceID, hc.Protocol, ip, hc.Port, hc.Path, consec, failThreshold, pErr.Error(), hc.Action, app.BillingNow(now).Format("2006-01-02 15:04:05")),
		})
	}

	if hc.Action == "failover" && !w.DryRun() && !rg.Plan.Simulate {
		threshold := numberValue(w.Store.GetSetting("traffic_threshold", "95"))
		if threshold <= 0 || threshold > 100 {
			threshold = 95
		}
		shutdownMode := w.Store.GetSetting("shutdown_mode", "KeepCharging")
		w.Store.RotationMu.Lock()
		freshRG, fErr := w.Store.GetRotationGroup(rg.ID)
		if fErr != nil || freshRG == nil || !freshRG.Enabled || freshRG.Plan.Simulate || freshRG.Plan.HealthCheck == nil || !freshRG.Plan.HealthCheck.Enabled || freshRG.Plan.HealthCheck.Action != "failover" {
			w.Store.RotationMu.Unlock()
			return st
		}
		if freshRG.ActiveAccountID != 0 && freshRG.ActiveAccountID != target.ID {
			w.Store.RotationMu.Unlock()
			return st
		}
		nowFail := time.Now()
		if nowFail.Unix()-freshRG.LastSwitchAt < int64(max(60, freshRG.Plan.Cooldown)) {
			w.Store.RotationMu.Unlock()
			return st
		}
		freshAccounts, aErr := w.Store.LoadAccounts(false)
		if aErr != nil {
			w.Store.RotationMu.Unlock()
			return st
		}
		freshAccMap := make(map[int64]app.Account, len(freshAccounts))
		for _, a := range freshAccounts {
			freshAccMap[a.ID] = a
		}
		w.markHealthFailedAccount(freshRG.ID, target.ID, nowFail)
		msg, rErr := w.reconcileOneRotationWithOptions(ctx, *freshRG, freshAccMap, nowFail, threshold, shutdownMode, false, false)
		if rErr != nil {
			w.clearHealthFailedAccount(freshRG.ID)
		}
		w.Store.RotationMu.Unlock()
		if rErr != nil {
			w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 探活触发自动故障转移失败: %v", freshRG.Name, rErr))
		} else if msg != "" {
			w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 探活触发自动故障转移: %s", freshRG.Name, msg))
		}
	}
	return st
}
