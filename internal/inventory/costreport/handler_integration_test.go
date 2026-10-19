package costreport_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/inventory/costreport"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// ۶۷: کاربر فقط‌انبار ← 403 روی همه‌ی مسیرها (گزارش، کاردکس، Excel، Drill-down)؛ کاربر مجاز ← 200 با فی و مبلغ
func TestAccountingReportsPermission(t *testing.T) {
	e := setup(t)
	v := e.product("700", "قطعه")
	e.doc("INV_R_OPENING", e.w1, day(1), nil, false, line{v: v, qty: 10, cost: 100})
	e.doc("INV_R_OTHER", e.w1, day(2), nil, false, line{v: v, qty: 10, cost: 200})
	e.doc("INV_I_CONSUMPTION", e.w1, day(3), nil, false, line{v: v, qty: 15})
	ks := e.kardex(costreport.FIFO, rng(1, 30))
	var perms []string
	mods := []string{"INV"}
	router := chi.NewRouter()
	costreport.NewHandler(e.core).RegisterRoutes(router, func(n http.Handler) http.Handler { return n }, func(n http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithActiveModules(contextkey.WithTenantID(r.Context(), e.tn), mods)
			n.ServeHTTP(w, r.WithContext(contextkey.WithPermissions(ctx, perms)))
		})
	})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	q := "from=2026-06-01&to=2026-06-30"
	paths := []string{
		"/inventory/accounting-reports/stock-card?method=weighted-average&" + q,
		"/inventory/accounting-reports/stock-card?method=fifo&format=xlsx&" + q,
		"/inventory/accounting-reports/kardex?method=fifo&" + q,
		"/inventory/accounting-reports/kardex?method=weighted-average&format=xlsx&" + q,
		"/inventory/accounting-reports/fifo/issues/" + ks[2].MovementID.String(),
		"/inventory/accounting-reports/fifo/layers?variant_id=" + v.String() + "&as_of=2026-06-30",
	}
	perms = []string{"inv:report:read", "inv:stock:read", "acc:report:read"} // انبار و حسابداری عمومی، بدون مجوز مستقل
	for _, p := range paths {
		if w := get(p); w.Code != http.StatusForbidden {
			t.Errorf("بدون مجوز %s: %d", p, w.Code)
		}
	}
	perms = []string{costreport.Permission}
	for _, p := range paths {
		if w := get(p); w.Code != 200 {
			t.Errorf("مجاز %s: %d %s", p, w.Code, w.Body.String()[:min(200, w.Body.Len())])
		}
	}
	body := get(paths[0]).Body.String()
	if !strings.Contains(body, `"in_amount":"3000"`) || !strings.Contains(body, `"ending_unit_cost":"150"`) {
		t.Errorf("کارت میانگین موزون: %s", body)
	}
	// خروجی Excel: سربرگ (روش، بازه، انبار) و «فی»؛ هرگز «نرخ»
	x := xlsxText(t, get(paths[3]).Body.Bytes())
	for _, want := range []string{"میانگین موزون متحرک", "همه‌ی انبارها", "ورود — فی", "مانده — مبلغ", "جمع بازه"} {
		if !strings.Contains(x, want) {
			t.Errorf("Excel کاردکس فاقد %q", want)
		}
	}
	if strings.Contains(x, "نرخ") {
		t.Error("در خروجی «نرخ» به‌کار رفته است")
	}
	// بدون ماژول انبار ← بسته
	mods = []string{"ACC"}
	if w := get(paths[0]); w.Code == 200 {
		t.Error("بدون ماژول انبار باید بسته باشد")
	}
	// روش نامعتبر و بازه‌ی نادرست
	mods = []string{"INV"}
	if w := get("/inventory/accounting-reports/kardex?method=lifo&" + q); w.Code != 400 {
		t.Errorf("روش نامعتبر: %d", w.Code)
	}
	if w := get("/inventory/accounting-reports/kardex?method=fifo&from=2026-06-30&to=2026-06-01"); w.Code != 400 {
		t.Errorf("بازه‌ی وارونه: %d", w.Code)
	}
}

func xlsxText(t *testing.T, b []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/") || f.Name == "xl/sharedStrings.xml" {
			rc, _ := f.Open()
			x, _ := io.ReadAll(rc)
			rc.Close()
			sb.Write(x)
		}
	}
	return sb.String()
}
