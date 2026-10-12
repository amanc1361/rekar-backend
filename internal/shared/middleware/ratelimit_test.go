package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimit(t *testing.T) {
	h := RateLimit("t", 2, time.Minute)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	hit := func(ip string) int {
		r := httptest.NewRequest("POST", "/x", nil)
		r.RemoteAddr = ip + ":1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if hit("1.1.1.1") != 204 || hit("1.1.1.1") != 204 {
		t.Fatal("دو درخواست اول مجاز")
	}
	if hit("1.1.1.1") != 429 {
		t.Fatal("سومی باید ۴۲۹ شود")
	}
	if hit("2.2.2.2") != 204 {
		t.Fatal("IP دیگر جدا شمرده شود")
	}
	l := &limiter{limit: 1, period: time.Second, buckets: map[string]*window{}, sweep: time.Now()}
	now := time.Now()
	l.allow("k", now)
	if ok, _ := l.allow("k", now.Add(500*time.Millisecond)); ok {
		t.Fatal("در همان پنجره رد شود")
	}
	if ok, _ := l.allow("k", now.Add(1100*time.Millisecond)); !ok {
		t.Fatal("پنجره‌ی بعد دوباره مجاز")
	}
}
