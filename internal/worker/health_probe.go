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

func (w *Worker) healthFailedAccountIDs(groupID int64, now time.Time) map[int64]int64 {
	out := map[int64]int64{}
	if w.Store == nil {
		return out
	}
	raw := w.Store.GetSetting(rotHealthFailKey(groupID), "")
	if raw == "" {
		return out
	}
	nowUnix := now.Unix()
	var multi map[int64]int64
	if json.Unmarshal([]byte(raw), &multi) == nil && len(multi) > 0 {
		for id, until := range multi {
			if id > 0 && until > nowUnix {
				out[id] = until
			}
		}
		return out
	}
	// Backward compatibility with legacy single-slot healthFailRecord JSON.
	var rec healthFailRecord
	if json.Unmarshal([]byte(raw), &rec) == nil && rec.AccountID > 0 && rec.Until > nowUnix {
		out[rec.AccountID] = rec.Until
	}
	return out
}

func (w *Worker) healthFailedAccountID(groupID int64, now time.Time) int64 {
	for id := range w.healthFailedAccountIDs(groupID, now) {
		return id
	}
	return 0
}

func (w *Worker) markHealthFailedAccount(groupID, accountID int64, now time.Time) {
	if w.Store == nil || accountID <= 0 {
		return
	}
	// Multi-slot exclusion map (30 min TTL per member) so 3+ node groups do not
	// bounce back to node A when node B also fails.
	cur := w.healthFailedAccountIDs(groupID, now)
	cur[accountID] = now.Unix() + 1800
	if raw, err := json.Marshal(cur); err == nil {
		_ = w.Store.SetSetting(rotHealthFailKey(groupID), string(raw))
	}
}

func (w *Worker) clearHealthFailedAccount(groupID int64, accountID ...int64) {
	if w.Store == nil {
		return
	}
	if len(accountID) == 0 {
		_ = w.Store.SetSetting(rotHealthFailKey(groupID), "")
		return
	}
	cur := w.healthFailedAccountIDs(groupID, time.Now())
	for _, id := range accountID {
		delete(cur, id)
	}
	if len(cur) == 0 {
		_ = w.Store.SetSetting(rotHealthFailKey(groupID), "")
		return
	}
	if raw, err := json.Marshal(cur); err == nil {
		_ = w.Store.SetSetting(rotHealthFailKey(groupID), string(raw))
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
	if proto != "http" && proto != "https" {
		return 0, fmt.Errorf("不支持的探活协议 %q（仅支持 tcp/http/https）", hc.Protocol)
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

	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, rg := range groups {
		if ctx.Err() != nil {
			break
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
		wg.Add(1)
		go func(group app.RotationGroup) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			w.probeOneRotationGroup(ctx, group, accMap, now, false)
		}(rg)
	}
	wg.Wait()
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
	// Boot grace window (120s) after a fresh start or recent rotation cutover so
	// services booting up do not trigger false failovers.
	if !manual {
		bootSince := max(target.LastKeepAliveAt, rg.LastSwitchAt)
		if bootSince > 0 && now.Unix()-bootSince < 120 {
			st := app.RotationHealthStatus{
				State:           "paused",
				TargetAccountID: target.ID,
				TargetIP:        effectiveAccountIP(target),
				FailThreshold:   failThreshold,
				LastCheckAt:     now.Unix(),
				LastOKAt:        prev.LastOKAt,
				LastError:       "实例刚启动/切换完成，处于 120 秒启动宽限期内",
			}
			w.saveRotationHealthStatus(rg.ID, st)
			return st
		}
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
		if _, wasFailed := w.healthFailedAccountIDs(rg.ID, now)[target.ID]; wasFailed {
			w.clearHealthFailedAccount(rg.ID, target.ID)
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
			w.clearHealthFailedAccount(freshRG.ID, target.ID)
		}
		w.Store.RotationMu.Unlock()
		if rErr != nil {
			w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 探活触发自动故障转移失败: %v", freshRG.Name, rErr))
		} else if msg != "" {
			w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 探活触发自动故障转移: %s", freshRG.Name, msg))
		}
	} else if (hc.Action == "swap_eip_confirm" || hc.Action == "swap_eip_auto") && !w.DryRun() && !rg.Plan.Simulate && target.PublicIPMode == "eip" {
		w.handleBlockedIPEIPSwap(ctx, rg, target, hc.Action, now)
	}
	return st
}

// handleBlockedIPEIPSwap offers guarded semi-auto (Telegram confirm) or auto EIP swap
// when an instance's public EIP fails repeated reachability probes (daily cap 2, 30m cooldown).
func (w *Worker) handleBlockedIPEIPSwap(ctx context.Context, rg app.RotationGroup, target app.Account, action string, now time.Time) {
	if !w.Store.AlertOnce(fmt.Sprintf("eip_auto_cd_%d", target.ID), 1800, now) {
		return
	}
	dayKey := fmt.Sprintf("eip_auto_day_%d_%s", target.ID, app.BillingNow(now).Format("2006-01-02"))
	count, _ := strconv.Atoi(w.Store.GetSetting(dayKey, "0"))
	if count >= 2 {
		w.Store.AddLog("warning", fmt.Sprintf("实例 %s 今日探活自动换 IP 已达上限 (2/2)，跳过触发", accountLabel(target)))
		return
	}
	if action == "swap_eip_auto" {
		prev, err := w.PreviewEIPReplacement(ctx, target.ID)
		if err != nil || prev == nil || !prev.CanReplace {
			reason := ""
			if err != nil {
				reason = err.Error()
			} else if prev != nil {
				reason = prev.BlockReason
			}
			w.Store.AddLog("warning", fmt.Sprintf("探活自动换 IP 预检未通过 [%s]: %s", accountLabel(target), reason))
			return
		}
		if _, err := w.StartEIPReplacement(ctx, target.ID, true, prev.ConfirmToken, false); err != nil {
			w.Store.AddLog("warning", fmt.Sprintf("探活自动发起换 IP 失败 [%s]: %v", accountLabel(target), err))
			return
		}
		_ = w.Store.SetSetting(dayKey, strconv.Itoa(count+1))
		w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 探活连续失败，已为 %s 自动发起保底换 IP（保留旧 IP，今日 %d/2 次）", rg.Name, accountLabel(target), count+1))
		return
	}
	// Semi-auto mode: push an interactive Telegram one-tap confirmation button if configured.
	if w.telegramConfigured() {
		if cli, err := w.telegramClient(); err == nil {
			chatID := strings.TrimSpace(w.Store.GetSetting("notify_tg_chat_id", ""))
			token := randomActionToken()
			_ = w.Store.CreateTelegramActionToken(token, "", chatID, "swap_eip", target.ID, "", 10*time.Minute)
			msg := fmt.Sprintf("🚨 疑似公网 IP 受阻\n\n编排组：%s\n实例：%s (%s)\n当前 EIP：%s\n\n业务探活已连续失败，是否立即无损更换新 EIP（默认保留旧 IP 支持一键回退）？", rg.Name, accountLabel(target), target.InstanceID, effectiveAccountIP(target))
			kb := map[string]any{"inline_keyboard": [][]map[string]string{
				{{"text": "🔄 立即换新 EIP（保留旧 IP）", "callback_data": "m:swapeip:" + token}},
				{{"text": "取消忽略", "callback_data": "m:cancel:" + token}},
			}}
			_ = cli.SendMessage(ctx, chatID, msg, kb)
		}
	}
}
