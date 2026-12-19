package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/libdns/alidns"
	"github.com/libdns/huaweicloud"
	"github.com/libdns/libdns"
	"github.com/libdns/tencentcloud"
)

type dnsAPI interface {
	libdns.RecordGetter
	libdns.RecordAppender
	libdns.RecordDeleter
}

// TestDNSConnection validates credentials and root domain access for any supported
// DNS provider without mutating live records.
func TestDNSConnection(ctx context.Context, provider, id, secret, zoneID, zone string) (string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		provider = "cloudflare"
	}
	zone = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(zone)), ".")
	secret = strings.TrimSpace(secret)
	id = strings.TrimSpace(id)
	zoneID = strings.TrimSpace(zoneID)
	if zone == "" {
		return "", fmt.Errorf("请先填写根域名（如 example.com）")
	}
	if secret == "" {
		return "", fmt.Errorf("请先填写 DNS 服务商密钥或 Token")
	}
	switch provider {
	case "cloudflare":
		cli := NewCloudflareClient(secret, zoneID, zone)
		resolvedID, err := cli.resolveZone(ctx)
		if err != nil {
			return "", fmt.Errorf("Cloudflare 连接验证失败: %w", err)
		}
		if _, err := cli.records(ctx, resolvedID, zone); err != nil {
			return "", fmt.Errorf("Cloudflare Zone 可达但读取解析记录失败（请确认 Token 具备 DNS:Read/Edit 权限）: %w", err)
		}
		return fmt.Sprintf("Cloudflare 连通成功 · 域名 %s（Zone: %s）", zone, resolvedID), nil
	case "alidns":
		if id == "" {
			return "", fmt.Errorf("请先填写阿里云 DNS AccessKey ID")
		}
		cli := &alidns.Provider{CredentialInfo: alidns.CredentialInfo{AccessKeyID: id, AccessKeySecret: secret}}
		recs, err := cli.GetRecords(ctx, zone+".")
		if err != nil {
			return "", fmt.Errorf("阿里云 DNS 连接验证失败，请检查 AccessKey 权限与域名归属: %w", err)
		}
		return fmt.Sprintf("阿里云 DNS 连通成功 · 域名 %s（当前共 %d 条记录）", zone, len(recs)), nil
	case "dnspod":
		if id == "" {
			return "", fmt.Errorf("请先填写腾讯云 SecretId")
		}
		cli := &dnspodClient{secretID: id, secretKey: secret}
		raw, code, err := cli.do(ctx, "DescribeRecordList", map[string]any{
			"Domain":     zone,
			"RecordType": "A",
			"Limit":      20,
		})
		if err != nil && code != "ResourceNotFound.NoDataOfRecord" {
			return "", fmt.Errorf("腾讯云 DNSPod 连接验证失败: %w", err)
		}
		count := 0
		if err == nil {
			var listResp struct {
				RecordList []dnspodRecord `json:"RecordList"`
			}
			if json.Unmarshal(raw, &listResp) == nil {
				count = len(listResp.RecordList)
			}
		}
		return fmt.Sprintf("腾讯云 DNSPod 连通成功 · 域名 %s（已检出 %d 条 A 记录）", zone, count), nil
	case "huawei":
		if id == "" {
			return "", fmt.Errorf("请先填写华为云 AccessKey ID")
		}
		cli := huaweicloud.NewClient(id, secret, "")
		recs, err := cli.GetRecords(ctx, zone)
		if err != nil {
			return "", fmt.Errorf("华为云 DNS 连接验证失败: %w", err)
		}
		return fmt.Sprintf("华为云 DNS 连通成功 · 域名 %s（当前共 %d 条记录）", zone, len(recs)), nil
	default:
		return "", fmt.Errorf("不支持的 DNS 服务商: %s", provider)
	}
}

// SyncA manages only the selected hostname's A set. Preserve TXT, AAAA and other hosts.
func SyncA(ctx context.Context, provider, id, secret, zoneID, zone, host string, ips []string, proxied bool) error {
	return SyncAWithTTL(ctx, provider, id, secret, zoneID, zone, host, ips, proxied, 0)
}

func SyncAWithTTL(ctx context.Context, provider, id, secret, zoneID, zone, host string, ips []string, proxied bool, ttl int) error {
	if secret == "" || zone == "" || (host != zone && !strings.HasSuffix(host, "."+zone)) {
		return fmt.Errorf("请检查解析域名和凭据")
	}
	unique := []string{}
	for _, rawIP := range ips {
		ip := strings.TrimSpace(rawIP)
		addr, e := netip.ParseAddr(ip)
		if e != nil || !addr.Is4() || !app.IsPublicRoutableIP(net.IP(addr.AsSlice())) {
			return fmt.Errorf("解析目标必须是公网 IPv4")
		}
		if !slices.Contains(unique, ip) {
			unique = append(unique, ip)
		}
	}
	if provider == "" || provider == "cloudflare" {
		return CloudflareSyncMultiAWithTTL(ctx, secret, zoneID, zone, host, unique, proxied, ttl)
	}
	if id == "" {
		return fmt.Errorf("缺少 DNS 服务商账号")
	}
	sub := strings.TrimSuffix(host, "."+zone)
	if host == zone {
		sub = "@"
	}
	switch provider {
	case "alidns":
		client := &alidns.Provider{CredentialInfo: alidns.CredentialInfo{AccessKeyID: id, AccessKeySecret: secret}}
		return syncRecordsWithTTL(ctx, client, zone+".", sub, unique, ttl)
	case "dnspod":
		return syncDNSPod(ctx, &dnspodClient{secretID: id, secretKey: secret}, zone, sub, unique, ttl)
	case "huawei":
		return syncHuaweiWithTTL(ctx, huaweicloud.NewClient(id, secret, ""), zone, host, unique, ttl)
	default:
		return fmt.Errorf("不支持该解析服务商")
	}
}

func syncRecords(ctx context.Context, c dnsAPI, zone, sub string, ips []string) error {
	return syncRecordsWithTTL(ctx, c, zone, sub, ips, 0)
}

func syncRecordsWithTTL(ctx context.Context, c dnsAPI, zone, sub string, ips []string, ttl int) error {
	effectiveTTL := 600
	if ttl >= 60 {
		effectiveTTL = ttl
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	current, err := c.GetRecords(ctx, zone)
	if err != nil {
		return fmt.Errorf("DNS 查询失败，请检查域名和权限")
	}
	present := map[string]bool{}
	var add, remove, update []libdns.Record
	for _, rec := range current {
		rr := rec.RR()
		if rr.Type != "A" || !strings.EqualFold(rr.Name, sub) {
			continue
		}
		if slices.Contains(ips, rr.Data) && !present[rr.Data] {
			present[rr.Data] = true
			curTTL := int(rr.TTL.Seconds())
			// Update TTL in place instead of appending a duplicate IP (AliDNS rejects DomainRecordDuplicate),
			// and avoid fighting AliDNS Free Edition's 600s minimum TTL floor.
			if ttl > 0 && curTTL != effectiveTTL && !(effectiveTTL < 600 && curTTL == 600) {
				update = append(update, libdns.RR{Type: "A", Name: sub, TTL: time.Duration(effectiveTTL) * time.Second, Data: rr.Data})
			}
		} else {
			remove = append(remove, rec)
		}
	}
	for _, v := range ips {
		if !present[v] {
			add = append(add, libdns.RR{Type: "A", Name: sub, TTL: time.Duration(effectiveTTL) * time.Second, Data: v})
		}
	}
	if len(add) > 0 {
		if items, err := c.AppendRecords(ctx, zone, add); err != nil || len(items) != len(add) {
			return fmt.Errorf("添加解析未成功，已保留旧地址")
		}
	}
	if len(update) > 0 {
		if setter, ok := c.(libdns.RecordSetter); ok {
			if _, err := setter.SetRecords(ctx, zone, update); err != nil {
				return fmt.Errorf("更新解析 TTL 失败，请检查记录权限或服务商最低 TTL 限制")
			}
		}
	}
	if len(remove) > 0 {
		if items, err := c.DeleteRecords(ctx, zone, remove); err != nil || len(items) != len(remove) {
			return fmt.Errorf("清理旧解析失败，请检查记录")
		}
	}
	return nil
}

type dnspodRecord struct {
	RecordId uint64 `json:"RecordId"`
	Name     string `json:"Name"`
	Type     string `json:"Type"`
	Value    string `json:"Value"`
	TTL      int64  `json:"TTL"`
}

type dnspodClient struct {
	secretID  string
	secretKey string
	endpoint  string
	httpCli   *http.Client
}

func (c *dnspodClient) do(ctx context.Context, action string, reqBody any) (json.RawMessage, string, error) {
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, "", err
	}
	ep := c.endpoint
	if ep == "" {
		ep = "https://dnspod.tencentcloudapi.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(string(raw)))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TC-Version", "2021-03-23")
	tencentcloud.SignRequest(c.secretID, c.secretKey, "", req, action, string(raw))
	hc := c.httpCli
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", err
	}
	var env struct {
		Response json.RawMessage `json:"Response"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, "", err
	}
	var errInfo struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
	}
	_ = json.Unmarshal(env.Response, &errInfo)
	if errInfo.Error != nil {
		return env.Response, errInfo.Error.Code, fmt.Errorf("%s: %s", errInfo.Error.Code, errInfo.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return env.Response, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return env.Response, "", nil
}

// syncDNSPod talks to DNSPod v3 directly so apex "@" records are matched and
// deleted by exact RecordId (libdns/tencentcloud turns "@" into "" and fails to
// find apex records during DeleteRecords/SetRecords).
func syncDNSPod(ctx context.Context, c *dnspodClient, zone, sub string, ips []string, ttl int) error {
	effectiveTTL := int64(600)
	if ttl >= 60 {
		effectiveTTL = int64(ttl)
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	domain := strings.TrimSuffix(zone, ".")
	respRaw, code, err := c.do(ctx, "DescribeRecordList", map[string]any{
		"Domain":     domain,
		"Subdomain":  sub,
		"RecordType": "A",
		"RecordLine": "默认",
		"Limit":      3000,
	})
	var current []dnspodRecord
	if err != nil {
		if code != "ResourceNotFound.NoDataOfRecord" {
			return fmt.Errorf("DNSPod 查询失败，请检查域名和权限")
		}
	} else {
		var listResp struct {
			RecordList []dnspodRecord `json:"RecordList"`
		}
		if uErr := json.Unmarshal(respRaw, &listResp); uErr != nil {
			return fmt.Errorf("DNSPod 返回解析失败")
		}
		current = listResp.RecordList
	}

	present := map[string]bool{}
	var remove, modify []dnspodRecord
	for _, rec := range current {
		if rec.Type != "A" || !strings.EqualFold(rec.Name, sub) {
			continue
		}
		if slices.Contains(ips, rec.Value) && !present[rec.Value] {
			present[rec.Value] = true
			// Update TTL in place via ModifyRecord instead of CreateRecord (DNSPod rejects duplicate A+Value),
			// and avoid fighting DNSPod Free Edition's 600s minimum TTL floor.
			if ttl > 0 && rec.TTL != effectiveTTL && !(effectiveTTL < 600 && rec.TTL == 600) {
				modify = append(modify, rec)
			}
		} else {
			remove = append(remove, rec)
		}
	}
	for _, ip := range ips {
		if present[ip] {
			continue
		}
		if _, _, cErr := c.do(ctx, "CreateRecord", map[string]any{
			"Domain":     domain,
			"SubDomain":  sub,
			"RecordType": "A",
			"RecordLine": "默认",
			"Value":      ip,
			"TTL":        effectiveTTL,
		}); cErr != nil {
			// If free-tier rejected a sub-600 TTL, retry with 600s floor before failing.
			if effectiveTTL < 600 && strings.Contains(strings.ToLower(cErr.Error()), "ttl") {
				if _, _, retryErr := c.do(ctx, "CreateRecord", map[string]any{
					"Domain":     domain,
					"SubDomain":  sub,
					"RecordType": "A",
					"RecordLine": "默认",
					"Value":      ip,
					"TTL":        int64(600),
				}); retryErr == nil {
					continue
				}
			}
			return fmt.Errorf("DNSPod 添加解析未成功，已保留旧地址")
		}
	}
	for _, rec := range modify {
		if _, _, mErr := c.do(ctx, "ModifyRecord", map[string]any{
			"Domain":     domain,
			"SubDomain":  sub,
			"RecordType": "A",
			"RecordLine": "默认",
			"Value":      rec.Value,
			"TTL":        effectiveTTL,
			"RecordId":   rec.RecordId,
		}); mErr != nil {
			// Ignore Free Edition minimum TTL rejection when the record IP is already accurate.
			if !(effectiveTTL < 600 && strings.Contains(strings.ToLower(mErr.Error()), "ttl")) {
				return fmt.Errorf("DNSPod 更新解析 TTL 失败，请检查记录")
			}
		}
	}
	for _, rec := range remove {
		if _, _, dErr := c.do(ctx, "DeleteRecord", map[string]any{
			"Domain":   domain,
			"RecordId": rec.RecordId,
		}); dErr != nil {
			return fmt.Errorf("DNSPod 清理旧解析失败，请检查记录")
		}
	}
	return nil
}

type hwDNS interface {
	GetRecords(context.Context, string) ([]huaweicloud.RecordSet, error)
	AppendRecord(context.Context, string, huaweicloud.RecordSet) (*huaweicloud.RecordSet, error)
	UpdateRecord(context.Context, string, huaweicloud.RecordSet) (*huaweicloud.RecordSet, error)
	DeleteRecord(context.Context, string, string) (*huaweicloud.RecordSet, error)
}

func syncHuawei(ctx context.Context, c hwDNS, zone, host string, ips []string) error {
	return syncHuaweiWithTTL(ctx, c, zone, host, ips, 0)
}

func syncHuaweiWithTTL(ctx context.Context, c hwDNS, zone, host string, ips []string, ttl int) error {
	effectiveTTL := int32(300)
	if ttl >= 1 {
		effectiveTTL = int32(ttl)
		if effectiveTTL > 86400 {
			effectiveTTL = 86400
		}
	}
	records, err := c.GetRecords(ctx, zone)
	if err != nil {
		return fmt.Errorf("华为云查询失败，请检查域名和权限")
	}
	item := huaweicloud.RecordSet{Name: host + ".", Type: "A", Ttl: effectiveTTL, Records: ips}
	for _, r := range records {
		if r.Type != "A" || !strings.EqualFold(strings.TrimSuffix(r.Name, "."), host) {
			continue
		}
		if item.Id != "" || r.Id == "" {
			return fmt.Errorf("该主机的解析记录不唯一")
		}
		item.Id = r.Id
		if slices.Equal(r.Records, ips) && (ttl <= 0 || r.Ttl == effectiveTTL) {
			return nil
		}
	}
	switch {
	case item.Id != "" && len(ips) == 0:
		_, err = c.DeleteRecord(ctx, zone, item.Id)
	case item.Id != "":
		_, err = c.UpdateRecord(ctx, zone, item)
	case len(ips) > 0:
		_, err = c.AppendRecord(ctx, zone, item)
	}
	if err != nil {
		return fmt.Errorf("华为云解析变更失败，请核对记录与权限")
	}
	return nil
}
