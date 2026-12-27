package usecase_test

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/shopspring/decimal"
	"os"
	"sync"
	"testing"
	"time"
)

func TestOrderWorkflowFreezesBOM(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "20", "10", 1)
	o := e.order("4", "absorb")
	var bom uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `UPDATE production_orders SET status='draft' WHERE id=$1 RETURNING bom_id`, o).Scan(&bom))
	_, err := e.db.Exec(e.ctx, `INSERT INTO bom_items(tenant_id,bom_id,component_product_id,quantity,unit) VALUES($1,$2,$3,2,'عدد')`, e.tn, bom, e.rawP)
	e.must(err)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	// repeated request is a no-op, preserving the original snapshot and history
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	_, err = e.db.Exec(e.ctx, `UPDATE bom_items SET quantity=99 WHERE bom_id=$1`, bom)
	e.must(err)
	need, err := e.flow.Remaining(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "frozen requirement", need[0].Required, "8")
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusReleased, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusInProgress, ""))
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusOnHold, ""); code(err) != "REASON_REQUIRED" {
		t.Fatal(err)
	}
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusOnHold, "توقف دستگاه"))
	history, err := e.flow.OrderHistory(e.ctx, e.tn, o)
	e.must(err)
	if len(history) != 4 {
		t.Fatalf("history %d", len(history))
	}
	var audits int
	e.must(e.db.QueryRow(e.ctx, `SELECT count(*) FROM audit_logs WHERE tenant_id=$1 AND resource_id=$2 AND action='status_changed'`, e.tn, o).Scan(&audits))
	if audits != 4 {
		t.Fatalf("audits %d", audits)
	}
	// frozen header/items are actually read by the repository used by HTTP/variance
	order, err := mfgrepo.NewProductionOrderRepo(e.db).GetByID(e.ctx, e.tn, o)
	e.must(err)
	if order.BOMSnapshot == nil || order.SnapshotOrigin != "captured" || len(order.BOMSnapshot.Items) != 1 {
		t.Fatalf("snapshot %+v", order)
	}
	eq(t, "original quantity", order.BOMSnapshot.Items[0].Quantity, "2")
}
func TestCompletionIsSeparateFromClosing(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("4", "absorb")
	e.issue(o, "4", 2)
	e.receipt(o, "2", "0", 3)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""))
	var status, cost string
	e.must(e.db.QueryRow(e.ctx, `SELECT status,cost_status FROM production_orders WHERE id=$1`, o).Scan(&status, &cost))
	if status != "completed" || cost != "open" {
		t.Fatalf("%s %s", status, cost)
	}
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusClosed, ""); code(err) != "WIP_REMAINS" {
		t.Fatalf("WIP must block closing: %v", err)
	}
	// A controlled reopening lets late costs/partial completion be corrected
	// through the existing reversal and receipt path, preserving all history.
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusInProgress, "اصلاح"); code(err) != "CORRECTION_DENIED" {
		t.Fatal(err)
	}
	correctionCtx := contextkey.WithPermissions(e.ctx, []string{"prd:order:correct"})
	e.must(e.flow.TransitionOrder(correctionCtx, e.tn, e.user, o, domain.OrderStatusInProgress, "ادامه رسیدهای جزئی"))
	e.receipt(o, "2", "0", 4)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusClosed, ""))
	// complete operational output and allocate all actual cost on another order
	full := e.order("2", "absorb")
	e.issue(full, "2", 4)
	e.receipt(full, "2", "0", 5)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, full, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, full, domain.OrderStatusClosed, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, full, domain.OrderStatusClosed, ""))
	e.must(e.db.QueryRow(e.ctx, `SELECT status,cost_status FROM production_orders WHERE id=$1`, full).Scan(&status, &cost))
	if status != "closed" || cost != "final" {
		t.Fatalf("%s %s", status, cost)
	}
}
func TestCancelPreservesDocumentsAndForeignTenant(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("2", "absorb")
	e.issue(o, "1", 2)
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCancelled, "لغو"); code(err) != "ORDER_HAS_DOCUMENTS" {
		t.Fatal(err)
	}
	if err := e.flow.TransitionOrder(e.ctx, uuid.New(), e.user, o, domain.OrderStatusCompleted, ""); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
	if _, err := e.flow.OrderHistory(e.ctx, uuid.New(), o); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
	uc := usecase.NewProductionOrderUseCase(mfgrepo.NewProductionOrderRepo(e.db), mfgrepo.NewBOMRepo(e.db))
	var b uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT bom_id FROM production_orders WHERE id=$1`, o).Scan(&b))
	foreign := uuid.New()
	if _, err := uc.Create(e.ctx, e.tn, domain.CreateProductionOrderInput{ProductID: e.fgP, BOMID: b, PlannedQuantity: dec("1"), SourceWarehouseID: &foreign, DestinationWarehouseID: &e.wFG}); code(err) != "INVALID_REFERENCE" {
		t.Fatalf("foreign warehouse %v", err)
	}
}
func TestConcurrentPostingIsIdempotent(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithTimeout(e.ctx, 15*time.Second)
	defer cancel()
	e.ctx = ctx
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("1", "absorb")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("1"), Unit: "عدد"}}})
	e.must(err)
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID) }()
	}
	wg.Wait()
	close(results)
	for err := range results {
		e.must(err)
	}
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "single inventory effect", q, "9")
	var n int
	e.must(e.db.QueryRow(e.ctx, `SELECT count(*) FROM inventory_transactions WHERE tenant_id=$1 AND source_document_id=$2`, e.tn, issue.ID).Scan(&n))
	if n != 1 {
		t.Fatalf("inventory docs %d", n)
	}
}

// Deliberately fail after the real inventory engine has written its rows. All
// stock, journal, source state and snapshots must roll back in the caller's tx.
type failAfterInventory struct{ usecase.CostInventory }

func (f failAfterInventory) PostInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *invdomain.SaveTransactionInput, src *transactions.SourceRef, reactivate bool) (uuid.UUID, *transactions.FinalizeResult, error) {
	id, result, err := f.CostInventory.PostInTx(ctx, tx, tenantID, userID, in, src, reactivate)
	if err != nil {
		return id, result, err
	}
	return id, result, errors.New("injected failure after inventory posting")
}
func (f failAfterInventory) PostReceiptWithLineTotalsInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *invdomain.SaveTransactionInput, src *transactions.SourceRef, totals map[int]decimal.Decimal, reactivate bool) (uuid.UUID, *transactions.FinalizeResult, error) {
	id, result, err := f.CostInventory.PostReceiptWithLineTotalsInTx(ctx, tx, tenantID, userID, in, src, totals, reactivate)
	if err != nil {
		return id, result, err
	}
	return id, result, errors.New("injected failure after inventory posting")
}
func TestInventoryFailureRollsBackEverything(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("1", "absorb")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("1"), Unit: "عدد"}}})
	e.must(err)
	broken := usecase.NewCostFlow(e.db, failAfterInventory{e.inv}, nil)
	if err := broken.PostIssue(e.ctx, e.tn, e.user, issue.ID); err == nil {
		t.Fatal("expected injected failure")
	}
	q, _ := e.stock(e.rawV, e.wRaw)
	eq(t, "inventory rollback", q, "10")
	var status string
	var snapshot bool
	e.must(e.db.QueryRow(e.ctx, `SELECT m.status,o.bom_snapshot IS NOT NULL FROM material_issues m JOIN production_orders o ON o.id=m.production_order_id WHERE m.id=$1`, issue.ID).Scan(&status, &snapshot))
	if status != "draft" || snapshot {
		t.Fatalf("partial state %s snapshot=%v", status, snapshot)
	}
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	q, _ = e.stock(e.rawV, e.wRaw)
	eq(t, "controlled retry", q, "9")
}
func TestPublishedBOMRequiresNewRevision(t *testing.T) {
	e := setup(t)
	uc := usecase.NewBOMUseCase(mfgrepo.NewBOMRepo(e.db))
	b, err := uc.Create(e.ctx, e.tn, domain.CreateBOMInput{ProductID: e.fgP, Code: "PUB", Name: "فرمول", Version: "1", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true, Items: []domain.CreateBOMItemInput{{ComponentProductID: e.rawP, Quantity: dec("2"), Unit: "عدد"}}})
	e.must(err)
	e.must(e.flow.PublishBOM(e.ctx, e.tn, e.user, b.ID))
	e.must(e.flow.PublishBOM(e.ctx, e.tn, e.user, b.ID))
	if _, err := uc.Update(e.ctx, e.tn, b.ID, domain.UpdateBOMInput{Name: "تغییر", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true, Items: []domain.CreateBOMItemInput{{ComponentProductID: e.rawP, Quantity: dec("9")}}}); code(err) != "BOM_PUBLISHED" {
		t.Fatal(err)
	}
	id, err := e.flow.ReviseBOM(e.ctx, e.tn, e.user, b.ID, "PUB-2", "2")
	e.must(err)
	rev, err := uc.Get(e.ctx, e.tn, id)
	e.must(err)
	if rev.PublishedAt != nil || rev.RevisionOfID == nil || *rev.RevisionOfID != b.ID || len(rev.Items) != 1 {
		t.Fatalf("revision %+v", rev)
	}
	eq(t, "revision copied material", rev.Items[0].Quantity, "2")
	if _, err := e.flow.ReviseBOM(e.ctx, uuid.New(), e.user, b.ID, "OTHER", "3"); code(err) != "BOM_NOT_FOUND" {
		t.Fatal(err)
	}
}

func TestOverproductionRequiresPermissionAndReason(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("1", "absorb")
	e.issue(o, "1", 2)
	var receipt uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity)VALUES($1,$2,'PR-OVER',$3,2)RETURNING id`, e.tn, o, date(2)).Scan(&receipt))
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, receipt); code(err) != "OVERPRODUCTION_DENIED" {
		t.Fatal(err)
	}
	ctx := contextkey.WithPermissions(e.ctx, []string{"prd:receipt:overproduce"})
	if err := e.flow.PostReceipt(ctx, e.tn, e.user, receipt); code(err) != "OVERPRODUCTION_REASON_REQUIRED" {
		t.Fatal(err)
	}
	_, err := e.db.Exec(e.ctx, `UPDATE production_receipts SET overproduction_reason='تلرانس مجاز سفارش' WHERE id=$1`, receipt)
	e.must(err)
	e.must(e.flow.PostReceipt(ctx, e.tn, e.user, receipt))
	q, _ := e.stock(e.fgV, e.wFG)
	eq(t, "permitted excess output", q, "2")
	rec, err := mfgrepo.NewProductionReceiptRepo(e.db).GetByID(e.ctx, e.tn, receipt)
	e.must(err)
	if rec.OverproductionReason == "" {
		t.Fatal("reason lost")
	}
}
func TestNetVarianceUsesOriginalInventoryUnitsAndReturns(t *testing.T) {
	e := setup(t)
	pack := e.packUnit()
	e.stockIn(e.rawV, "100", "10", 1)
	o := e.order("4", "absorb")
	var bom uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT bom_id FROM production_orders WHERE id=$1`, o).Scan(&bom))
	_, err := e.db.Exec(e.ctx, `INSERT INTO bom_items(tenant_id,bom_id,component_product_id,quantity,unit,unit_id)VALUES($1,$2,$3,1,'بسته',$4)`, e.tn, bom, e.rawP, pack)
	e.must(err)
	var issue, item uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issues(tenant_id,production_order_id,issue_no,issue_date)VALUES($1,$2,'MI-UNIT',$3)RETURNING id`, e.tn, o, date(2)).Scan(&issue))
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO material_issue_items(tenant_id,issue_id,product_id,quantity,unit,unit_id)VALUES($1,$2,$3,3,'بسته',$4)RETURNING id`, e.tn, issue, e.rawP, pack).Scan(&item))
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue))
	ret, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, ReturnDate: date(3), Items: []usecase.ReturnItemInput{{IssueItemID: item, Quantity: dec("1")}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, ret))
	// The inventory document fixed 30 out and 10 back. Changing today's unit
	// conversion must not rewrite actual consumption or the order's BOM snapshot.
	_, err = e.db.Exec(e.ctx, `UPDATE product_units SET conversion_factor=20 WHERE product_id=$1 AND unit_id=$2`, e.rawP, pack)
	e.must(err)
	v, err := usecase.NewVarianceUseCase(mfgrepo.NewProductionOrderRepo(e.db), mfgrepo.NewBOMRepo(e.db), mfgrepo.NewMaterialIssueRepo(e.db), mfgrepo.NewProductionCostRepo(e.db)).WithCostFlow(e.flow).Analyze(e.ctx, e.tn, o)
	e.must(err)
	if len(v.Materials) != 1 {
		t.Fatalf("rows %d", len(v.Materials))
	}
	eq(t, "snapshot standard base units", v.Materials[0].StandardQty, "40")
	eq(t, "net actual base units", v.Materials[0].ActualQty, "20")
	eq(t, "net actual cost", v.Materials[0].ActualCost, "200")
}

func TestRollbackRefusesToDeleteManufacturingHistory(t *testing.T) {
	e := setup(t)
	o := e.order("1", "absorb")
	var bom uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `UPDATE production_orders SET status='draft' WHERE id=$1 RETURNING bom_id`, o).Scan(&bom))
	_, err := e.db.Exec(e.ctx, `INSERT INTO bom_items(tenant_id,bom_id,component_product_id,quantity,unit)VALUES($1,$2,$3,1,'عدد')`, e.tn, bom, e.rawP)
	e.must(err)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	e.must(e.flow.PublishBOM(e.ctx, e.tn, e.user, bom))
	for _, file := range []string{"000231_manufacturing_integrity.down.sql", "000232_manufacturing_bom_publication.down.sql"} {
		sql, err := os.ReadFile("../../../migrations/sql/" + file)
		e.must(err)
		tx, err := e.db.Begin(e.ctx)
		e.must(err)
		_, err = tx.Exec(e.ctx, string(sql))
		if err == nil {
			tx.Rollback(e.ctx)
			t.Fatalf("%s deleted history", file)
		}
		e.must(tx.Rollback(e.ctx))
	}
	var snapshot bool
	e.must(e.db.QueryRow(e.ctx, `SELECT bom_snapshot IS NOT NULL FROM production_orders WHERE id=$1`, o).Scan(&snapshot))
	if !snapshot {
		t.Fatal("snapshot removed")
	}
}
