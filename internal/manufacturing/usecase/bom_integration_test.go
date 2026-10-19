package usecase_test

// ثبت فرمول ساخت: شناسه‌ی گونه به‌جای کالا رد می‌شود (بدون ردیف نامرئی)؛ ترمیم فرمول‌های خراب پیشین (migration 148)

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
)

func TestBOMCreateRequiresProducts(t *testing.T) {
	e := setup(t)
	uc := usecase.NewBOMUseCase(mfgrepo.NewBOMRepo(e.db))
	in := func(code string, product, component uuid.UUID) domain.CreateBOMInput {
		return domain.CreateBOMInput{ProductID: product, Code: code, Name: "فرمول", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true,
			Items: []domain.CreateBOMItemInput{{ComponentProductID: component, Quantity: dec("2"), Unit: "عدد"}}}
	}
	// باگ گزارش‌شده: شناسه‌ی گونه (از انتخابگر) به‌جای کالا
	_, err := uc.Create(e.ctx, e.tn, in("B-VAR", e.fgV, e.rawV))
	if code(err) != "INVALID_PRODUCT" {
		t.Fatalf("شناسه‌ی گونه باید با خطای روشن رد شود: %v", err)
	}
	var orphans int
	e.must(e.db.QueryRow(e.ctx, `SELECT COUNT(*) FROM bills_of_materials WHERE tenant_id = $1`, e.tn).Scan(&orphans))
	if orphans != 0 {
		t.Fatalf("ثبت ناموفق نباید ردیف نامرئی بسازد: %d", orphans)
	}
	// ثبت درست با شناسه‌ی کالا؛ همان کد بعد از خطا آزاد است
	b, err := uc.Create(e.ctx, e.tn, in("B-VAR", e.fgP, e.rawP))
	if err != nil {
		t.Fatalf("ثبت با شناسه‌ی کالا: %v", err)
	}
	if b.ProductID != e.fgP || len(b.Items) != 1 {
		t.Fatalf("فرمول ثبت‌شده: %+v", b)
	}
	// ترمیم: فرمول خراب پیشین (شناسه‌ی گونه) پس از migration 148 خواندنی است
	var broken uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO bills_of_materials (tenant_id, product_id, code, name, output_unit) VALUES ($1, $2, 'B-OLD', 'خراب', 'عدد') RETURNING id`, e.tn, e.fgV).Scan(&broken))
	_, err = e.db.Exec(e.ctx, `INSERT INTO bom_items (tenant_id, bom_id, component_product_id, quantity, unit) VALUES ($1, $2, $3, 1, 'عدد')`, e.tn, broken, e.rawV)
	e.must(err)
	if _, err := uc.Get(e.ctx, e.tn, broken); code(err) != "BOM_NOT_FOUND" {
		t.Fatalf("پیش از ترمیم «یافت نشد» انتظار می‌رفت: %v", err)
	}
	sql, err := os.ReadFile("../../../migrations/sql/000148_bom_variant_product_repair.up.sql")
	e.must(err)
	for _, stmt := range strings.Split(string(sql), ";") {
		if strings.Contains(stmt, "UPDATE") {
			_, err := e.db.Exec(e.ctx, stmt)
			e.must(err)
		}
	}
	fixed, err := uc.Get(e.ctx, e.tn, broken)
	if err != nil {
		t.Fatalf("پس از ترمیم فرمول باید خواندنی باشد: %v", err)
	}
	if fixed.ProductID != e.fgP || fixed.Items[0].ComponentProductID != e.rawP {
		t.Fatalf("ترمیم به کالای همان گونه: %+v", fixed)
	}
}
