package usecase_test

// قواعد مالکیت بهای تمام‌شده‌ی تولید — روی دیتابیس و موتورهای واقعی (Inventory و موتور مرکزی ثبت)

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

type env struct {
	t                    *testing.T
	ctx                  context.Context
	db                   *pgxpool.Pool
	inv                  *transactions.Service
	flow                 *usecase.CostFlow
	issues               *usecase.MaterialIssueUseCase
	tn, user, fy         uuid.UUID
	wRaw, wFG, unit      uuid.UUID
	rawP, rawV, fgP, fgV uuid.UUID
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func setup(t *testing.T) *env {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(db.Close)
	engine := posting.NewEngine(accrepo.NewPostingRepo(db))
	inv := transactions.NewService(db, engine)
	flow := usecase.NewCostFlow(db, inv, engine)
	e := &env{t: t, ctx: ctx, db: db, inv: inv, flow: flow}
	e.issues = usecase.NewMaterialIssueUseCase(mfgrepo.NewMaterialIssueRepo(db), mfgrepo.NewProductionOrderRepo(db), mfgrepo.NewBOMRepo(db)).WithCostFlow(flow)
	e.must(db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&e.user))
	e.must(db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('تولید', $1, $2) RETURNING id`, "mf"+uuid.NewString()[:8], e.user).Scan(&e.tn))
	e.must(db.QueryRow(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20') RETURNING id`, e.tn).Scan(&e.fy))
	e.must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name, is_default) VALUES ($1, 'W1', 'مواد', TRUE) RETURNING id`, e.tn).Scan(&e.wRaw))
	e.must(db.QueryRow(ctx, `INSERT INTO warehouses (tenant_id, code, name) VALUES ($1, 'W2', 'محصول') RETURNING id`, e.tn).Scan(&e.wFG))
	e.must(db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id = $1 AND name = 'عدد'`, e.tn).Scan(&e.unit))
	e.rawP, e.rawV = e.product("RM1", "ماده‌ی اولیه")
	e.fgP, e.fgV = e.product("FG1", "محصول")
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) product(code, name string) (uuid.UUID, uuid.UUID) {
	var p, v uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO products (tenant_id, code, name, product_type, base_unit_id, structure_type, tracking_type, is_active)
	                              VALUES ($1, $2, $3, 'goods', $4, 'simple', 'none', TRUE) RETURNING id`, e.tn, code, name, e.unit).Scan(&p))
	_, err := e.db.Exec(e.ctx, `INSERT INTO product_units (tenant_id, product_id, unit_id, conversion_factor, is_base, is_active) VALUES ($1, $2, $3, 1, TRUE, TRUE)`, e.tn, p, e.unit)
	e.must(err)
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO product_variants (tenant_id, product_id, is_default, is_active) VALUES ($1, $2, TRUE, TRUE) RETURNING id`, e.tn, p).Scan(&v))
	return p, v
}

// stockIn — رسید واقعی انبار (اول دوره) با بهای مشخص
func (e *env) stockIn(v uuid.UUID, qty, cost string, day int) {
	e.t.Helper()
	typeID, err := e.inv.TypeID(e.ctx, "INV_R_OPENING")
	e.must(err)
	id, err := e.inv.CreateDraft(e.ctx, e.tn, e.user, &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: e.wRaw, DocumentDate: date(day),
		Lines: []invdomain.TransactionLineInput{{VariantID: v, Quantity: dec(qty), UnitCost: dec(cost)}}})
	e.must(err)
	e.must(e.inv.FinalizeDraft(e.ctx, e.tn, e.user, id))
}

func date(day int) time.Time { return time.Date(2026, 6, day, 0, 0, 0, 0, time.UTC) }

func (e *env) order(planned string, scrap string) uuid.UUID {
	var bom, id uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO bills_of_materials (tenant_id, product_id, code, name, output_unit) VALUES ($1, $2, $3, 'فرمول', 'عدد') RETURNING id`,
		e.tn, e.fgP, "B"+uuid.NewString()[:6]).Scan(&bom))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_orders (tenant_id, fiscal_year_id, order_no, product_id, bom_id, planned_quantity, status, scrap_method,
	          source_warehouse_id, destination_warehouse_id) VALUES ($1, $2, $3, $4, $5, $6, 'in_progress', $7::scrap_cost_method, $8, $9) RETURNING id`,
		e.tn, e.fy, "PO-"+uuid.NewString()[:6], e.fgP, bom, dec(planned), scrap, e.wRaw, e.wFG).Scan(&id))
	return id
}

// issue — حواله‌ی پیش‌نویس با «فی کاربر» بی‌معنی (۹۹۹٬۹۹۹) و ثبت قطعی آن؛ بهای واقعی باید از Inventory بیاید
func (e *env) issue(order uuid.UUID, qty string, day int) (uuid.UUID, uuid.UUID) {
	e.t.Helper()
	var id, item uuid.UUID
	// بدون انبار روی حواله (مثل فرم رابط کاربری): انبار مبدأ دستور تولید به کار می‌رود
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues (tenant_id, production_order_id, issue_no, issue_date) VALUES ($1, $2, $3, $4) RETURNING id`,
		e.tn, order, "MI-"+uuid.NewString()[:6], date(day)).Scan(&id))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issue_items (tenant_id, issue_id, product_id, quantity, unit, unit_cost, total_cost) VALUES ($1, $2, $3, $4, 'عدد', 999999, 999999) RETURNING id`,
		e.tn, id, e.rawP, dec(qty)).Scan(&item))
	if err := e.flow.PostIssue(e.ctx, e.tn, e.user, id); err != nil {
		e.t.Fatalf("ثبت حواله: %v", err)
	}
	return id, item
}

func (e *env) cost(order uuid.UUID, kind, amount string) {
	_, err := e.db.Exec(e.ctx, `INSERT INTO production_order_costs (tenant_id, production_order_id, cost_type, amount) VALUES ($1, $2, $3, $4)`, e.tn, order, kind, dec(amount))
	e.must(err)
}

func (e *env) receipt(order uuid.UUID, qty, wasted string, day int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts (tenant_id, production_order_id, receipt_no, receipt_date, quantity, wasted_quantity) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		e.tn, order, "PR-"+uuid.NewString()[:6], date(day), dec(qty), dec(wasted)).Scan(&id))
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, id); err != nil {
		e.t.Fatalf("ثبت رسید: %v", err)
	}
	return id
}

// balance — مانده‌ی یک معین در دفاتر (بدهکار − بستانکار؛ اسناد غیرباطل)
func (e *env) balance(moen string) decimal.Decimal {
	var b decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(l.debit - l.credit), 0) FROM journal_lines l JOIN journal_entries j ON j.id = l.entry_id
	     JOIN ledger_accounts a ON a.id = l.account_id WHERE j.tenant_id = $1 AND a.code = $2 AND j.deleted_at IS NULL AND j.status <> 'voided'`, e.tn, moen).Scan(&b))
	return b
}

func (e *env) stock(v, wh uuid.UUID) (decimal.Decimal, decimal.Decimal) {
	var q, val decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(quantity), 0), COALESCE(SUM(CASE WHEN quantity < 0 THEN -total_cost ELSE total_cost END), 0) FROM stock_movements WHERE tenant_id = $1 AND variant_id = $2 AND warehouse_id = $3`,
		e.tn, v, wh).Scan(&q, &val))
	return q, val
}

func eq(t *testing.T, what string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(dec(want)) {
		t.Fatalf("%s: %s (انتظار %s)", what, got.String(), want)
	}
}

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

func (e *env) costs(order uuid.UUID) (mat, total, unit decimal.Decimal) {
	e.must(e.db.QueryRow(e.ctx, `SELECT total_material_cost, total_cost, unit_cost FROM production_orders WHERE id = $1`, order).Scan(&mat, &total, &unit))
	return
}

// ۱) بهای مواد فقط از Inventory: فی کاربر نادیده؛ اثر مالی با قالب حواله‌ی تولید (نیمه‌ساخته ↔ مواد خام)
func TestIssueCostFromInventory(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "100", 1)
	e.stockIn(e.rawV, "10", "200", 2) // میانگین موزون ۱۵۰
	o := e.order("4", "absorb")
	_, item := e.issue(o, "4", 5)
	var unit, total decimal.Decimal
	var invLine *uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT unit_cost, total_cost, inventory_line_id FROM material_issue_items WHERE id = $1`, item).Scan(&unit, &total, &invLine))
	eq(t, "فی حواله از Inventory (نه ۹۹۹٬۹۹۹ کاربر)", unit, "150")
	eq(t, "مبلغ حواله", total, "600")
	if invLine == nil {
		t.Fatal("ردیف حواله به ردیف سند انبار پیوند ندارد (ردیابی)")
	}
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "موجودی مواد پس از حواله", q, "16")
	eq(t, "کالای نیمه‌ساخته", e.balance("10502"), "600")
	eq(t, "موجودی مواد خام", e.balance("10503"), "-600")
	mat, _, _ := e.costs(o)
	eq(t, "بهای مواد دستور", mat, "600")
}

// ۲) برگشت مواد با بهای همان خروج اصلی، حتی اگر میانگین روز تغییر کرده باشد
func TestReturnUsesOriginalIssueCost(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "100", 1)
	e.stockIn(e.rawV, "10", "200", 2)
	o := e.order("4", "absorb")
	_, item := e.issue(o, "4", 5)
	e.stockIn(e.rawV, "10", "500", 6) // میانگین تازه‌ی انبار دیگر ۱۵۰ نیست
	ret, err := e.flow.Returnable(e.ctx, e.tn, o)
	e.must(err)
	if len(ret) != 1 || ret[0].WarehouseID != e.wRaw {
		t.Fatalf("قابل برگشت باید انبار واقعی سند انبار حواله را بدهد: %+v", ret)
	}
	rid, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, ReturnDate: date(7), WarehouseID: ret[0].WarehouseID,
		Items: []usecase.ReturnItemInput{{IssueItemID: item, Quantity: dec("1")}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, rid))
	var total decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT total_cost FROM material_returns WHERE id = $1`, rid).Scan(&total))
	eq(t, "بهای برگشت = بهای خروج اصلی", total, "150")
	eq(t, "کالای نیمه‌ساخته پس از برگشت", e.balance("10502"), "450")
	mat, _, _ := e.costs(o)
	eq(t, "مواد خالص دستور (حواله − برگشت)", mat, "450")
	// بیش از مانده‌ی قابل برگشت
	_, err = e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw,
		Items: []usecase.ReturnItemInput{{IssueItemID: item, Quantity: dec("4")}}})
	if code(err) != "RETURN_EXCEEDS" {
		t.Fatalf("برگشت بیش از مانده باید رد شود: %v", err)
	}
}

// ۳) دستمزد/سربار هر ردیف یک بار جذب؛ تخصیص از باقی‌مانده؛ پس از تکمیل، کالای نیمه‌ساخته صفر
func TestReceiptAllocationAndAbsorption(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	o := e.order("4", "absorb")
	e.issue(o, "4", 5) // ۶۰۰
	e.cost(o, "labor", "200")
	e.cost(o, "overhead", "100")
	e.receipt(o, "2", "0", 6) // (۶۰۰ + ۳۰۰) × ۲ ÷ ۴ = ۴۵۰
	_, fgVal := e.stock(e.fgV, e.wFG)
	eq(t, "ارزش محصول رسید اول در Inventory", fgVal, "450")
	eq(t, "جذب تولید (۷۰۸۰۲)", e.balance("70802"), "-300")
	e.cost(o, "labor", "80")  // هزینه‌ی پس از رسید اول هم باید جذب شود
	e.receipt(o, "2", "0", 7) // باقی‌مانده‌ی کامل: ۹۸۰ − ۴۵۰ = ۵۳۰
	q, fgVal := e.stock(e.fgV, e.wFG)
	eq(t, "مقدار محصول", q, "4")
	eq(t, "ارزش کل محصول = کل بهای دستور", fgVal, "980")
	eq(t, "جذب تولید پس از رسید دوم", e.balance("70802"), "-380")
	eq(t, "کالای نیمه‌ساخته پس از تکمیل تولید", e.balance("10502"), "0")
	_, total, unit := e.costs(o)
	eq(t, "بهای کل دستور", total, "980")
	eq(t, "فی محصول", unit, "245")
	var pending int
	e.must(e.db.QueryRow(e.ctx, `SELECT COUNT(*) FROM production_order_costs WHERE production_order_id = $1 AND absorbed_at IS NULL`, o).Scan(&pending))
	if pending != 0 {
		t.Fatalf("%d ردیف دستمزد/سربار جذب نشده", pending)
	}
	// هزینه‌ی جذب‌شده (سند حسابداری دارد) حذف نمی‌شود
	var costID uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT id FROM production_order_costs WHERE production_order_id = $1 LIMIT 1`, o).Scan(&costID))
	if err := mfgrepo.NewProductionCostRepo(e.db).Delete(e.ctx, e.tn, costID); code(err) != "COST_ABSORBED" {
		t.Fatalf("حذف هزینه‌ی جذب‌شده باید رد شود: %v", err)
	}
}

func TestCancelReceiptReversesItsCostAbsorption(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	o := e.order("2", "absorb")
	e.issue(o, "2", 5)
	e.cost(o, "labor", "80")
	r := e.receipt(o, "2", "0", 6)
	eq(t, "absorbed labor", e.balance("70802"), "-80")
	e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, r))
	eq(t, "reversed labor", e.balance("70802"), "0")
	var pending int
	e.must(e.db.QueryRow(e.ctx, `SELECT COUNT(*) FROM production_order_costs WHERE production_order_id=$1 AND absorbed_at IS NULL AND journal_entry_id IS NULL`, o).Scan(&pending))
	if pending != 1 {
		t.Fatalf("cancelled receipt must release its cost row; pending=%d", pending)
	}
	e.receipt(o, "2", "0", 7)
	eq(t, "replacement absorbs labor once", e.balance("70802"), "-80")
}

func TestReceiptBatchIndependentCostAndRollback(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	o := e.order("2", "absorb")
	draft := func(material, labor string, day int) (uuid.UUID, uuid.UUID, uuid.UUID) {
		var issueID, receiptID, costID uuid.UUID
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues(tenant_id,production_order_id,issue_no,issue_date) VALUES($1,$2,$3,$4) RETURNING id`, e.tn, o, "MI-"+uuid.NewString()[:6], date(day)).Scan(&issueID))
		_, err := e.db.Exec(e.ctx, `INSERT INTO material_issue_items(tenant_id,issue_id,product_id,quantity,unit) VALUES($1,$2,$3,$4,'عدد')`, e.tn, issueID, e.rawP, dec(material))
		e.must(err)
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity,wasted_quantity) VALUES($1,$2,$3,$4,1,0) RETURNING id`, e.tn, o, "PR-"+uuid.NewString()[:6], date(day)).Scan(&receiptID))
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_order_costs(tenant_id,production_order_id,cost_type,amount) VALUES($1,$2,'labor',$3) RETURNING id`, e.tn, o, dec(labor)).Scan(&costID))
		return issueID, receiptID, costID
	}
	i1, r1, c1 := draft("2", "50", 6)
	e.must(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, r1, []uuid.UUID{i1}, []uuid.UUID{c1}))
	e.must(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, r1, []uuid.UUID{i1}, []uuid.UUID{c1}))
	var first decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT total_cost FROM production_receipts WHERE id=$1`, r1).Scan(&first))
	eq(t, "first receipt cost", first, "350")
	breakdown, err := e.flow.ReceiptCost(e.ctx, e.tn, r1)
	e.must(err)
	eq(t, "receipt material", breakdown.Material, "300")
	eq(t, "receipt labor", breakdown.Labor, "50")
	eq(t, "receipt total", breakdown.Total, "350")
	var issueItem uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT id FROM material_issue_items WHERE issue_id=$1 LIMIT 1`, i1).Scan(&issueItem))
	returnID, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, Items: []usecase.ReturnItemInput{{IssueItemID: issueItem, Quantity: dec("0.5")}}})
	e.must(err)
	if code(e.flow.PostReturn(e.ctx, e.tn, e.user, returnID)) != "RECEIPT_COST_LOCKED" {
		t.Fatal("priced receipt material must not be returned without reversing the receipt")
	}
	i2, r2, c2 := draft("2", "70", 7)
	if err := e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, r2, []uuid.UUID{i2}, []uuid.UUID{c1}); err == nil {
		t.Fatal("cost from first receipt must not be reused")
	}
	var status string
	e.must(e.db.QueryRow(e.ctx, `SELECT status FROM material_issues WHERE id=$1`, i2).Scan(&status))
	if status != "draft" {
		t.Fatalf("failed batch changed issue status: %s", status)
	}
	e.must(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, r2, []uuid.UUID{i2}, []uuid.UUID{c2}))
	var second decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT total_cost FROM production_receipts WHERE id=$1`, r2).Scan(&second))
	eq(t, "second receipt cost", second, "370")
	_, value := e.stock(e.fgV, e.wFG)
	eq(t, "both receipts value", value, "720")
	e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, r2))
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "cancel restores linked materials", q, "8")
	var released *uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT receipt_id FROM production_order_costs WHERE id=$1`, c2).Scan(&released))
	if released != nil {
		t.Fatal("cancelled receipt must release cost for a replacement")
	}
}

func TestReceiptBatchRollsBackMaterialWhenReceiptFails(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "4", "100", 1)
	o := e.order("1", "absorb")
	var issueID, receiptID uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues(tenant_id,production_order_id,issue_no,issue_date) VALUES($1,$2,$3,$4) RETURNING id`, e.tn, o, "MI-"+uuid.NewString()[:6], date(6)).Scan(&issueID))
	_, err := e.db.Exec(e.ctx, `INSERT INTO material_issue_items(tenant_id,issue_id,product_id,quantity,unit) VALUES($1,$2,$3,2,'عدد')`, e.tn, issueID, e.rawP)
	e.must(err)
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity,wasted_quantity) VALUES($1,$2,$3,$4,2,0) RETURNING id`, e.tn, o, "PR-"+uuid.NewString()[:6], date(6)).Scan(&receiptID))
	if code(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, receiptID, []uuid.UUID{issueID}, nil)) != "OVERPRODUCTION_DENIED" {
		t.Fatal("receipt should reject overproduction")
	}
	var issueStatus, receiptStatus, pricing string
	e.must(e.db.QueryRow(e.ctx, `SELECT status FROM material_issues WHERE id=$1`, issueID).Scan(&issueStatus))
	e.must(e.db.QueryRow(e.ctx, `SELECT status,pricing_mode FROM production_receipts WHERE id=$1`, receiptID).Scan(&receiptStatus, &pricing))
	if issueStatus != "draft" || receiptStatus != "draft" || pricing != "order" {
		t.Fatalf("batch was partially posted: %s, %s, %s", issueStatus, receiptStatus, pricing)
	}
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "material stock after rollback", q, "4")
}

func TestReceiptCostMustBelongToDraftOfSameOrder(t *testing.T) {
	e := setup(t)
	o := e.order("1", "absorb")
	other := e.order("1", "absorb")
	var receipt uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity,wasted_quantity) VALUES($1,$2,$3,$4,1,0) RETURNING id`, e.tn, o, "PR-"+uuid.NewString()[:6], date(6)).Scan(&receipt))
	repo := mfgrepo.NewProductionCostRepo(e.db)
	in := &domain.AddProductionCostInput{ProductionOrderID: other, ReceiptID: &receipt, CostType: domain.CostTypeLabor, Description: "دستمزد", Amount: dec("20")}
	if code(func() error { _, err := repo.Add(e.ctx, e.tn, in); return err }()) != "RECEIPT_NOT_FOUND" {
		t.Fatal("cost cannot attach to another order's receipt")
	}
	in.ProductionOrderID = o
	row, err := repo.Add(e.ctx, e.tn, in)
	e.must(err)
	if row.ReceiptID == nil || *row.ReceiptID != receipt {
		t.Fatal("cost receipt link was not stored")
	}
}

func TestRecoverableScrapUsesOfficialInventoryAndReducesGoodCost(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	_, salvage := e.product("SCRAP1", "ماده بازیافتی")
	o := e.order("2", "absorb")
	var issueID, receiptID uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues(tenant_id,production_order_id,issue_no,issue_date) VALUES($1,$2,$3,$4) RETURNING id`, e.tn, o, "MI-"+uuid.NewString()[:6], date(6)).Scan(&issueID))
	_, err := e.db.Exec(e.ctx, `INSERT INTO material_issue_items(tenant_id,issue_id,product_id,quantity,unit) VALUES($1,$2,$3,2,'عدد')`, e.tn, issueID, e.rawP)
	e.must(err)
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity,wasted_quantity,scrap_valuation_method,scrap_variant_id,scrap_warehouse_id,scrap_recovery_value) VALUES($1,$2,$3,$4,1,1,'recoverable',$5,$6,100) RETURNING id`, e.tn, o, "PR-"+uuid.NewString()[:6], date(6), salvage, e.wFG).Scan(&receiptID))
	e.must(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, receiptID, []uuid.UUID{issueID}, nil))
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "good quantity", q, "1")
	eq(t, "good value less recovery", value, "200")
	q, value = e.stock(salvage, e.wFG)
	eq(t, "salvage quantity", q, "1")
	eq(t, "salvage value", value, "100")
	trace, err := e.flow.Trace(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "no duplicate WIP cost", trace.InProcess, "0")
	e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, receiptID))
	q, _ = e.stock(salvage, e.wFG)
	eq(t, "salvage reversed", q, "0")
	q, _ = e.stock(e.fgV, e.wFG)
	eq(t, "good reversed", q, "0")
}

func TestDefectiveReceiptAtRecoverableValuePostsReversibleLoss(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE warehouses SET sale_blocked=true WHERE id=$1`, e.wFG)
	e.must(err)
	e.ctx = contextkey.WithIsOwner(e.ctx, true)
	e.stockIn(e.rawV, "2", "150", 1)
	o := e.order("1", "absorb")
	var issueID, receiptID uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues(tenant_id,production_order_id,issue_no,issue_date) VALUES($1,$2,$3,$4) RETURNING id`, e.tn, o, "MI-"+uuid.NewString()[:6], date(6)).Scan(&issueID))
	_, err = e.db.Exec(e.ctx, `INSERT INTO material_issue_items(tenant_id,issue_id,product_id,quantity,unit) VALUES($1,$2,$3,2,'عدد')`, e.tn, issueID, e.rawP)
	e.must(err)
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,warehouse_id,quantity,output_kind,defect_type,defect_reason,defect_recovery_value) VALUES($1,$2,$3,$4,$5,1,'defective','irreparable','آزمون',400) RETURNING id`, e.tn, o, "PR-"+uuid.NewString()[:6], date(6), e.wFG).Scan(&receiptID))
	if code(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, receiptID, []uuid.UUID{issueID}, nil)) != "INVALID_DEFECT_VALUE" {
		t.Fatal("recovery value above actual cost must reject the whole batch")
	}
	var issueStatus string
	e.must(e.db.QueryRow(e.ctx, `SELECT status FROM material_issues WHERE id=$1`, issueID).Scan(&issueStatus))
	if issueStatus != "draft" {
		t.Fatal("failed defect receipt posted material issue")
	}
	_, err = e.db.Exec(e.ctx, `UPDATE production_receipts SET defect_recovery_value=100 WHERE id=$1`, receiptID)
	e.must(err)
	e.must(e.flow.PostReceiptWithIssues(e.ctx, e.tn, e.user, receiptID, []uuid.UUID{issueID}, nil))
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "defect quantity", q, "1")
	eq(t, "defect inventory value", value, "100")
	eq(t, "defect loss expense", e.balance("70601"), "200")
	trace, err := e.flow.Trace(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "defect no remaining WIP", trace.InProcess, "0")
	breakdown, err := e.flow.ReceiptCost(e.ctx, e.tn, receiptID)
	e.must(err)
	eq(t, "defect cost breakdown loss", breakdown.DefectLoss, "200")
	e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, receiptID))
	q, _ = e.stock(e.fgV, e.wFG)
	eq(t, "defect stock reversed", q, "0")
	eq(t, "defect loss reversed", e.balance("70601"), "0")
}

// ۴) ضایعات به روش جدا: سهم ضایعات به موجودی ضایعات، باقی به محصول سالم
func TestScrapSeparate(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	o := e.order("4", "separate")
	e.issue(o, "4", 5) // ۶۰۰
	rid := e.receipt(o, "3", "1", 6)
	_, fgVal := e.stock(e.fgV, e.wFG)
	eq(t, "ارزش محصول سالم", fgVal, "450")
	eq(t, "موجودی ضایعات", e.balance("10506"), "150")
	eq(t, "کالای نیمه‌ساخته", e.balance("10502"), "0")
	var waste decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT waste_cost FROM production_receipts WHERE id = $1`, rid).Scan(&waste))
	eq(t, "سهم ضایعات رسید", waste, "150")
}

// ۵) ابطال کنترل‌شده، قفل‌ها و نهایی‌سازی
func TestCancelAndLocks(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	o := e.order("4", "separate")
	issueID, _ := e.issue(o, "4", 5)
	var invID uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT inventory_transaction_id FROM material_issues WHERE id = $1`, issueID).Scan(&invID))
	// سند انبار تولید از صفحه‌ی انبار باطل نمی‌شود
	if err := e.inv.Cancel(e.ctx, e.tn, e.user, invID, "آزمون"); code(err) != "SOURCE_OWNED" {
		t.Fatalf("ابطال سند تولید از انبار باید رد شود: %v", err)
	}
	r1 := e.receipt(o, "1", "1", 6)
	if err := e.flow.CancelIssue(e.ctx, e.tn, e.user, issueID); code(err) != "ISSUE_IN_USE" {
		t.Fatalf("ابطال حواله‌ی تخصیص‌یافته باید رد شود: %v", err)
	}
	r2 := e.receipt(o, "2", "0", 7)
	if err := e.flow.CancelReceipt(e.ctx, e.tn, e.user, r1); code(err) != "NOT_LAST_RECEIPT" {
		t.Fatalf("فقط آخرین رسید باید باطل شود: %v", err)
	}
	e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, r2))
	e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, r1)) // سند ضایعات هم معکوس می‌شود
	q, _ := e.stock(e.fgV, e.wFG)
	eq(t, "محصول پس از ابطال رسیدها", q, "0")
	eq(t, "موجودی ضایعات پس از ابطال", e.balance("10506"), "0")
	e.must(e.flow.CancelIssue(e.ctx, e.tn, e.user, issueID))
	q, _ = e.stock(e.rawV, e.wRaw)
	eq(t, "مواد پس از ابطال حواله", q, "10")
	eq(t, "کالای نیمه‌ساخته پس از ابطال همه", e.balance("10502"), "0")
	// سند قدیمی (پیش از قواعد جدید) از این مسیر باطل نمی‌شود
	legacy, _ := e.issue(o, "1", 8)
	_, err := e.db.Exec(e.ctx, `UPDATE material_issues SET is_legacy = TRUE WHERE id = $1`, legacy)
	e.must(err)
	if err := e.issues.Cancel(e.ctx, e.tn, e.user, legacy); code(err) != "LEGACY_DOCUMENT" {
		t.Fatalf("ابطال سند قدیمی باید رد شود: %v", err)
	}
	// نهایی‌سازی: پس از آن سند تازه ممکن نیست
	if err := e.flow.FinalizeCost(e.ctx, e.tn, o); code(err) != "INVALID_STATE" {
		t.Fatalf("unfinished order must not finalize: %v", err)
	}
	closed := e.order("1", "absorb")
	e.issue(closed, "1", 9)
	e.receipt(closed, "1", "0", 10)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, closed, domain.OrderStatusCompleted, ""))
	e.must(e.flow.FinalizeCost(e.ctx, e.tn, closed))
	var id uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues (tenant_id, production_order_id, issue_no, issue_date) VALUES ($1, $2, 'MI-F', $3) RETURNING id`, e.tn, closed, date(11)).Scan(&id))
	_, err = e.db.Exec(e.ctx, `INSERT INTO material_issue_items (tenant_id, issue_id, product_id, quantity, unit) VALUES ($1, $2, $3, 1, 'عدد')`, e.tn, id, e.rawP)
	e.must(err)
	if err := e.flow.PostIssue(e.ctx, e.tn, e.user, id); code(err) != "ORDER_COST_FINAL" {
		t.Fatalf("پس از نهایی‌سازی بها، حواله‌ی تازه باید رد شود: %v", err)
	}
}

// ۶) usecase: فی ورودی کاربر در ایجاد حواله پذیرفته نمی‌شود
func TestCreateIgnoresUserCost(t *testing.T) {
	e := setup(t)
	o := e.order("1", "absorb")
	m, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, WarehouseID: &e.wRaw,
		Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("2"), UnitCost: dec("777"), Unit: "عدد"}}})
	e.must(err)
	eq(t, "مبلغ پیش‌نویس (بدون فی کاربر)", m.TotalCost, "0")
}

// برآورد پیش‌نویس رسید = بهای ثبت قطعی (پس از برگشت مواد؛ همان قاعده‌ی تخصیص)
func TestReceiptEstimateMatchesPosting(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "150", 1)
	o := e.order("2", "absorb")
	_, item := e.issue(o, "4", 5) // ۶۰۰
	rid, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, ReturnDate: date(6), WarehouseID: e.wRaw,
		Items: []usecase.ReturnItemInput{{IssueItemID: item, Quantity: dec("1")}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, rid)) // مواد خالص ۴۵۰
	e.cost(o, "labor", "50")
	est, _, err := e.flow.EstimateReceipt(e.ctx, e.tn, o, dec("1"), dec("0")) // نیمی از برنامه: (۴۵۰ + ۵۰) ÷ ۲ = ۲۵۰
	e.must(err)
	eq(t, "برآورد رسید اول", est, "250")
	r1 := e.receipt(o, "1", "0", 7)
	var posted decimal.Decimal
	e.must(e.db.QueryRow(e.ctx, `SELECT total_cost FROM production_receipts WHERE id = $1`, r1).Scan(&posted))
	eq(t, "ثبت قطعی رسید اول = برآورد", posted, "250")
	est, _, err = e.flow.EstimateReceipt(e.ctx, e.tn, o, dec("1"), dec("0")) // رسید پایانی: کل باقی‌مانده
	e.must(err)
	eq(t, "برآورد رسید پایانی", est, "250")
}
