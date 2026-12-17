package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

var allowLoopbackForTest atomic.Bool

// SetAllowLoopbackForTest permits 127.0.0.0/8 and ::1 in outbound SSRF checks
// strictly during unit tests using httptest.NewServer. Cloud metadata ranges
// (100.64.0.0/10 and 169.254.0.0/16) remain unconditionally blocked.
func SetAllowLoopbackForTest(allow bool) {
	allowLoopbackForTest.Store(allow)
}

var (
	blockedIPv4Prefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),       // Unspecified / current network
		netip.MustParsePrefix("10.0.0.0/8"),      // RFC 1918 private
		netip.MustParsePrefix("100.64.0.0/10"),   // RFC 6598 CGNAT & Alibaba Cloud metadata (100.100.100.200)
		netip.MustParsePrefix("127.0.0.0/8"),     // Loopback
		netip.MustParsePrefix("169.254.0.0/16"),  // Link-local & cloud metadata (169.254.169.254)
		netip.MustParsePrefix("172.16.0.0/12"),   // RFC 1918 private (incl. Docker bridge)
		netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
		netip.MustParsePrefix("192.168.0.0/16"),  // RFC 1918 private
		netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking
		netip.MustParsePrefix("224.0.0.0/4"),     // Multicast
		netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / broadcast
	}
	blockedIPv6Prefixes = []netip.Prefix{
		netip.MustParsePrefix("::/128"),      // Unspecified
		netip.MustParsePrefix("::1/128"),     // Loopback
		netip.MustParsePrefix("fe80::/10"),   // Link-local
		netip.MustParsePrefix("fc00::/7"),    // Unique local (ULA)
		netip.MustParsePrefix("ff00::/8"),    // Multicast
		netip.MustParsePrefix("100::/64"),    // Discard-only
		netip.MustParsePrefix("2001:db8::/32"),
	}
	loopbackIPv4Prefix = netip.MustParsePrefix("127.0.0.0/8")
	loopbackIPv6Prefix = netip.MustParsePrefix("::1/128")
	docTestPrefixes    = []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
	}
	regionIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	hostPortChars   = regexp.MustCompile(`^[A-Za-z0-9.:\-\[\]]+$`)

	reTgBotToken    = regexp.MustCompile(`/bot[0-9]{5,20}:[A-Za-z0-9_-]{10,}`)
	reEncSecret     = regexp.MustCompile(`ENC1[A-Za-z0-9+/=]{16,}`)
	reProbeToken    = regexp.MustCompile(`\becsp_[A-Za-z0-9_-]{12,}`)
	reAPIKeyToken   = regexp.MustCompile(`\becsk_[A-Za-z0-9_-]{12,}`)
	reQuerySecrets  = regexp.MustCompile(`(?i)(AccessKeySecret|Signature|X-Setup-Token|api_key|password|secret|token)=([^&\s"']+)`)
	reBearerHeader  = regexp.MustCompile(`(?i)(Authorization:\s*(?:Bearer|Basic)\s+)[^\s"']+`)
	reUserInfoInURL = regexp.MustCompile(`(https?://[^/\s:@]+:)[^@\s/]+(@)`)
)

// IsPublicRoutableIP reports whether ip is a globally routable public IP address,
// explicitly rejecting loopback, RFC 1918, link-local (169.254.0.0/16), and
// Alibaba Cloud CGNAT/metadata (100.64.0.0/10, including 100.100.100.200).
// Note: RFC 5737 TEST-NET addresses are permitted as synthetic public fixtures
// for DNS/rotation unit tests, while real private/metadata ranges are always denied.
func IsPublicRoutableIP(ip net.IP) bool {
	if len(ip) == 0 {
		return false
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsValid() || !addr.IsGlobalUnicast() {
		return false
	}
	if addr.Is4() {
		for _, p := range docTestPrefixes {
			if p.Contains(addr) {
				return true
			}
		}
		for _, p := range blockedIPv4Prefixes {
			if p.Contains(addr) {
				return false
			}
		}
		return true
	}
	for _, p := range blockedIPv6Prefixes {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

// IsAllowedOutboundAddr checks whether a resolved netip.Addr may be dialed by
// outbound webhook/notification/backup clients. Unlike IsPublicRoutableIP, it
// also blocks RFC 5737 documentation ranges unless loopback test mode is active
// (and even in test mode ONLY 127.0.0.0/8 and ::1 are relaxed; 100.64.0.0/10 and
// 169.254.0.0/16 are ALWAYS blocked).
func IsAllowedOutboundAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if allowLoopbackForTest.Load() {
		if (addr.Is4() && loopbackIPv4Prefix.Contains(addr)) || (addr.Is6() && loopbackIPv6Prefix.Contains(addr)) {
			return true
		}
	}
	if !addr.IsGlobalUnicast() {
		return false
	}
	if addr.Is4() {
		for _, p := range blockedIPv4Prefixes {
			if p.Contains(addr) {
				return false
			}
		}
		for _, p := range docTestPrefixes {
			if p.Contains(addr) {
				return false
			}
		}
		return true
	}
	for _, p := range blockedIPv6Prefixes {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

// ValidateOutboundURL parses rawURL, enforces scheme rules, and immediately
// rejects literal private/metadata IP hosts before any network dial occurs.
func ValidateOutboundURL(rawURL string, allowHTTP bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u == nil {
		return nil, fmt.Errorf("目标 URL 格式无效")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && (!allowHTTP || scheme != "http") {
		if allowHTTP {
			return nil, fmt.Errorf("目标 URL 仅支持 http 或 https 协议")
		}
		return nil, fmt.Errorf("目标 URL 仅支持 https 协议")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return nil, fmt.Errorf("目标 URL 缺少主机名")
	}
	if strings.EqualFold(host, "localhost") && !allowLoopbackForTest.Load() {
		return nil, fmt.Errorf("禁止访问内网、本机或云元数据地址")
	}
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !IsAllowedOutboundAddr(ip) {
			return nil, fmt.Errorf("禁止访问内网、本机或云元数据地址")
		}
	}
	return u, nil
}

// SafeDialContext resolves DNS once per dial and refuses connections to
// loopback, RFC 1918, link-local (169.254.0.0/16), or CGNAT/metadata (100.64.0.0/10),
// preventing both direct SSRF and DNS-rebinding attacks.
func SafeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("目标地址无效")
	}
	host = strings.TrimSpace(host)
	if host == "" || port == "" {
		return nil, fmt.Errorf("目标地址缺少主机或端口")
	}
	if strings.EqualFold(host, "localhost") && !allowLoopbackForTest.Load() {
		return nil, fmt.Errorf("禁止连接内网、本机或云元数据地址")
	}

	var addrs []netip.Addr
	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		addrs = []netip.Addr{ip}
	} else {
		resolved, lookupErr := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if lookupErr != nil {
			return nil, lookupErr
		}
		if len(resolved) == 0 {
			return nil, fmt.Errorf("无法解析目标主机地址")
		}
		addrs = resolved
	}

	for _, addr := range addrs {
		if !IsAllowedOutboundAddr(addr) {
			return nil, fmt.Errorf("禁止连接内网、本机或云元数据地址")
		}
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var lastErr error
	for _, addr := range addrs {
		target := net.JoinHostPort(addr.Unmap().String(), port)
		conn, dialErr := dialer.DialContext(ctx, network, target)
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("连接目标主机失败")
}

// NewSafeHTTPClient builds an *http.Client protected by SafeDialContext and
// strict redirect validation (blocking HTTPS->HTTP downgrades, cross-host
// Authorization header leaks, and private/metadata redirect targets).
func NewSafeHTTPClient(timeout time.Duration, followRedirects bool) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	transport := &http.Transport{
		DialContext:           SafeDialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		IdleConnTimeout:       30 * time.Second,
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
	if !followRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		return client
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("重定向次数过多")
		}
		prev := via[len(via)-1]
		if strings.EqualFold(prev.URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
			return fmt.Errorf("禁止从 HTTPS 降级重定向至非加密协议")
		}
		if _, err := ValidateOutboundURL(req.URL.String(), true); err != nil {
			return err
		}
		if !strings.EqualFold(prev.URL.Host, req.URL.Host) {
			req.Header.Del("Authorization")
		}
		return nil
	}
	return client
}

// ValidRegionID validates Alibaba Cloud region identifiers (e.g. "cn-hongkong",
// "ap-southeast-1") and rejects URL authority/path/query injection payloads.
func ValidRegionID(region string) bool {
	region = strings.TrimSpace(region)
	if len(region) < 1 || len(region) > 48 {
		return false
	}
	return regionIDPattern.MatchString(region)
}

// ValidHostHeader validates HTTP Host / X-Forwarded-Host values so they cannot
// contain path/query delimiters, whitespace, quotes, or shell metacharacters.
func ValidHostHeader(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" || len(host) > 255 || !hostPortChars.MatchString(host) {
		return false
	}
	if strings.Contains(host, "..") {
		return false
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		if h == "" || p == "" {
			return false
		}
		return true
	}
	return !strings.Contains(host, ":")
}

// RedactLogMessage scrubs sensitive tokens, URL userinfo, bot path secrets,
// and encrypted blobs before persisting log entries or returning errors.
func RedactLogMessage(msg string) string {
	if msg == "" {
		return ""
	}
	out := reTgBotToken.ReplaceAllString(msg, "/bot[已隐藏]")
	out = reEncSecret.ReplaceAllString(out, "[已隐藏密文]")
	out = reProbeToken.ReplaceAllString(out, "ecsp_[已隐藏]")
	out = reAPIKeyToken.ReplaceAllString(out, "ecsk_[已隐藏]")
	out = reQuerySecrets.ReplaceAllString(out, "${1}=[已隐藏]")
	out = reBearerHeader.ReplaceAllString(out, "${1}[已隐藏]")
	out = reUserInfoInURL.ReplaceAllString(out, "${1}[已隐藏]${2}")
	return out
}
