package usecase_test

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	salesdocs "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	storeparty "github.com/saas-accounting/backend/internal/store/party"
	storesale "github.com/saas-accounting/backend/internal/store/sale"
	"github.com/shopspring/decimal"
	"testing"
)

type actualShopDemands struct{}

func (actualShopDemands) ReadInTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, kind string, line uuid.UUID) (usecase.DemandSource, error) {
	r, err := storesale.ReadProductionOrderLine(ctx, tx, tenant, line)
	return usecase.DemandSource{Kind: kind, OrderID: r.OrderID, LineID: r.LineID, ProductID: r.ProductID, VariantID: &r.VariantID, Number: r.Number, Customer: r.Customer, Status: r.Status, Quantity: r.Quantity, Delivered: &r.Delivered}, err
}
func (actualShopDemands) ListInTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, kind string, p uuid.UUID, page int) ([]usecase.DemandSource, int64, error) {
	rows, total, err := storesale.ListProductionOrderLines(ctx, tx, tenant, p, page)
	out := []usecase.DemandSource{}
	for _, r := range rows {
		id, delivered := r.VariantID, r.Delivered
		out = append(out, usecase.DemandSource{Kind: kind, OrderID: r.OrderID, LineID: r.LineID, ProductID: r.ProductID, VariantID: &id, Number: r.Number, Customer: r.Customer, Status: r.Status, Quantity: r.Quantity, Delivered: &delivered})
	}
	return out, total, err
}
func (e *env) shopDemand(number int, qty string) (uuid.UUID, uuid.UUID) {
	var o, l uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO shop_orders(tenant_id,order_number,status,customer_name,mobile,payment_method)VALUES($1,$2,'paid','مشتری تولید','09120000000','cod')RETURNING id`, e.tn, number).Scan(&o))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO shop_order_lines(tenant_id,order_id,variant_id,item_name,quantity,unit_price,line_total)VALUES($1,$2,$3,'محصول',$4,10,10)RETURNING id`, e.tn, o, e.fgV, dec(qty)).Scan(&l))
	return o, l
}
func TestMixedDemandsUseOfficialShopSourceAndDoNotRewriteReleasedPlan(t *testing.T) {
	e := setup(t)
	e.flow.WithDemands(actualShopDemands{})
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("5", "absorb")
	_, err := e.db.Exec(e.ctx, `UPDATE production_orders SET status='draft'WHERE id=$1`, o)
	e.must(err)
	source, a := e.shopDemand(1, "3")
	_, b := e.shopDemand(2, "2")
	e.must(e.flow.SaveDemands(e.ctx, e.tn, e.user, o, []usecase.DemandAllocation{{SourceType: "shop_order", SourceLineID: a, Quantity: dec("2")}, {SourceType: "shop_order", SourceLineID: b, Quantity: dec("1")}}))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusReleased, ""))
	e.issue(o, "5", 2)
	e.receipt(o, "2", "0", 3)
	result, err := e.flow.Demands(e.ctx, e.tn, o)
	e.must(err)
	rows := result["rows"].([]usecase.DemandView)
	eq(t, "first demand produced", rows[0].Produced, "2")
	eq(t, "second demand pending", rows[1].Remaining, "1")
	eq(t, "stock planned", result["stock_planned_quantity"].(decimal.Decimal), "2")
	_, err = e.db.Exec(e.ctx, `UPDATE shop_orders SET status='cancelled'WHERE id=$1`, source)
	e.must(err)
	result, err = e.flow.Demands(e.ctx, e.tn, o)
	e.must(err)
	rows = result["rows"].([]usecase.DemandView)
	if !rows[0].Changed || !rows[0].Quantity.Equal(dec("2")) {
		t.Fatal(rows)
	}
	if err := e.flow.SaveDemands(e.ctx, e.tn, e.user, o, nil); code(err) != "ORDER_NOT_EDITABLE" {
		t.Fatal(err)
	}
	if _, err := e.flow.Demands(e.ctx, uuid.New(), o); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
}
func TestWIPAtDateKeepsReversalsAndDeletedDraftCostHistory(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("4", "absorb")
	e.issue(o, "4", 2)
	d := date(2)
	repo := mfgrepo.NewProductionCostRepo(e.db)
	cost, err := repo.Add(e.ctx, e.tn, &domain.AddProductionCostInput{ProductionOrderID: o, CostType: domain.CostTypeLabor, Amount: dec("20"), CostDate: &d, RequestKey: "dated-wage"})
	e.must(err)
	before, err := e.flow.WIPAt(e.ctx, e.tn, o, date(2).Format("2006-01-02"), 1)
	e.must(err)
	eq(t, "dated accumulated WIP", before.Balance, "60")
	e.receipt(o, "2", "0", 3)
	after, err := e.flow.WIPAt(e.ctx, e.tn, o, date(3).Format("2006-01-02"), 1)
	e.must(err)
	eq(t, "partial WIP", after.Balance, "30")
	eq(t, "partial allocated", after.Allocated, "30")
	if after.Reconstructed {
		t.Fatal("new history marked reconstructed")
	}
	// A separate draft cost can be reversed before absorption; its old dated value remains visible.
	another := e.order("1", "absorb")
	draft, err := repo.Add(e.ctx, e.tn, &domain.AddProductionCostInput{ProductionOrderID: another, CostType: domain.CostTypeLabor, Amount: dec("7"), CostDate: &d, RequestKey: "deleted-wage"})
	e.must(err)
	e.must(repo.Delete(e.ctx, e.tn, draft.ID))
	historic, err := e.flow.WIPAt(e.ctx, e.tn, another, date(2).Format("2006-01-02"), 1)
	e.must(err)
	eq(t, "deleted cost historical value", historic.Balance, "7")
	today, err := e.flow.WIPAt(e.ctx, e.tn, another, "2026-12-31", 1)
	e.must(err)
	eq(t, "deleted cost reversal", today.Balance, "0")
	if cost.ID == uuid.Nil {
		t.Fatal("missing dated cost")
	}
}
func TestOverheadRulePrecedenceAndAtomicApplication(t *testing.T) {
	e := setup(t)
	repo := mfgrepo.NewProductionCostRepo(e.db)
	e.flow.WithCostWriter(repo)
	o := e.order("2", "absorb")
	e.stockIn(e.rawV, "10", "10", 1)
	e.issue(o, "4", 2)
	general, err := e.flow.CreateOverheadRule(e.ctx, e.tn, e.user, usecase.OverheadRule{Group: "electricity", Name: "برق", Version: "1", Base: "material_value", Rate: dec("0.1"), ValidFrom: "2026-01-01"})
	e.must(err)
	e.must(e.flow.PublishOverhead(e.ctx, e.tn, e.user, general.ID))
	center, err := e.flow.SaveWorkCenter(e.ctx, e.tn, e.user, domain.WorkCenter{Code: "WC", Name: "مرکز", IsActive: true})
	e.must(err)
	specific, err := e.flow.CreateOverheadRule(e.ctx, e.tn, e.user, usecase.OverheadRule{Group: "electricity", Name: "برق مرکز", Version: "1", WorkCenterID: &center.ID, Base: "material_value", Rate: dec("0.2"), ValidFrom: "2026-01-01"})
	e.must(err)
	e.must(e.flow.PublishOverhead(e.ctx, e.tn, e.user, specific.ID))
	input := usecase.ApplyOverheadInput{Group: "electricity", WorkCenterID: &center.ID, RequestKey: "apply-electricity"}
	id, err := e.flow.ApplyOverhead(e.ctx, e.tn, e.user, o, input)
	e.must(err)
	again, err := e.flow.ApplyOverhead(e.ctx, e.tn, e.user, o, input)
	e.must(err)
	if id != again {
		t.Fatal("duplicate overhead")
	}
	costs, err := repo.ListByOrder(e.ctx, e.tn, o)
	e.must(err)
	if len(costs) != 1 {
		t.Fatal(costs)
	}
	eq(t, "specific precedence", costs[0].Amount, "8")
	center2, err := e.flow.SaveWorkCenter(e.ctx, e.tn, e.user, domain.WorkCenter{Code: "WC2", Name: "مرکز دوم", IsActive: true})
	e.must(err)
	second, err := e.flow.ApplyOverhead(e.ctx, e.tn, e.user, o, usecase.ApplyOverheadInput{Group: "electricity", WorkCenterID: &center2.ID, RequestKey: "center-two"})
	e.must(err)
	_, err = e.flow.ApplyOverhead(e.ctx, e.tn, e.user, o, usecase.ApplyOverheadInput{Group: "electricity", RequestKey: "global-overlap"})
	if err == nil {
		t.Fatal("global application overlapped center allocations")
	}
	e.must(e.flow.ReverseOverhead(e.ctx, e.tn, e.user, o, second, "اصلاح مرکز دوم"))
	e.must(e.flow.ReverseOverhead(e.ctx, e.tn, e.user, o, id, "اصلاح کارکرد"))
	input.RequestKey = "apply-again"
	_, err = e.flow.ApplyOverhead(e.ctx, e.tn, e.user, o, input)
	e.must(err)
	e.receipt(o, "2", "0", 3)
	_, v := e.stock(e.fgV, e.wFG)
	eq(t, "overhead allocated once", v, "48")
}
func TestSubcontractCompanyMaterialsUseRealTransfersAndReconcile(t *testing.T) {
	e := setup(t)
	engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
	party, err := storeparty.NewService(e.db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)), engine).Create(e.ctx, e.tn, e.user, &storeparty.Input{Name: "پیمانکار", Type: storeparty.TypeBuyerSeller, LegalKind: storeparty.LegalIndividual})
	e.must(err)
	e.flow.WithContractors(storeparty.ContractorNameInTx)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("2", "absorb")
	var custody uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO warehouses(tenant_id,code,name)VALUES($1,'VENDOR','نزد پیمانکار')RETURNING id`, e.tn).Scan(&custody))
	sub, err := e.flow.CreateSubcontract(e.ctx, e.tn, e.user, o, usecase.SubcontractInput{ContractorID: party.ID, Mode: "company_materials", SourceWarehouseID: e.wRaw, CustodyWarehouseID: custody, Planned: dec("2"), RequestKey: "contract-1"})
	e.must(err)
	sent, err := e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "send", RequestKey: "send-1", Reason: "ارسال مواد شرکت", Date: date(2).Format("2006-01-02"), Lines: []usecase.SubcontractLine{{VariantID: e.rawV, Quantity: dec("8")}}})
	e.must(err)
	if sent == uuid.Nil {
		t.Fatal("missing transfer")
	}
	q, v := e.stock(e.rawV, custody)
	eq(t, "custody owned qty", q, "8")
	eq(t, "custody owned value", v, "80")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, WarehouseID: &custody, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, VariantID: &e.rawV, Quantity: dec("6")}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "consume", RequestKey: "consume-1", Reason: "مصرف واقعی", SourceID: &issue.ID})
	e.must(err)
	if err := e.flow.CancelIssue(e.ctx, e.tn, e.user, issue.ID); code(err) != "SOURCE_LINKED_TO_SUBCONTRACT" {
		t.Fatal(err)
	}
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "return", RequestKey: "return-1", Reason: "مواد استفاده‌نشده", Date: date(3).Format("2006-01-02"), Lines: []usecase.SubcontractLine{{VariantID: e.rawV, Quantity: dec("2")}}})
	e.must(err)
	receipt := e.receipt(o, "2", "0", 4)
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "receive", RequestKey: "receive-1", Reason: "دریافت محصول", SourceID: &receipt})
	e.must(err)
	e.must(e.flow.CloseSubcontract(e.ctx, e.tn, e.user, o, sub))
	q, v = e.stock(e.rawV, custody)
	eq(t, "custody reconciled qty", q, "0")
	eq(t, "custody reconciled value", v, "0")
	_, v = e.stock(e.fgV, e.wFG)
	eq(t, "subcontract actual material value", v, "60")
	rows, err := e.flow.Subcontracts(e.ctx, e.tn, o)
	e.must(err)
	var view map[string]any
	e.must(json.Unmarshal(rows[0], &view))
	if view["contractor_name"] != "پیمانکار" {
		t.Fatal(view)
	}
}

func TestDemandAllocationSerializesCompetingOrders(t *testing.T) {
	e := setup(t)
	e.flow.WithDemands(actualShopDemands{})
	_, line := e.shopDemand(10, "3")
	a, b := e.order("2", "absorb"), e.order("2", "absorb")
	_, err := e.db.Exec(e.ctx, `UPDATE production_orders SET status='draft'WHERE id=ANY($1)`, []uuid.UUID{a, b})
	e.must(err)
	results := make(chan error, 2)
	for _, order := range []uuid.UUID{a, b} {
		go func(id uuid.UUID) {
			results <- e.flow.SaveDemands(e.ctx, e.tn, e.user, id, []usecase.DemandAllocation{{SourceType: "shop_order", SourceLineID: line, Quantity: dec("2")}})
		}(order)
	}
	successes, denied := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			successes++
		} else if code(err) == "DEMAND_OVERALLOCATED" {
			denied++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || denied != 1 {
		t.Fatal(successes, denied)
	}
}
func TestSubcontractReconciliationFailureRollsBackRealTransfer(t *testing.T) {
	e := setup(t)
	engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
	party, err := storeparty.NewService(e.db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)), engine).Create(e.ctx, e.tn, e.user, &storeparty.Input{Name: "پیمانکار", Type: storeparty.TypeBuyerSeller, LegalKind: storeparty.LegalIndividual})
	e.must(err)
	e.flow.WithContractors(storeparty.ContractorNameInTx)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("2", "absorb")
	var wh uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO warehouses(tenant_id,code,name)VALUES($1,'CUSTODY','نزد پیمانکار')RETURNING id`, e.tn).Scan(&wh))
	subs := []uuid.UUID{}
	for i, qty := range []string{"8", "2"} {
		key := []string{"s1", "s2"}[i]
		sub, err := e.flow.CreateSubcontract(e.ctx, e.tn, e.user, o, usecase.SubcontractInput{ContractorID: party.ID, Mode: "company_materials", SourceWarehouseID: e.wRaw, CustodyWarehouseID: wh, Planned: dec("1"), RequestKey: key})
		e.must(err)
		subs = append(subs, sub)
		_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "send", RequestKey: "send", Reason: "ارسال", Date: date(2).Format("2006-01-02"), Lines: []usecase.SubcontractLine{{VariantID: e.rawV, Quantity: dec(qty)}}})
		e.must(err)
	}
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, subs[0], usecase.SubcontractEventInput{Kind: "return", RequestKey: "too-much", Reason: "کنترل تخصیص", Date: date(3).Format("2006-01-02"), Lines: []usecase.SubcontractLine{{VariantID: e.rawV, Quantity: dec("9")}}})
	if code(err) != "SUBCONTRACT_MATERIAL_OVERUSED" {
		t.Fatal(err)
	}
	q, v := e.stock(e.rawV, wh)
	eq(t, "failed reconcile retains custody qty", q, "10")
	eq(t, "failed reconcile retains custody value", v, "100")
	var count int
	e.must(e.db.QueryRow(e.ctx, `SELECT count(*)FROM production_subcontract_events WHERE tenant_id=$1 AND request_key='too-much'`, e.tn).Scan(&count))
	if count != 0 {
		t.Fatal("partial failed event")
	}
}

func TestContractorSuppliedMaterialsReuseExistingServiceCost(t *testing.T) {
	e := setup(t)
	o := e.order("1", "absorb")
	engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
	party, err := storeparty.NewService(e.db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)), engine).Create(e.ctx, e.tn, e.user, &storeparty.Input{Name: "تأمین پیمانکار", Type: storeparty.TypeBuyerSeller, LegalKind: storeparty.LegalIndividual})
	e.must(err)
	e.flow.WithContractors(storeparty.ContractorNameInTx)
	var wh uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO warehouses(tenant_id,code,name)VALUES($1,'CONTRACTOR','نزد پیمانکار')RETURNING id`, e.tn).Scan(&wh))
	sub, err := e.flow.CreateSubcontract(e.ctx, e.tn, e.user, o, usecase.SubcontractInput{ContractorID: party.ID, Mode: "contractor_materials", SourceWarehouseID: e.wRaw, CustodyWarehouseID: wh, Planned: dec("1"), RequestKey: "contractor-supplies"})
	e.must(err)
	var center uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT accounting_detail_id FROM cost_centers WHERE tenant_id=$1 AND center_type='production'AND is_active ORDER BY name LIMIT 1`, e.tn).Scan(&center))
	preview, err := engine.Preview(e.ctx, e.tn, &pc.Request{DocumentTypeCode: "PRODUCTION_COST", DocumentDate: date(1), Details: map[string]uuid.UUID{"COSTCENTER_TAFS": center}, Amounts: map[string]decimal.Decimal{"MFG_OVERHEAD_AMOUNT": dec("100")}})
	e.must(err)
	var entry, line uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO journal_entries(tenant_id,fiscal_year_id,document_number,journal_number,entry_date,description,status,source,total_debit,total_credit,created_by)VALUES($1,$2,1001,1001,$3,'خدمت قبلاً ثبت‌شده','final','manual',100,100,$4)RETURNING id`, e.tn, e.fy, date(1), e.user).Scan(&entry))
	for i, p := range preview.Lines {
		var id uuid.UUID
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO journal_lines(entry_id,line_no,account_id,debit,credit)VALUES($1,$2,$3,$4,$5)RETURNING id`, entry, i+1, p.MoenID, p.Debit, p.Credit).Scan(&id))
		if p.TafsiliID != nil {
			_, err = e.db.Exec(e.ctx, `INSERT INTO journal_line_tafsilis(line_id,tafsili_id)VALUES($1,$2)`, id, p.TafsiliID)
			e.must(err)
		}
		if p.Debit.IsPositive() {
			line = id
		}
	}
	repo := mfgrepo.NewProductionCostRepo(e.db).WithSourcePreviewer(engine)
	cost, err := repo.Add(e.ctx, e.tn, &domain.AddProductionCostInput{ProductionOrderID: o, CostType: domain.CostTypeOverhead, Amount: dec("100"), SourceJournalLineID: &line, RequestKey: "contract-service"})
	e.must(err)
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "service", RequestKey: "service-link", Reason: "تخصیص خدمت خریداری‌شده", SourceID: &cost.ID})
	e.must(err)
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "send", RequestKey: "forbidden-send", Reason: "مواد پیمانکار است", Date: date(2).Format("2006-01-02"), Lines: []usecase.SubcontractLine{{VariantID: e.rawV, Quantity: dec("1")}}})
	if code(err) != "NO_COMPANY_MATERIALS" {
		t.Fatal(err)
	}
	receipt := e.receipt(o, "1", "0", 3)
	_, err = e.flow.SubcontractEvent(e.ctx, e.tn, e.user, o, sub, usecase.SubcontractEventInput{Kind: "receive", RequestKey: "received-contract-product", Reason: "دریافت از پیمانکار", SourceID: &receipt})
	e.must(err)
	e.must(e.flow.CloseSubcontract(e.ctx, e.tn, e.user, o, sub))
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "contractor supply product", q, "1")
	eq(t, "service reused actual value", value, "100")
	var entries int
	e.must(e.db.QueryRow(e.ctx, `SELECT count(*)FROM journal_entries WHERE tenant_id=$1 AND deleted_at IS NULL AND status<>'voided'`, e.tn).Scan(&entries))
	if entries != 2 {
		t.Fatal("expected original journal and official inventory receipt only", entries)
	}
}

func TestLegacySalesOrderDemandViewUsesOfficialSalesTables(t *testing.T) {
	e := setup(t)
	var customer, order, line uuid.UUID
	engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
	party, err := storeparty.NewService(e.db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)), engine).Create(e.ctx, e.tn, e.user, &storeparty.Input{Name: "مشتری سفارش فروش", Type: storeparty.TypeBuyerSeller, LegalKind: storeparty.LegalIndividual})
	e.must(err)
	customer = party.ID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO sales_documents(tenant_id,fiscal_year_id,document_type,document_number,status,document_date,customer_id,created_by)VALUES($1,$2,'order',1,'confirmed',$3,$4,$5)RETURNING id`, e.tn, e.fy, date(1), customer, e.user).Scan(&order))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO sales_document_lines(document_id,line_no,product_id,quantity,unit_price)VALUES($1,1,$2,3,10)RETURNING id`, order, e.fgP).Scan(&line))
	tx, err := e.db.Begin(e.ctx)
	e.must(err)
	defer tx.Rollback(e.ctx)
	view, err := salesdocs.ReadProductionOrderLine(e.ctx, tx, e.tn, line)
	e.must(err)
	if view.Customer != "مشتری سفارش فروش" || view.ProductID != e.fgP || !view.Quantity.Equal(dec("3")) {
		t.Fatal(view)
	}
	rows, total, err := salesdocs.ListProductionOrderLines(e.ctx, tx, e.tn, e.fgP, 1)
	e.must(err)
	if total != 1 || len(rows) != 1 {
		t.Fatal(rows, total)
	}
	if _, err := salesdocs.ReadProductionOrderLine(e.ctx, tx, uuid.New(), line); err != pgx.ErrNoRows {
		t.Fatal(err)
	}
}
