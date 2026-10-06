package usecase_test

// بازبینی ماژول تولید: واحد فرمول ↔ انبار، باقی‌مانده‌ی نیاز، انبار پیش‌فرض سفارش، مرکز هزینه، تبدیل اسناد قدیمی

import (
	"testing"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
)

// packUnit — واحد «بسته» = ۱۰ واحد اصلی برای ماده‌ی اولیه
func (e *env) packUnit() uuid.UUID {
	var u uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO units (tenant_id, name) VALUES ($1, 'بسته') ON CONFLICT (tenant_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id`, e.tn).Scan(&u))
	_, err := e.db.Exec(e.ctx, `INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) VALUES ($1, $2, $3, 10, FALSE, TRUE)`, e.tn, e.rawP, u)
	e.must(err)
	return u
}

func TestBOMUnitFlowsToInventory(t *testing.T) {
	e := setup(t)
	pack := e.packUnit()
	e.stockIn(e.rawV, "100", "10", 1)
	boms := usecase.NewBOMUseCase(mfgrepo.NewBOMRepo(e.db))
	b, err := boms.Create(e.ctx, e.tn, domain.CreateBOMInput{ProductID: e.fgP, Code: "B-PACK", Name: "بسته‌ای", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true,
		Items: []domain.CreateBOMItemInput{{ComponentProductID: e.rawP, Quantity: dec("2"), UnitID: &pack}}})
	e.must(err)
	if b.Items[0].Unit != "بسته" || !b.Items[0].Factor.Equal(dec("10")) {
		t.Fatalf("واحد ردیف فرمول: %q ضریب %s", b.Items[0].Unit, b.Items[0].Factor)
	}
	// واحدی که از واحدهای کالا نیست رد می‌شود
	var other uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO units (tenant_id, name) VALUES ($1, 'کارتن آزمون') ON CONFLICT (tenant_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id`, e.tn).Scan(&other))
	if _, err := boms.Create(e.ctx, e.tn, domain.CreateBOMInput{ProductID: e.fgP, Code: "B-BAD", Name: "بد", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true,
		Items: []domain.CreateBOMItemInput{{ComponentProductID: e.rawP, Quantity: dec("1"), UnitID: &other}}}); code(err) != "INVALID_UNIT" {
		t.Fatalf("واحد خارج از واحدهای کالا باید رد شود: %v", err)
	}
	// نیاز تجمیعی به واحد اصلی: ۲ بسته × ۳ = ۶۰ عدد
	ex, err := usecase.NewExplodeUseCase(mfgrepo.NewBOMRepo(e.db)).Explode(e.ctx, e.tn, b.ID, dec("3"))
	e.must(err)
	if !ex.RawMaterials[0].TotalQuantity.Equal(dec("60")) {
		t.Fatalf("نیاز تجمیعی به واحد اصلی: %s (انتظار ۶۰)", ex.RawMaterials[0].TotalQuantity)
	}
	// حواله‌ی ۲ بسته = ۲۰ عدد از انبار
	o := e.order("1", "absorb")
	var issue uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues (tenant_id, production_order_id, issue_no, issue_date) VALUES ($1, $2, 'MI-PK', $3) RETURNING id`, e.tn, o, date(5)).Scan(&issue))
	_, err = e.db.Exec(e.ctx, `INSERT INTO material_issue_items (tenant_id, issue_id, product_id, quantity, unit, unit_id) VALUES ($1, $2, $3, 2, 'بسته', $4)`, e.tn, issue, e.rawP, pack)
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue))
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "موجودی پس از حواله‌ی ۲ بسته", q, "80")
}

func TestRemainingMaterials(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "100", "10", 1)
	o := e.order("4", "absorb") // فرمول آزمون: بدون ردیف؛ ردیف را اضافه کن
	var bom uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT bom_id FROM production_orders WHERE id = $1`, o).Scan(&bom))
	_, err := e.db.Exec(e.ctx, `INSERT INTO bom_items (tenant_id, bom_id, component_product_id, quantity, unit, wastage_percent) VALUES ($1, $2, $3, 2, 'عدد', 10)`, e.tn, bom, e.rawP)
	e.must(err)
	rem := func() string {
		r, err := e.flow.Remaining(e.ctx, e.tn, o)
		e.must(err)
		return r[0].Required.String() + "/" + r[0].Issued.String() + "/" + r[0].Remaining.String()
	}
	if got := rem(); got != "8.8/0/8.8" { // ۲ × ۴ × ۱٫۱
		t.Fatalf("نیاز اولیه: %s", got)
	}
	_, item := e.issue(o, "5", 5)
	rid, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, Items: []usecase.ReturnItemInput{{IssueItemID: item, Quantity: dec("1")}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, rid))
	if got := rem(); got != "8.8/4/4.8" { // حواله ۵ − برگشت ۱
		t.Fatalf("پس از حواله و برگشت: %s", got)
	}
}

func TestOrderDefaultsAndCostCenter(t *testing.T) {
	e := setup(t)
	orders := usecase.NewProductionOrderUseCase(mfgrepo.NewProductionOrderRepo(e.db), mfgrepo.NewBOMRepo(e.db))
	var bom uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO bills_of_materials (tenant_id, product_id, code, name, output_unit, is_active) VALUES ($1, $2, 'B-DEF', 'فرمول', 'عدد', TRUE) RETURNING id`, e.tn, e.fgP).Scan(&bom))
	o, err := orders.Create(e.ctx, e.tn, domain.CreateProductionOrderInput{ProductID: e.fgP, BOMID: bom, PlannedQuantity: dec("1")})
	e.must(err)
	if o.SourceWarehouseID == nil || o.DestinationWarehouseID == nil || *o.SourceWarehouseID != e.wRaw {
		t.Fatalf("سفارش بدون انبار باید انبار پیش‌فرض بگیرد: %v %v", o.SourceWarehouseID, o.DestinationWarehouseID)
	}
	var nonProd uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type <> 'production' LIMIT 1`, e.tn).Scan(&nonProd))
	if _, err := orders.Create(e.ctx, e.tn, domain.CreateProductionOrderInput{ProductID: e.fgP, BOMID: bom, PlannedQuantity: dec("1"), CostCenterID: &nonProd}); code(err) != "INVALID_COST_CENTER" {
		t.Fatalf("مرکز هزینه‌ی غیرتولیدی باید رد شود: %v", err)
	}
}

func TestConvertLegacy(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "100", 1)
	o := e.order("2", "absorb")
	legacy := func(no string, journal bool) uuid.UUID {
		var id uuid.UUID
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues (tenant_id, production_order_id, issue_no, issue_date, status, is_legacy, posted_at) VALUES ($1, $2, $3, $4, 'posted', TRUE, now()) RETURNING id`,
			e.tn, o, no, date(3)).Scan(&id))
		_, err := e.db.Exec(e.ctx, `INSERT INTO material_issue_items (tenant_id, issue_id, product_id, quantity, unit, unit_cost, total_cost) VALUES ($1, $2, $3, 3, 'عدد', 1, 3)`, e.tn, id, e.rawP)
		e.must(err)
		if journal {
			_, err = e.db.Exec(e.ctx, `UPDATE material_issues SET journal_entry_id = gen_random_uuid() WHERE id = $1`, id)
			e.must(err)
		}
		return id
	}
	plain := legacy("MI-OLD-1", false)
	legacy("MI-OLD-2", true)
	res, err := e.flow.ConvertLegacy(e.ctx, e.tn, e.user, o)
	e.must(err)
	if res.Issues != 1 || len(res.Skipped) != 1 {
		t.Fatalf("تبدیل: %+v", res)
	}
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "موجودی پس از تبدیل حواله‌ی قدیمی (۳ عدد)", q, "7")
	var isLegacy bool
	var total string
	e.must(e.db.QueryRow(e.ctx, `SELECT is_legacy, total_cost::text FROM material_issues WHERE id = $1`, plain).Scan(&isLegacy, &total))
	if isLegacy || total != "300.00" {
		t.Fatalf("حواله‌ی تبدیل‌شده: قدیمی=%v بها=%s (انتظار بهای انبار ۳۰۰)", isLegacy, total)
	}
}
