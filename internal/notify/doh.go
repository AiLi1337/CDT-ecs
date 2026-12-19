package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

type DoHResolverReport struct {
	Name        string   `json:"name"`
	Status      int      `json:"status"`
	ResolvedIPs []string `json:"resolvedIps"`
	MinTTL      int      `json:"minTtl,omitempty"`
	LatencyMS   int64    `json:"latencyMs"`
	Matched     bool     `json:"matched"`
	Error       string   `json:"error,omitempty"`
}

type DoHVerifyResult struct {
	Record      string              `json:"record"`
	ExpectedIPs []string            `json:"expectedIps"`
	Proxied     bool                `json:"proxied"`
	Propagated  bool                `json:"propagated"`
	Summary     string              `json:"summary"`
	CheckedAt   int64               `json:"checkedAt"`
	Resolvers   []DoHResolverReport `json:"resolvers"`
}

type dohEndpoint struct {
	Name string
	URL  string
}

var defaultDoHEndpoints = []dohEndpoint{
	{Name: "AliDNS (223.5.5.5)", URL: "https://dns.alidns.com/resolve"},
	{Name: "Cloudflare (1.1.1.1)", URL: "https://cloudflare-dns.com/dns-query"},
}

// VerifyDNSOverDoH queries trusted public HTTPS DoH resolvers (AliDNS + Cloudflare)
// to verify whether the live public A records match expectedIPs.
func VerifyDNSOverDoH(ctx context.Context, record string, expectedIPs []string, proxied bool) (*DoHVerifyResult, error) {
	return verifyDNSOverDoHWithEndpoints(ctx, nil, defaultDoHEndpoints, record, expectedIPs, proxied)
}

func verifyDNSOverDoHWithEndpoints(ctx context.Context, httpClient *http.Client, endpoints []dohEndpoint, record string, expectedIPs []string, proxied bool) (*DoHVerifyResult, error) {
	fqdn := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(record)), ".")
	if fqdn == "" || !strings.Contains(fqdn, ".") || strings.ContainsAny(fqdn, " /\\@:?#") {
		return nil, fmt.Errorf("无效的域名 %q", record)
	}
	want := make([]string, 0, len(expectedIPs))
	for _, raw := range expectedIPs {
		ip := net.ParseIP(strings.TrimSpace(raw))
		if ip != nil && ip.To4() != nil {
			s := ip.To4().String()
			if !slices.Contains(want, s) {
				want = append(want, s)
			}
		}
	}
	slices.Sort(want)

	cli := httpClient
	if cli == nil {
		cli = app.NewSafeHTTPClient(5*time.Second, false)
	}

	reports := make([]DoHResolverReport, len(endpoints))
	var wg sync.WaitGroup
	for i, ep := range endpoints {
		wg.Add(1)
		go func(idx int, target dohEndpoint) {
			defer wg.Done()
			reports[idx] = querySingleDoH(ctx, cli, target, fqdn, want, proxied)
		}(i, ep)
	}
	wg.Wait()

	matchedCount, successCount := 0, 0
	for _, r := range reports {
		if r.Error == "" {
			successCount++
		}
		if r.Matched {
			matchedCount++
		}
	}
	propagated := matchedCount > 0 && (matchedCount == successCount || (successCount == 0 && false))
	summary := ""
	switch {
	case successCount == 0:
		summary = "公共 DoH 节点均无法访问，请检查服务器外网连通性"
	case proxied && matchedCount > 0:
		summary = fmt.Sprintf("已由 Cloudflare 代理生效（%d/%d 个公共节点返回边缘 IP）", matchedCount, successCount)
	case matchedCount == successCount:
		summary = fmt.Sprintf("公网解析已完全生效（%d/%d 个 DoH 节点一致匹配）", matchedCount, successCount)
	case matchedCount > 0:
		summary = fmt.Sprintf("部分节点已生效（%d/%d），其余节点可能仍在 TTL 缓存传播期", matchedCount, successCount)
	default:
		summary = "公网解析与目标 IP 不一致（可能存在旧缓存、冲突 CNAME 或权重记录）"
	}
	return &DoHVerifyResult{
		Record:      fqdn,
		ExpectedIPs: want,
		Proxied:     proxied,
		Propagated:  propagated,
		Summary:     summary,
		CheckedAt:   time.Now().Unix(),
		Resolvers:   reports,
	}, nil
}

func querySingleDoH(ctx context.Context, cli *http.Client, ep dohEndpoint, fqdn string, want []string, proxied bool) DoHResolverReport {
	rep := DoHResolverReport{Name: ep.Name, ResolvedIPs: []string{}}
	start := time.Now()
	qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	u, err := url.Parse(ep.URL)
	if err != nil {
		rep.Error = err.Error()
		return rep
	}
	q := u.Query()
	q.Set("name", fqdn)
	q.Set("type", "A")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(qCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		rep.Error = err.Error()
		return rep
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := cli.Do(req)
	rep.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		rep.Error = "请求失败: " + err.Error()
		return rep
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		rep.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return rep
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		rep.Error = err.Error()
		return rep
	}
	var payload struct {
		Status int `json:"Status"`
		Answer []struct {
			Type int    `json:"type"`
			TTL  int    `json:"TTL"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		rep.Error = "响应 JSON 解析失败"
		return rep
	}
	rep.Status = payload.Status
	minTTL := 0
	for _, ans := range payload.Answer {
		if ans.Type != 1 { // A record only
			continue
		}
		if ip := net.ParseIP(strings.TrimSpace(ans.Data)); ip != nil && ip.To4() != nil {
			s := ip.To4().String()
			if !slices.Contains(rep.ResolvedIPs, s) {
				rep.ResolvedIPs = append(rep.ResolvedIPs, s)
			}
			if ans.TTL > 0 && (minTTL == 0 || ans.TTL < minTTL) {
				minTTL = ans.TTL
			}
		}
	}
	slices.Sort(rep.ResolvedIPs)
	rep.MinTTL = minTTL
	if proxied {
		rep.Matched = payload.Status == 0 && len(rep.ResolvedIPs) > 0
	} else if len(want) > 0 {
		rep.Matched = payload.Status == 0 && slices.Equal(rep.ResolvedIPs, want)
	} else {
		rep.Matched = payload.Status == 0 && len(rep.ResolvedIPs) > 0
	}
	return rep
}
