package security

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ipWindow struct {
	timestamps []time.Time
}

// IPRateLimiter enforces a sliding-window request limit per client IP.
type IPRateLimiter struct {
	mu                sync.Mutex
	clients           map[string]*ipWindow
	limit             int
	window            time.Duration
	trustProxyHeaders bool
}

func NewIPRateLimiter(limit int, window time.Duration, trustProxyHeaders bool) *IPRateLimiter {
	if limit <= 0 {
		limit = 60
	}
	if window <= 0 {
		window = time.Minute
	}
	return &IPRateLimiter{
		clients:           make(map[string]*ipWindow),
		limit:             limit,
		window:            window,
		trustProxyHeaders: trustProxyHeaders,
	}
}

func (rl *IPRateLimiter) Allow(ip string) bool {
	now := time.Now()
	cutoff := now.Add(-rl.window)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	win, ok := rl.clients[ip]
	if !ok {
		win = &ipWindow{}
		rl.clients[ip] = win
	}

	// Prune expired timestamps
	kept := win.timestamps[:0]
	for _, ts := range win.timestamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	win.timestamps = kept

	if len(win.timestamps) >= rl.limit {
		return false
	}

	win.timestamps = append(win.timestamps, now)
	return true
}

func (rl *IPRateLimiter) Middleware(next http.Handler) http.Handler {
	return rl.MiddlewareWithSkip(nil)(next)
}

// MiddlewareWithSkip enforces the IP rate limit unless skipFn returns true (e.g. verified VIP pass).
func (rl *IPRateLimiter) MiddlewareWithSkip(skipFn func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skipFn != nil && skipFn(r) {
				next.ServeHTTP(w, r)
				return
			}
			ip := ExtractClientIP(r, rl.trustProxyHeaders)
			if !rl.Allow(ip) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"success": false,
					"error":   "daily AI usage limit reached (10/day) — please try again later or enter a VIP pass",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ExtractClientIP resolves the visitor IP, optionally trusting Cloudflare/proxy headers in production.
func ExtractClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			return cfIP
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			if idx := strings.Index(xff, ","); idx > 0 {
				return strings.TrimSpace(xff[:idx])
			}
			return xff
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}
