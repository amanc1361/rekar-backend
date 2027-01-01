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
	RegisterRoutes(r, &Handler{})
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

func TestLegacyPricingWritesClosedReadsOpen(t *testing.T) {
	h := testRouter()
	ctx := contextkey.WithPermissions(context.Background(),
		[]string{"sales:pricelist:read", "sales:pricelist:manage", "sales:coupon:read", "sales:coupon:manage"})
	checkClosed(t, h, ctx, [][2]string{
		{http.MethodPost, "/sales/pricelists"},
		{http.MethodPut, "/sales/pricelists/00000000-0000-0000-0000-000000000001"},
		{http.MethodDelete, "/sales/pricelists/00000000-0000-0000-0000-000000000001"},
		{http.MethodPost, "/sales/pricelists/00000000-0000-0000-0000-000000000001/items"},
		{http.MethodPost, "/sales/pricelists/00000000-0000-0000-0000-000000000001/items/bulk"},
		{http.MethodDelete, "/sales/pricelists/00000000-0000-0000-0000-000000000001/items/00000000-0000-0000-0000-000000000001"},
		{http.MethodPut, "/sales/customers/00000000-0000-0000-0000-000000000001/pricelist"},
		{http.MethodPost, "/sales/coupons"},
		{http.MethodPut, "/sales/coupons/00000000-0000-0000-0000-000000000001"},
		{http.MethodDelete, "/sales/coupons/00000000-0000-0000-0000-000000000001"},
	})
	checkHistoricalOpen(t, h, ctx, [][2]string{
		{http.MethodGet, "/sales/pricelists"},
		{http.MethodGet, "/sales/pricelists/00000000-0000-0000-0000-000000000001"},
		{http.MethodGet, "/sales/pricelists/00000000-0000-0000-0000-000000000001/items"},
		{http.MethodPost, "/sales/pricelists/resolve"},
		{http.MethodGet, "/sales/coupons"},
		{http.MethodGet, "/sales/coupons/00000000-0000-0000-0000-000000000001"},
		{http.MethodPost, "/sales/coupons/validate"},
	})
}
