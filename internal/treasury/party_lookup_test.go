package treasury_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/treasury"
)

func TestPartyLookup(t *testing.T) {
	e := setup(t)
	_, _ = e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, &treasury.VoucherInput{Date: "2026-07-01", PartyID: e.p1,
		Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(250)}}})
	h := treasury.NewHandler(e.db, e.acc, e.v, treasury.NewReports(e.db, detailactivity.NewReader(e.db)))
	router := chi.NewRouter()
	h.RegisterRoutes(router, func(n http.Handler) http.Handler { return n }, func(n http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n.ServeHTTP(w, r.WithContext(contextkey.WithPermissions(contextkey.WithActiveModules(contextkey.WithTenantID(r.Context(), e.tn), []string{"TREASURY"}), []string{"treasury:read"})))
		})
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/treasury/party-lookup?q=مشتری", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"balance":"-250"`) {
		t.Errorf("جست‌وجو: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/treasury/party-lookup/"+e.p2.String(), nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "تأمین‌کننده") {
		t.Errorf("اطلاعات طرف حساب: %d %s", w.Code, w.Body.String())
	}
}
