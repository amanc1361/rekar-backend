package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/accounting/usecase/cost_center"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// مرکز هزینه از مسیر API: شش مرکز پیش‌فرض، و هر مرکز با تفصیلی نوع‌دارش
// ساخته، ویرایش و حذف می‌شود.
func TestCostCenters(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	ctx := context.Background()
	db, _ := pgxpool.New(ctx, dsn)
	defer db.Close()
	var tenant, user uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	// تریگر ثبت شرکت: کدینگ و مراکز هزینه‌ی پیش‌فرض
	_ = db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('مرکز', $1, $2) RETURNING id`, "cc-"+uuid.NewString()[:8], user).Scan(&tenant)

	h := &Handler{costCenterCRUD: cost_center.NewCRUDUseCase(repository.NewCostCenterRepo(db, repository.NewTafsiliRepo(db)))}
	r := chi.NewRouter()
	r.Get("/cc", h.ListCostCenters)
	r.Post("/cc", h.CreateCostCenter)
	r.Put("/cc/{id}", h.UpdateCostCenter)
	r.Delete("/cc/{id}", h.DeleteCostCenter)
	call := func(method, path string, body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req.WithContext(contextkey.WithTenantID(req.Context(), tenant)))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	detail := func(id string) (typ int, code, name string, active bool) {
		_ = db.QueryRow(ctx, `SELECT t.type_id, t.code, t.name, t.is_active FROM cost_centers c JOIN tafsili_accounts t ON t.id = c.accounting_detail_id WHERE c.id = $1`, id).Scan(&typ, &code, &name, &active)
		return
	}

	_, list := call("GET", "/cc", nil)
	items := list["data"].([]any)
	want := map[string]string{
		"3100001": "مرکز هزینه توزیع و فروش", "3100002": "مرکز هزینه اداری و تشکیلاتی",
		"3200001": "مرکز هزینه تولیدی 1", "3200002": "مرکز هزینه تولیدی 2",
		"3300001": "مرکز تعمیرات و نگهداری", "3300002": "مرکز سایر خدمات",
	}
	if len(items) != 6 {
		t.Fatalf("شش مرکز پیش‌فرض انتظار می‌رفت: %d", len(items))
	}
	for _, it := range items {
		m := it.(map[string]any)
		if want[m["code"].(string)] != m["name"] {
			t.Errorf("مرکز پیش‌فرض: %v %v", m["code"], m["name"])
		}
	}
	if _, l := call("GET", "/cc?center_type=production", nil); len(l["data"].([]any)) != 2 {
		t.Error("فیلتر نوع تولیدی: ۲ مرکز")
	}

	// ساخت: تفصیلی نوع ۳۲ با کد بعدی
	code, c := call("POST", "/cc", map[string]any{"name": "خط مونتاژ", "center_type": "production"})
	if code != 201 {
		t.Fatalf("ساخت: %d %v", code, c)
	}
	id := c["data"].(map[string]any)["id"].(string)
	if typ, tc, name, _ := detail(id); typ != 32 || tc != "3200003" || name != "خط مونتاژ" {
		t.Errorf("تفصیلی مرکز تازه: نوع ۳۲ و کد ۳۲۰۰۰۰۳ انتظار می‌رفت: %d %s %s", typ, tc, name)
	}
	if code, _ := call("POST", "/cc", map[string]any{"name": "خط مونتاژ", "center_type": "service"}); code != http.StatusConflict {
		t.Errorf("نام تکراری باید ۴۰۹ بدهد: %d", code)
	}
	if code, _ := call("POST", "/cc", map[string]any{"name": "نامعتبر", "center_type": "branch"}); code != http.StatusBadRequest {
		t.Errorf("نوع نامعتبر باید ۴۰۰ بدهد: %d", code)
	}

	// ویرایش: نام و وضعیت با تفصیلی هم‌گام؛ تغییر نوع (استفاده‌نشده) ← نوع و کد تازه
	f := false
	if code, u := call("PUT", "/cc/"+id, map[string]any{"name": "خط مونتاژ ۲", "center_type": "service", "is_active": f}); code != 200 {
		t.Fatalf("ویرایش: %d %v", code, u)
	}
	if typ, tc, name, active := detail(id); typ != 33 || tc != "3300003" || name != "خط مونتاژ ۲" || active {
		t.Errorf("پس از ویرایش: نوع ۳۳، کد ۳۳۰۰۰۰۳، نام تازه، غیرفعال انتظار می‌رفت: %d %s %s %v", typ, tc, name, active)
	}

	// استفاده در سند: نوع قفل، حذف رد
	var fy, acc, entry, line, detailID uuid.UUID
	_ = db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, tenant).Scan(&fy)
	_ = db.QueryRow(ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = '70801'`, tenant).Scan(&acc)
	_ = db.QueryRow(ctx, `INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, entry_date, description, created_by) VALUES ($1, $2, 1, '2026-06-01', 'x', $3) RETURNING id`, tenant, fy, user).Scan(&entry)
	_ = db.QueryRow(ctx, `INSERT INTO journal_lines (entry_id, line_no, account_id, debit) VALUES ($1, 1, $2, 100) RETURNING id`, entry, acc).Scan(&line)
	_ = db.QueryRow(ctx, `SELECT accounting_detail_id FROM cost_centers WHERE id = $1`, id).Scan(&detailID)
	if _, err := db.Exec(ctx, `INSERT INTO journal_line_tafsilis (line_id, tafsili_id) VALUES ($1, $2)`, line, detailID); err != nil {
		t.Fatal(err)
	}
	if code, _ := call("PUT", "/cc/"+id, map[string]any{"name": "خط مونتاژ ۲", "center_type": "production"}); code != http.StatusConflict {
		t.Errorf("تغییر نوع مرکز استفاده‌شده باید ۴۰۹ بدهد: %d", code)
	}
	if code, _ := call("DELETE", "/cc/"+id, nil); code != http.StatusConflict {
		t.Errorf("حذف مرکز استفاده‌شده باید ۴۰۹ بدهد: %d", code)
	}

	// حذف مرکز استفاده‌نشده: تفصیلی‌اش هم حذف می‌شود
	_, c2 := call("POST", "/cc", map[string]any{"name": "موقت", "center_type": "non_production"})
	id2 := c2["data"].(map[string]any)["id"].(string)
	var detail2 uuid.UUID
	_ = db.QueryRow(ctx, `SELECT accounting_detail_id FROM cost_centers WHERE id = $1`, id2).Scan(&detail2)
	if code, _ := call("DELETE", "/cc/"+id2, nil); code != 200 {
		t.Errorf("حذف: %d", code)
	}
	var left int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM tafsili_accounts WHERE id = $1`, detail2).Scan(&left)
	if left != 0 {
		t.Error("تفصیلی مرکز حذف‌شده باید حذف شود")
	}
}
