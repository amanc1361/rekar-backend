package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/jwt"
)

func TestSupportPolicy(t *testing.T) {
	for _, tc := range []struct {
		method, path, mode string
		want               bool
	}{
		{"GET", "/api/v1/store/sales", "read_only", true},
		{"GET", "/api/v1/store/sales", "", true}, // توکن قدیمی = فقط‌خواندنی
		{"POST", "/api/v1/store/sales", "read_only", false},
		{"PUT", "/api/v1/accounting/journal/1", "read_only", false},
		{"DELETE", "/api/v1/store/sales/1", "read_only", false},
		{"POST", "/api/v1/store/sales", "write", true},
		{"DELETE", "/api/v1/store/sales/1", "write", true},
		// حساس در هر دو حالت بسته
		{"GET", "/api/v1/backup", "read_only", false},
		{"GET", "/api/v1/backup/1/download", "write", false},
		{"POST", "/api/v1/backup/1/restore", "write", false},
		{"DELETE", "/api/v1/backup/1", "write", false},
		{"PUT", "/api/v1/auth/change-password", "write", false},
		{"GET", "/api/v1/auth/me", "read_only", true},
		{"GET", "/api/v1/accounting/reports/export", "read_only", false},
		{"GET", "/api/v1/accounting/reports/export", "write", false},
	} {
		if ok, _ := supportAllowed(tc.method, tc.path, tc.mode); ok != tc.want {
			t.Errorf("%s %s mode=%q: got %v want %v", tc.method, tc.path, tc.mode, ok, tc.want)
		}
	}
}

func TestSupportMiddlewareModesAndContext(t *testing.T) {
	j := jwt.NewService(config.JWTConfig{Secret: "support-test", AccessExpiry: time.Hour, RefreshExpiry: time.Hour})
	user, actor, id := uuid.New(), uuid.New(), uuid.New()
	ro, _ := j.GenerateSupport(user, actor, id, time.Now().Add(time.Minute))
	wr, _ := j.GenerateSupportMode(user, actor, id, jwt.SupportModeWrite, time.Now().Add(time.Minute))

	run := func(tok, method, path string) (int, *http.Request) {
		var seen *http.Request
		mw := NewAuth(j, func(string) bool { return false }, func(r *http.Request, c *jwt.Claims) bool { return true })
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = r
			w.WriteHeader(204)
		})).ServeHTTP(w, req)
		return w.Code, seen
	}

	if code, _ := run(ro, "POST", "/api/v1/store/sales"); code != 403 {
		t.Fatalf("read-only support write: got %d want 403", code)
	}
	if code, _ := run(ro, "GET", "/api/v1/backup/1/download"); code != 403 {
		t.Fatalf("read-only support backup download: got %d want 403", code)
	}
	code, seen := run(wr, "POST", "/api/v1/store/sales")
	if code != 204 {
		t.Fatalf("write support: got %d want 204", code)
	}
	if !contextkey.IsSupport(seen.Context()) ||
		contextkey.SupportActorID(seen.Context()) != actor ||
		contextkey.SupportSessionID(seen.Context()) != id ||
		contextkey.SupportMode(seen.Context()) != jwt.SupportModeWrite ||
		contextkey.UserID(seen.Context()) != user {
		t.Fatal("support identity not propagated to context")
	}
}
