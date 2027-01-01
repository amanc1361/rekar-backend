package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// هندلر با usecase nil است؛ رسیدن به هندلر panic و recover آن را 500 می‌کند.
// پس 410 یعنی نوشتنی قدیمی بسته، 403 یعنی بدون مجوز، و 500 یعنی GET تاریخی
// از گیت رد شده و به هندلر رسیده است.
func testRouter() http.Handler {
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
	pass := func(next http.Handler) http.Handler { return next }
	(&Handler{}).RegisterRoutes(r, pass, pass)
	return r
}

func call(t *testing.T, h http.Handler, method, path string, ctx context.Context) int {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, nil).WithContext(ctx))
	return w.Code
}

func checkClosed(t *testing.T, h http.Handler, ctx context.Context, routes [][2]string) {
	t.Helper()
	for _, rt := range routes {
		if code := call(t, h, rt[0], rt[1], ctx); code != http.StatusGone {
			t.Errorf("%s %s با مجوز: %d، انتظار 410", rt[0], rt[1], code)
		}
		if code := call(t, h, rt[0], rt[1], context.Background()); code != http.StatusForbidden {
			t.Errorf("%s %s بدون مجوز: %d، انتظار 403", rt[0], rt[1], code)
		}
	}
}

func checkHistoricalOpen(t *testing.T, h http.Handler, ctx context.Context, routes [][2]string) {
	t.Helper()
	for _, rt := range routes {
		if code := call(t, h, rt[0], rt[1], ctx); code == http.StatusGone || code == http.StatusForbidden {
			t.Errorf("%s %s تاریخی با مجوز نباید %d بگیرد", rt[0], rt[1], code)
		}
	}
}

func TestLegacySalesWritesClosedReadsOpen(t *testing.T) {
	h := testRouter()
	ctx := contextkey.WithActiveModules(context.Background(), []string{"SAL"})
	ctx = contextkey.WithPermissions(ctx, []string{
		"sales:customer:read", "sales:invoice:read", "sales:invoice:create",
		"sales:invoice:update", "sales:invoice:delete", "sales:invoice:confirm",
		"sales:invoice:void", "sales:payment:read", "sales:payment:create",
		"sales:payment:void", "sales:settings:read", "sales:settings:update",
		"sales:report:read"})
	// نوشتنی با مجوز 410 می‌گیرد؛ بدون مجوز ولی با ماژول 403.
	noPerm := contextkey.WithActiveModules(context.Background(), []string{"SAL"})
	for _, rt := range [][2]string{
		{http.MethodPost, "/sales/documents"},
		{http.MethodPut, "/sales/documents/00000000-0000-0000-0000-000000000001"},
		{http.MethodDelete, "/sales/documents/00000000-0000-0000-0000-000000000001"},
		{http.MethodPost, "/sales/documents/00000000-0000-0000-0000-000000000001/confirm"},
		{http.MethodPost, "/sales/documents/00000000-0000-0000-0000-000000000001/void"},
		{http.MethodPost, "/sales/documents/00000000-0000-0000-0000-000000000001/convert-to-invoice"},
		{http.MethodPost, "/sales/documents/00000000-0000-0000-0000-000000000001/duplicate"},
		{http.MethodPost, "/sales/documents/00000000-0000-0000-0000-000000000001/create-return"},
		{http.MethodPost, "/sales/documents/00000000-0000-0000-0000-000000000001/lines/00000000-0000-0000-0000-000000000001/attachments"},
		{http.MethodDelete, "/sales/attachments/00000000-0000-0000-0000-000000000001"},
		{http.MethodPost, "/sales/payments"},
		{http.MethodPost, "/sales/payments/{id}/void"},
		{http.MethodPut, "/sales/settings"},
	} {
		if code := call(t, h, rt[0], rt[1], ctx); code != http.StatusGone {
			t.Errorf("%s %s با مجوز: %d، انتظار 410", rt[0], rt[1], code)
		}
		if code := call(t, h, rt[0], rt[1], noPerm); code != http.StatusForbidden {
			t.Errorf("%s %s بدون مجوز: %d، انتظار 403", rt[0], rt[1], code)
		}
	}
	checkHistoricalOpen(t, h, ctx, [][2]string{
		{http.MethodGet, "/sales/documents"},
		{http.MethodGet, "/sales/documents/00000000-0000-0000-0000-000000000001"},
		{http.MethodGet, "/sales/documents/00000000-0000-0000-0000-000000000001/attachments"},
		{http.MethodGet, "/sales/documents/00000000-0000-0000-0000-000000000001/returns"},
		{http.MethodGet, "/sales/documents/00000000-0000-0000-0000-000000000001/agents"},
		{http.MethodGet, "/sales/customers/00000000-0000-0000-0000-000000000001/outstanding-invoices"},
		{http.MethodGet, "/sales/payments"},
		{http.MethodGet, "/sales/payments/{id}/allocations"},
		{http.MethodGet, "/sales/settings"},
		{http.MethodGet, "/sales/reports/summary"},
	})
}
