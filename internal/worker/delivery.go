package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
	"strings"
	"time"
)

func targets(cfg notify.EventConfig, extra string) map[string]notify.EventConfig {
	out := map[string]notify.EventConfig{}
	single := cfg
	single.TelegramEnabled = false
	single.EmailEnabled = false
	single.WebhookEnabled = false
	single.BarkEnabled = false
	if cfg.EmailEnabled && cfg.SMTPHost != "" && cfg.Email != "" {
		c := single
		c.EmailEnabled = true
		out["mail:"+store.Fingerprint(c.Email)] = c
	}
	if cfg.WebhookEnabled && cfg.WebhookURL != "" {
		c := single
		c.WebhookEnabled = true
		out["web:"+store.Fingerprint(c.WebhookURL)] = c
	}
	if baseURL, barkKey := notify.NormalizeBarkEndpoint(cfg.BarkServerURL, cfg.BarkDeviceKey); cfg.BarkEnabled && barkKey != "" {
		c := single
		c.BarkEnabled = true
		out["bark:"+store.Fingerprint(baseURL+"|"+barkKey)] = c
	}
	if cfg.TelegramEnabled && cfg.TelegramToken != "" {
		for _, id := range strings.FieldsFunc(cfg.TelegramChatID+","+extra, func(r rune) bool { return strings.ContainsRune(",， \n", r) }) {
			c := single
			c.TelegramEnabled = true
			c.TelegramChatID = id
			out["tg:"+store.Fingerprint(id)] = c
		}
	}
	return out
}
func eventKind(title string) string {
	switch {
	case strings.Contains(title, "流量") || strings.Contains(title, "速率"):
		return "traffic"
	case strings.Contains(title, "预算") || strings.Contains(title, "费用") || strings.Contains(title, "余额"):
		return "cost"
	case strings.Contains(title, "回收") || strings.Contains(title, "库存") || strings.Contains(title, "重建"):
		return "spot"
	default:
		return "ops"
	}
}
func isCriticalAlert(title string) bool {
	for _, kw := range []string{"熔断", "超限", "达额", "回收", "失败", "异常", "回滚", "断网", "欠费", "余额不足", "预警", "探活", "流量保护", "停机未确认", "访问受限", "未完成", "库存不足", "告警", "突增"} {
		if strings.Contains(title, kw) {
			return true
		}
	}
	return false
}

func (w *Worker) quietHoursDeferredUntil(title string, now time.Time) (int64, bool) {
	if w.Store == nil || w.Store.GetSetting("quiet_hours_enabled", "0") != "1" {
		return 0, false
	}
	if isCriticalAlert(title) {
		return 0, false
	}
	start := strings.TrimSpace(w.Store.GetSetting("quiet_hours_start", "23:00"))
	end := strings.TrimSpace(w.Store.GetSetting("quiet_hours_end", "08:00"))
	if start == "" || end == "" || start == end {
		return 0, false
	}
	if !app.InClockWindow(now, start, end) {
		return 0, false
	}
	return nextClockBoundaryUnix(now, end, true), true
}

func (w *Worker) Dispatch(ctx context.Context, e notify.Event) error {
	cfg := notify.ConfigFromSettings(w.Store.Settings(), w.Store.OpenSecret)
	dest := targets(cfg, w.Store.GetSetting("tg_extra", ""))
	if len(dest) == 0 {
		return nil
	}
	pattern := w.Store.GetSetting("event_format", "")
	if pattern != "" {
		e.Text = strings.NewReplacer("{title}", e.Title, "{summary}", e.Summary, "{text}", e.Text, "{account}", e.AccountID).Replace(pattern)
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	encrypted, err := w.Store.Seal(string(raw))
	if err != nil {
		return err
	}
	nowTime := time.Now()
	now := nowTime.Unix()
	deliverAt := now
	deferred := false
	if until, ok := w.quietHoursDeferredUntil(e.Title, nowTime); ok && until > now {
		deliverAt = until
		deferred = true
	}
	// Repeated patrols are suppressed by policy. A new failure after recovery needs a new delivery.
	key := store.Fingerprint(fmt.Sprint(now, "|", nowTime.UnixNano(), "|", string(raw)))
	route := w.Store.GetSetting("route_"+eventKind(e.Title), "mail,tg,web,bark")
	tx, err := w.Store.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for ch := range dest {
		if !strings.Contains(","+route+",", ","+strings.Split(ch, ":")[0]+",") {
			continue
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO deliveries(event_key,channel,payload,created,next_at) VALUES(?,?,?,?,?)", key, ch, encrypted, now, deliverAt); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// Delivery is durable before any network I/O. Only failed destinations are retried.
	if deferred {
		return nil
	}
	if !w.AsyncNotifications {
		w.flush(ctx, key, dest)
	} else {
		select {
		case deliveryWake <- struct{}{}:
		default:
		}
	}
	return nil
}
func (w *Worker) flush(ctx context.Context, key string, dest map[string]notify.EventConfig) {
	now := time.Now().Unix()
	rows, err := w.Store.DB.Query(`SELECT id,channel,payload,attempts FROM deliveries WHERE done=0 AND next_at<=? AND (?='' OR event_key=?) ORDER BY next_at,id LIMIT 24`, now, key, key)
	if err != nil {
		return
	}
	type job struct {
		id               int64
		channel, payload string
		attempt          int
	}
	var jobs []job
	for rows.Next() {
		var j job
		if rows.Scan(&j.id, &j.channel, &j.payload, &j.attempt) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		if ctx.Err() != nil {
			return
		}
		ts := time.Now().Unix()
		res, err := w.Store.DB.Exec("UPDATE deliveries SET next_at=? WHERE id=? AND done=0 AND next_at<=?", ts+120, j.id, ts)
		if err != nil {
			continue
		}
		if n, _ := res.RowsAffected(); n != 1 {
			continue
		}
		cfg, ok := dest[j.channel]
		var e notify.Event
		data, err := w.Store.OpenSecret(j.payload)
		if !ok || err != nil || json.Unmarshal([]byte(data), &e) != nil {
			_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=-1,payload='' WHERE id=?", j.id)
			continue
		}
		inner, cancel := context.WithTimeout(ctx, 15*time.Second)
		err = (notify.Dispatcher{Config: cfg}).Dispatch(inner, e)
		cancel()
		if err == nil {
			_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=1,payload='',attempts=attempts+1 WHERE id=?", j.id)
			continue
		}
		state := 0
		if j.attempt >= 6 {
			state = -1
		}
		_, _ = w.Store.DB.Exec("UPDATE deliveries SET done=?,attempts=attempts+1,next_at=? WHERE id=?", state, ts+(30<<min(6, j.attempt)), j.id)
		w.Store.AddLog("warning", fmt.Sprintf("%s 通知未送达，第 %d 次尝试", strings.Split(j.channel, ":")[0], j.attempt+1))
	}
}

var deliveryWake = make(chan struct{}, 1)

func (w *Worker) Background(ctx context.Context) {
	go w.processOutbox(ctx)
	go w.watchTrafficStops(ctx)
	go w.watchHighSamples(ctx)
	go w.watchEIPReplacements(ctx)
	go w.watchAwaitingRotations(ctx)
	go w.watchRotationHealth(ctx)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			w.refreshCosts(ctx, now)
		}
	}
}
func (w *Worker) processOutbox(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-deliveryWake:
		}
		w.flush(ctx, "", targets(notify.ConfigFromSettings(w.Store.Settings(), w.Store.OpenSecret), w.Store.GetSetting("tg_extra", "")))
	}
}
