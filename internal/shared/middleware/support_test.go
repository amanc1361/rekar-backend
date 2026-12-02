package middleware

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/jwt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSupportIsolation(t *testing.T) {
	j := jwt.NewService(config.JWTConfig{Secret: "support-test", AccessExpiry: time.Hour, RefreshExpiry: time.Hour})
	user, actor, id := uuid.New(), uuid.New(), uuid.New()
	tok, _ := j.GenerateSupport(user, actor, id, time.Now().Add(time.Minute))
	if _, err := j.ValidateAccess(tok); err == nil {
		t.Fatal("support accepted as normal access")
	}
	if _, err := j.ValidateRefresh(tok); err == nil {
		t.Fatal("support accepted as refresh")
	}
	for _, tc := range []struct {
		path, method string
		active       bool
		want         int
	}{
		{"/api/v1/auth/me", "GET", true, 204},
		{"/api/v1/auth/change-password", "PUT", true, 403},
		{"/api/v1/auth/profile", "PUT", true, 403},
		{"/api/v1/auth/logout", "POST", true, 403},
		{"/api/v1/tenants", "GET", false, 401},
		{"/api/v1/tenants", "GET", true, 204},
	} {
		t.Run(tc.method+tc.path+http.StatusText(tc.want), func(t *testing.T) {
			mw := NewAuth(j, func(string) bool { return false }, func(r *http.Request, c *jwt.Claims) bool {
				if c.UserID != user || c.ActorID != actor || c.SupportSessionID != id {
					t.Fatal("identity lost")
				}
				return tc.active
			})
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			w := httptest.NewRecorder()
			mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("got %d want %d", w.Code, tc.want)
			}
		})
	}
}
