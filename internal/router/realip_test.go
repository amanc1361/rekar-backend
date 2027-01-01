package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func runRealIP(remoteAddr string, headers map[string]string) *http.Request {
	r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	r.RemoteAddr = remoteAddr
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	var seen *http.Request
	trustedProxyRealIP(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		seen = req
	})).ServeHTTP(httptest.NewRecorder(), r)
	return seen
}

// پشت Caddy: آخرین ورودی X-Forwarded-For آی‌پی واقعی مشتری است و
// ورودی جعلی مشتری و X-Real-IP نادیده گرفته می‌شوند.
func TestRealIPBehindCaddy(t *testing.T) {
	r := runRealIP("172.18.0.5:43210", map[string]string{
		"X-Forwarded-For": "1.2.3.4, 203.0.113.9",
		"X-Real-IP":       "1.2.3.4",
	})
	if r.RemoteAddr != "203.0.113.9" {
		t.Fatalf("client IP must be last forwarded entry, got %s", r.RemoteAddr)
	}
	if got := r.Header.Get("X-Forwarded-For"); got != "203.0.113.9" {
		t.Fatalf("forwarded header must be sanitized to client IP, got %s", got)
	}
	if r.Header.Get("X-Real-IP") != "" {
		t.Fatal("X-Real-IP must be stripped")
	}
}

// اتصال مستقیم به پورت بک‌اند: هدرهای forwarded جعلی نادیده گرفته می‌شوند.
func TestRealIPDirectConnectionIgnoresForwarded(t *testing.T) {
	r := runRealIP("198.51.100.7:43210", map[string]string{
		"X-Forwarded-For": "1.2.3.4",
		"X-Real-IP":       "1.2.3.4",
	})
	if r.RemoteAddr != "198.51.100.7" {
		t.Fatalf("direct peer IP must win, got %s", r.RemoteAddr)
	}
}

// پروکسی داخلی بدون هدر forwarded (فراخوانی داخلی فرانت): آی‌پی همتا می‌ماند.
func TestRealIPInternalCallWithoutForwarded(t *testing.T) {
	r := runRealIP("172.18.0.6:43210", nil)
	if r.RemoteAddr != "172.18.0.6" {
		t.Fatalf("peer IP must stay, got %s", r.RemoteAddr)
	}
}

// ورودی آخر خراب: کل هدر نادیده گرفته می‌شود.
func TestRealIPMalformedForwardedIgnored(t *testing.T) {
	r := runRealIP("172.18.0.5:43210", map[string]string{
		"X-Forwarded-For": "203.0.113.9, not-an-ip",
	})
	if r.RemoteAddr != "172.18.0.5" {
		t.Fatalf("malformed forwarded must be ignored, got %s", r.RemoteAddr)
	}
}
