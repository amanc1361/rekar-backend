package middleware

import (
	"context"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSharedPOSRequiresProductAndUserPermission(t *testing.T) {
	for _, tc := range []struct {
		modules    []string
		permission bool
		allowed    bool
	}{
		{[]string{"RETAIL"}, true, true}, {[]string{"STOREFRONT"}, true, true},
		{[]string{"SAL"}, true, false}, {nil, true, false}, {[]string{"RETAIL"}, false, false},
	} {
		ctx := contextkey.WithActiveModules(context.Background(), tc.modules)
		if tc.permission {
			ctx = contextkey.WithPermissions(ctx, []string{"store:pos:sell"})
		}
		h := RequireAnyModule("STOREFRONT", "RETAIL")(RequirePermission("store:pos:sell")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
		if (w.Code == http.StatusNoContent) != tc.allowed {
			t.Fatalf("modules=%v permission=%v: status %d", tc.modules, tc.permission, w.Code)
		}
	}
}
