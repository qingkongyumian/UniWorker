package handler

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// trustedProxyRealIPMiddleware only trusts X-Forwarded-For / X-Real-IP when the TCP peer
// is a loopback/private reverse proxy (e.g. Caddy/Nginx). Direct public clients cannot spoof it.
func trustedProxyRealIPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.TrimSpace(r.RemoteAddr)
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if peerIP := net.ParseIP(host); peerIP != nil && isPrivateOrReservedIP(peerIP) {
			if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
				first := strings.TrimSpace(strings.Split(xff, ",")[0])
				if net.ParseIP(first) != nil {
					r.RemoteAddr = first
				}
			} else if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
				if net.ParseIP(xri) != nil {
					r.RemoteAddr = xri
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func maxBodyBytesMiddleware(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) requireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[strings.ToLower(r)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := s.currentPrincipal(r)
			if !allowed[strings.ToLower(p.Role)] {
				writeErr(w, http.StatusForbidden, "权限不足：当前角色无权执行此操作")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// loginRateLimiter enforces a per-IP sliding-window limit on failed logins.
type loginRateLimiter struct {
	mu       sync.Mutex
	maxFails int
	window   time.Duration
	fails    map[string][]time.Time
}

func newLoginRateLimiter(maxFails int, window time.Duration) *loginRateLimiter {
	return &loginRateLimiter{
		maxFails: maxFails,
		window:   window,
		fails:    make(map[string][]time.Time),
	}
}

func (l *loginRateLimiter) clientKey(r *http.Request) string {
	ip := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	return ip
}

func (l *loginRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	hist := l.fails[ip]
	kept := hist[:0]
	for _, t := range hist {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, ip)
		return true
	}
	l.fails[ip] = kept
	return len(kept) < l.maxFails
}

func (l *loginRateLimiter) recordFail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	hist := l.fails[ip]
	kept := hist[:0]
	for _, t := range hist {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	l.fails[ip] = append(kept, now)
}

func (l *loginRateLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, ip)
}

var blockedMetaHosts = map[string]bool{
	"localhost":                 true,
	"metadata.tencentyun.com":   true,
	"metadata.google.internal":  true,
	"metadata.aliyun.internal":  true,
	"instance-data.ec2.internal": true,
}

func isPrivateOrReservedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

// validateExternalURL prevents SSRF when center server probes user-supplied MCP endpoints.
func validateExternalURL(rawURL string, allowPrivate bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return errors.New("无效的 Endpoint URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("安全拦截：仅允许 http/https 协议，拒绝 %q", u.Scheme)
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return errors.New("Endpoint URL 缺少主机名")
	}
	if !allowPrivate && blockedMetaHosts[host] {
		return fmt.Errorf("安全拦截：禁止探测本地或云元数据地址 %q", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !allowPrivate && isPrivateOrReservedIP(ip) {
			return fmt.Errorf("安全拦截：禁止探测内网或保留地址 %s", ip.String())
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("DNS 解析失败: %w", err)
	}
	if len(ips) == 0 {
		return errors.New("DNS 未返回有效 IP")
	}
	if !allowPrivate {
		for _, ip := range ips {
			if isPrivateOrReservedIP(ip) {
				return fmt.Errorf("安全拦截：域名解析指向内网或保留地址 (%s)", ip.String())
			}
		}
	}
	return nil
}

var reBadShellChars = regexp.MustCompile("[`$;|&<>\\r\\n]")

func sanitizeNetworkZone(zone string) (string, error) {
	z := strings.TrimSpace(zone)
	if z == "" {
		return "office-dev", nil
	}
	if len(z) > 48 {
		return "", errors.New("networkZone 长度不能超过 48 字符")
	}
	if reBadShellChars.MatchString(z) {
		return "", errors.New("networkZone 包含非法字符")
	}
	return z, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
