package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	"github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestPostingAPI_FullCycle(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	ctx := context.Background()
	db, _ := pgxpool.New(ctx, dsn)
	defer db.Close()
	repo := repository.NewPostingRepo(db)
	eng := posting.NewEngine(repo)
	h := NewPostingHandler(posting.NewAdmin(repo, eng), posting.NewCompany(repo, eng, repository.NewAuditLogRepo(db)), eng)
	var tenant, user uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	_ = db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('API', $1, $2) RETURNING id`, "api-"+uuid.NewString()[:8], user).Scan(&tenant)
	_, _ = db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20')`, tenant)

	platform := chi.NewRouter()
	h.RegisterPlatformRoutes(platform)
	company := chi.NewRouter()
	company.Get("/accounting/posting/settings", h.ListEffective)
	company.Put("/accounting/posting/settings/{lineId}", h.SetOverride)
	company.Post("/accounting/posting/preview", h.Preview)
	company.Get("/accounting/posting/contracts/{code}", h.Contract)

	call := func(r http.Handler, method, path string, body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		c := contextkey.WithUserID(contextkey.WithTenantID(req.Context(), tenant), user)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req.WithContext(c))
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	id := func(m map[string]any) string { return m["data"].(map[string]any)["id"].(string) }
	sfx := fmt.Sprintf("%05d", rand.Intn(99999))
	P := "/platform-admin/accounting-posting"

	code, f1 := call(platform, "POST", P+"/fields", map[string]any{"key": "sale net " + sfx, "field_type": "amount", "title": "فروش خالص"})
	if code != 201 || f1["data"].(map[string]any)["key"] != "SALE_NET_"+sfx {
		t.Fatalf("ساخت فیلد (کلید باید نرمال شود): %d %v", code, f1)
	}
	_, f2 := call(platform, "POST", P+"/fields", map[string]any{"key": "RECV_" + sfx, "field_type": "amount", "title": "دریافتنی"})
	if code, _ := call(platform, "POST", P+"/fields", map[string]any{"key": "RECV_" + sfx, "field_type": "amount", "title": "تکراری"}); code != 409 {
		t.Errorf("کلید تکراری باید ۴۰۹ بدهد: %d", code)
	}
	if code, _ := call(platform, "POST", P+"/fields", map[string]any{"key": "1bad", "field_type": "amount", "title": "x"}); code != 400 {
		t.Errorf("کلید نامعتبر باید ۴۰۰ بدهد: %d", code)
	}
	code, d := call(platform, "POST", P+"/document-types", map[string]any{"code": "CASH_SALE_" + sfx, "title": "فروش نقدی", "description_template": "{Title} {DocumentNumber}"})
	if code != 201 {
		t.Fatalf("نوع سند: %d %v", code, d)
	}
	doc := id(d)
	// قالب ناقص: فعال‌سازی باید با فهرست ایراد رد شود
	code, act := call(platform, "POST", P+"/document-types/"+doc+"/activate", nil)
	issues, _ := act["error"].(map[string]any)["issues"].([]any)
	if code != 422 || len(issues) == 0 {
		t.Fatalf("قالب ناقص نباید فعال شود: %d %v", code, act)
	}
	call(platform, "PUT", P+"/document-types/"+doc+"/contract", map[string]any{"fields": []map[string]any{
		{"field_id": id(f1), "is_required": true, "sequence": 1}, {"field_id": id(f2), "is_required": true, "sequence": 2}}})
	moen := func(c string) string { return c }
	if code, l := call(platform, "POST", P+"/document-types/"+doc+"/lines", map[string]any{"sequence": 1, "title": "صندوق",
		"amount_field_id": id(f2), "posting_side": "debit", "default_moen_code": moen("10201"), "detail_source": "none"}); code != 201 {
		t.Fatalf("ردیف: %d %v", code, l)
	}
	call(platform, "POST", P+"/document-types/"+doc+"/lines", map[string]any{"sequence": 2, "title": "فروش",
		"amount_field_id": id(f1), "posting_side": "credit", "default_moen_code": moen("60101"), "detail_source": "none"})
	if code, v := call(platform, "POST", P+"/document-types/"+doc+"/activate", nil); code != 200 {
		t.Fatalf("فعال‌سازی قالب کامل: %d %v", code, v)
	}
	// تغییر ساختاری قالب فعال ممنوع
	if code, _ := call(platform, "PUT", P+"/document-types/"+doc+"/contract", map[string]any{"fields": []any{}}); code != 409 {
		t.Errorf("تغییر قرارداد قالب فعال باید ۴۰۹ بدهد: %d", code)
	}
	// شرکت: Contract Discovery، تنظیمات مؤثر، پیش‌نمایش
	code, cv := call(company, "GET", "/accounting/posting/contracts/CASH_SALE_"+sfx, nil)
	if code != 200 || len(cv["data"].(map[string]any)["fields"].([]any)) != 2 {
		t.Errorf("Contract Discovery: %d %v", code, cv)
	}
	_, eff := call(company, "GET", "/accounting/posting/settings", nil)
	found := false
	for _, e := range eff["data"].([]any) {
		m := e.(map[string]any)
		if m["document_type_code"] == "CASH_SALE_"+sfx && m["effective_moen_code"] == "60101" && m["missing"] == false {
			found = true
		}
	}
	if !found {
		t.Errorf("تنظیمات مؤثر شرکت باید ردیف فروش با معین پیش‌فرض ۶۰۱۰۱ را نشان دهد")
	}
	code, pv := call(company, "POST", "/accounting/posting/preview", map[string]any{"document_type_code": "CASH_SALE_" + sfx,
		"document_date": "2026-06-01", "source_document_number": "S-1",
		"amounts": map[string]any{"SALE_NET_" + sfx: "250000", "RECV_" + sfx: "250000"}})
	if code != 200 || pv["data"].(map[string]any)["operation"] != "preview" || len(pv["data"].(map[string]any)["lines"].([]any)) != 2 {
		t.Fatalf("پیش‌نمایش: %d %v", code, pv)
	}
	var saved int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id = $1`, tenant).Scan(&saved)
	if saved != 0 {
		t.Errorf("پیش‌نمایش نباید سندی ذخیره کند: %d", saved)
	}
	code, pv = call(company, "POST", "/accounting/posting/preview", map[string]any{"document_type_code": "CASH_SALE_" + sfx,
		"document_date": "2026-06-01", "amounts": map[string]any{"SALE_NET_" + sfx: "250000", "RECV_" + sfx: "100"}})
	if code != 422 || !strings.Contains(fmt.Sprint(pv), "UNBALANCED_VOUCHER") {
		t.Errorf("پیش‌نمایش ناتراز باید ۴۲۲ با کد ساخت‌یافته بدهد: %d %v", code, pv)
	}
}
