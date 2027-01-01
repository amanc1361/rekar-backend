package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// هندلر با usecase nil است؛ رسیدن درخواست به هندلر panic می‌کند و recover
// آن را 500 می‌کند. پس 403 یعنی گیت مجوز بسته و 500 یعنی گیت باز شده است.
func adminRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			defer func() {
				if recover() != nil {
					w.WriteHeader(http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(w, req)
		})
	})
	RegisterAdminRoutes(r, &Handler{})
	return r
}

func call(t *testing.T, h http.Handler, method, path string, ctx context.Context) int {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, nil).WithContext(ctx))
	return w.Code
}

func TestVisitorCredentialRequiresAgentPermission(t *testing.T) {
	h := adminRouter()
	agent := "00000000-0000-0000-0000-000000000001"
	routes := []struct{ method, path string }{
		{http.MethodGet, "/v1/sales/agents/" + agent + "/credential/"},
		{http.MethodPost, "/v1/sales/agents/" + agent + "/credential/"},
		{http.MethodPut, "/v1/sales/agents/" + agent + "/credential/"},
		{http.MethodDelete, "/v1/sales/agents/" + agent + "/credential/"},
		{http.MethodGet, "/v1/sales/agents/" + agent + "/sessions/"},
		{http.MethodDelete, "/v1/sales/agents/" + agent + "/sessions/"},
		{http.MethodGet, "/v1/sales/agent-credentials"},
	}
	// عضو عادی بدون مجوز بازاریاب: همه بسته‌اند.
	for _, rt := range routes {
		if code := call(t, h, rt.method, rt.path, context.Background()); code != http.StatusForbidden {
			t.Errorf("%s %s بدون مجوز: %d، انتظار 403", rt.method, rt.path, code)
		}
	}
	// مجوز خواندن فقط خواندن را باز می‌کند، نه تغییر رمز/حذف/ابطال جلسه.
	readCtx := contextkey.WithPermissions(context.Background(), []string{"sales:agent:read"})
	if code := call(t, h, http.MethodGet, routes[0].path, readCtx); code == http.StatusForbidden {
		t.Error("خواندن credential با sales:agent:read باید از گیت رد شود")
	}
	for _, rt := range routes[1:5] {
		if rt.method == http.MethodGet {
			continue
		}
		if code := call(t, h, rt.method, rt.path, readCtx); code != http.StatusForbidden {
			t.Errorf("%s %s با مجوز فقط‌خواندن: %d، انتظار 403", rt.method, rt.path, code)
		}
	}
	if code := call(t, h, http.MethodDelete, routes[5].path, readCtx); code != http.StatusForbidden {
		t.Errorf("ابطال جلسه با مجوز فقط‌خواندن: %d، انتظار 403", code)
	}
	// manage و مالک از گیت رد می‌شوند.
	manageCtx := contextkey.WithPermissions(context.Background(), []string{"sales:agent:manage"})
	ownerCtx := contextkey.WithIsOwner(context.Background(), true)
	for _, rt := range routes {
		if code := call(t, h, rt.method, rt.path, manageCtx); code == http.StatusForbidden {
			t.Errorf("%s %s با sales:agent:manage نباید 403 بگیرد", rt.method, rt.path)
		}
		if code := call(t, h, rt.method, rt.path, ownerCtx); code == http.StatusForbidden {
			t.Errorf("%s %s برای مالک نباید 403 بگیرد", rt.method, rt.path)
		}
	}
}
