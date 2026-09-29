package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestAllowedAndRequirePermission(t *testing.T) {
	owner := contextkey.WithIsOwner(context.Background(), true)
	acc := contextkey.WithPermissions(context.Background(), []string{"inv:report:read", "acc:report:read"})
	inv := contextkey.WithPermissions(context.Background(), []string{"inv:report:read"})
	for name, c := range map[string]struct {
		ctx  context.Context
		want bool
	}{"مالک": {owner, true}, "حسابدار": {acc, true}, "انباردار": {inv, false}, "هیچ": {context.Background(), false}} {
		if got := Allowed(c.ctx, "acc:report:read"); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
		w := httptest.NewRecorder()
		RequirePermission("acc:report:read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })).
			ServeHTTP(w, httptest.NewRequest("GET", "/", nil).WithContext(c.ctx))
		if (w.Code == 200) != c.want {
			t.Errorf("middleware برای %s: %d", name, w.Code)
		}
	}
	if !Allowed(inv, "x", "inv:report:read") {
		t.Error("چند کد با «یا» بررسی می‌شوند")
	}
}
