package usecase_test

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/shopspring/decimal"
	"testing"
)

func (e *env) trackedStock(line invdomain.TransactionLineInput) {
	typ, err := e.inv.TypeID(e.ctx, "INV_R_OPENING")
	e.must(err)
	id, err := e.inv.CreateDraft(e.ctx, e.tn, e.user, &invdomain.SaveTransactionInput{TypeID: typ, WarehouseID: e.wRaw, DocumentDate: date(1), FiscalYearID: e.fy, Lines: []invdomain.TransactionLineInput{line}})
	e.must(err)
	e.must(e.inv.FinalizeDraft(e.ctx, e.tn, e.user, id))
}
func (e *env) receiptUC() *usecase.ProductionReceiptUseCase {
	return usecase.NewProductionReceiptUseCase(mfgrepo.NewProductionReceiptRepo(e.db), mfgrepo.NewProductionOrderRepo(e.db), mfgrepo.NewMaterialIssueRepo(e.db)).WithCostFlow(e.flow)
}
func TestManufacturingBatchUsesWarehouseTracking(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE products SET tracking_type='batch' WHERE id=ANY($1)`, []uuid.UUID{e.rawP, e.fgP})
	e.must(err)
	e.trackedStock(invdomain.TransactionLineInput{VariantID: e.rawV, Quantity: dec("10"), UnitCost: dec("10"), BatchNumber: "RAW-B1"})
	options, err := e.flow.TrackingInfo(e.ctx, e.tn, e.rawV, &e.wRaw)
	e.must(err)
	if len(options.Batches) != 1 {
		t.Fatal("official batches missing")
	}
	batch := options.Batches[0].ID
	o := e.order("2", "absorb")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, VariantID: &e.rawV, Quantity: dec("3"), BatchID: &batch}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	ret, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, ReturnDate: date(3), Items: []usecase.ReturnItemInput{{IssueItemID: issue.Items[0].ID, Quantity: dec("1")}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, ret))
	produced, expires := date(4), date(20)
	rec, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: o, Quantity: dec("2"), ReceiptDate: date(4), VariantID: &e.fgV, BatchNumber: "FG-B1", ProductionDate: &produced, ExpirationDate: &expires})
	e.must(err)
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, rec.ID))
	q, value := e.stock(e.rawV, e.wRaw)
	eq(t, "batch return quantity", q, "8")
	eq(t, "batch return original value", value, "80")
	var links int
	e.must(e.db.QueryRow(e.ctx, `SELECT count(*)FROM inventory_transaction_lines l JOIN inventory_batches b ON b.id=l.batch_id WHERE l.transaction_id=(SELECT inventory_transaction_id FROM production_receipts WHERE id=$1)AND b.batch_number='FG-B1'AND b.production_date=$2 AND b.expiration_date=$3`, rec.ID, produced, expires).Scan(&links))
	if links != 1 {
		t.Fatal("output batch/date not owned by Inventory")
	}
	if _, err := e.flow.TrackingInfo(e.ctx, uuid.New(), e.rawV, &e.wRaw); code(err) != "INVALID_TRACKING_REFERENCE" {
		t.Fatal(err)
	}
}
func TestManufacturingSerialConsumeReturnAndReceipt(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE products SET tracking_type='serial'WHERE id=ANY($1)`, []uuid.UUID{e.rawP, e.fgP})
	e.must(err)
	e.trackedStock(invdomain.TransactionLineInput{VariantID: e.rawV, Quantity: dec("4"), UnitCost: dec("10"), Serials: []string{"R1", "R2", "R3", "R4"}})
	o := e.order("1", "absorb")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, VariantID: &e.rawV, Quantity: dec("2"), Serials: []string{" R1 ", "R2"}}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	_, err = e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, Items: []usecase.ReturnItemInput{{IssueItemID: issue.Items[0].ID, Quantity: dec("1"), Serials: []string{"R3"}}}})
	if code(err) != "INVALID_RETURN_SERIALS" {
		t.Fatal(err)
	}
	ret, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, ReturnDate: date(3), Items: []usecase.ReturnItemInput{{IssueItemID: issue.Items[0].ID, Quantity: dec("1"), Serials: []string{"R1"}}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, ret))
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, ret))
	retable, err := e.flow.Returnable(e.ctx, e.tn, o)
	e.must(err)
	if len(retable) != 1 || len(retable[0].Serials) != 1 || retable[0].Serials[0] != "R2" {
		t.Fatalf("returnable %+v", retable)
	}
	rec, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: o, Quantity: dec("1"), ReceiptDate: date(4), Serials: []string{"F1"}})
	e.must(err)
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, rec.ID))
	got, err := mfgrepo.NewProductionReceiptRepo(e.db).GetByID(e.ctx, e.tn, rec.ID)
	e.must(err)
	if got.VariantID == nil || *got.VariantID != e.fgV || len(got.Serials) != 1 || got.Serials[0] != "F1" {
		t.Fatalf("receipt tracking %+v", got)
	}
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "serial output units", q, "1")
	eq(t, "serial output cost", value, "10")
	var status string
	e.must(e.db.QueryRow(e.ctx, `SELECT status FROM inventory_serials WHERE tenant_id=$1 AND serial_number='R1'`, e.tn).Scan(&status))
	if status != "available" {
		t.Fatal(status)
	}
}

type testReservations struct{ quantity decimal.Decimal }

func (r testReservations) ReservedInTx(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, uuid.UUID) (decimal.Decimal, error) {
	return r.quantity, nil
}
func TestReleaseUsesFrozenVariantAndReservedAvailability(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	uc := usecase.NewBOMUseCase(mfgrepo.NewBOMRepo(e.db))
	b, err := uc.Create(e.ctx, e.tn, domain.CreateBOMInput{ProductID: e.fgP, OutputVariantID: &e.fgV, Code: "V", Name: "فرمول گونه", Version: "1", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true, Items: []domain.CreateBOMItemInput{{ComponentProductID: e.rawP, ComponentVariantID: &e.rawV, Quantity: dec("2"), Unit: "عدد"}}})
	e.must(err)
	o, err := usecase.NewProductionOrderUseCase(mfgrepo.NewProductionOrderRepo(e.db), mfgrepo.NewBOMRepo(e.db)).Create(e.ctx, e.tn, domain.CreateProductionOrderInput{ProductID: e.fgP, BOMID: b.ID, PlannedQuantity: dec("4"), FiscalYearID: &e.fy, SourceWarehouseID: &e.wRaw, DestinationWarehouseID: &e.wFG})
	e.must(err)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o.ID, domain.OrderStatusApproved, ""))
	e.inv.WithStockReservations(testReservations{dec("4")})
	availability, err := e.flow.OrderAvailability(e.ctx, e.tn, o.ID)
	e.must(err)
	if availability.AllSufficient {
		t.Fatal("reserved stock counted as available")
	}
	eq(t, "shortage", availability.Rows[0].Shortage, "2")
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o.ID, domain.OrderStatusReleased, ""); code(err) != "MATERIAL_SHORTAGE" {
		t.Fatal(err)
	}
	e.inv.WithStockReservations(testReservations{dec("1")})
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o.ID, domain.OrderStatusReleased, ""))
	// The new default must never silently replace the order's fixed variant.
	_, err = e.db.Exec(e.ctx, `UPDATE product_variants SET is_default=false WHERE id=$1`, e.rawV)
	e.must(err)
	var other uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO product_variants(tenant_id,product_id,is_default,is_active,combination_key)VALUES($1,$2,true,true,'second')RETURNING id`, e.tn, e.rawP).Scan(&other))
	availability, err = e.flow.OrderAvailability(e.ctx, e.tn, o.ID)
	e.must(err)
	if availability.Rows[0].VariantID != e.rawV {
		t.Fatal("frozen variant drifted")
	}
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o.ID, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("8")}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	got, err := mfgrepo.NewMaterialIssueRepo(e.db).GetByID(e.ctx, e.tn, issue.ID)
	e.must(err)
	if got.Items[0].VariantID == nil || *got.Items[0].VariantID != e.rawV {
		t.Fatal("issue ignored snapshot variant")
	}
	e.inv.WithStockReservations(testReservations{dec("3")})
	extra, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o.ID, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, VariantID: &e.rawV, Quantity: dec("1")}}})
	e.must(err)
	if err := e.flow.PostIssue(e.ctx, e.tn, e.user, extra.ID); code(err) != "STOCK_RESERVED" {
		t.Fatal(err)
	}
}

func TestManufacturingGenealogyBothDirections(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE products SET tracking_type='batch' WHERE id=ANY($1)`, []uuid.UUID{e.rawP, e.fgP})
	e.must(err)
	e.trackedStock(invdomain.TransactionLineInput{VariantID: e.rawV, Quantity: dec("10"), UnitCost: dec("10"), BatchNumber: "RAW-TRACE"})
	options, err := e.flow.TrackingInfo(e.ctx, e.tn, e.rawV, &e.wRaw)
	e.must(err)
	batch := options.Batches[0].ID
	o := e.order("2", "absorb")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, VariantID: &e.rawV, Quantity: dec("2"), BatchID: &batch}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	receipt, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: o, Quantity: dec("2"), ReceiptDate: date(3), BatchNumber: "FG-TRACE"})
	e.must(err)
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, receipt.ID))
	for _, filter := range []struct {
		variant uuid.UUID
		batch   string
	}{{e.rawV, "RAW-TRACE"}, {e.fgV, "FG-TRACE"}} {
		rows, total, err := e.flow.Genealogy(e.ctx, e.tn, &filter.variant, nil, "", filter.batch, 1)
		e.must(err)
		if total != 1 || len(rows) != 1 {
			t.Fatalf("trace %s: %d %v", filter.batch, total, rows)
		}
		var result struct {
			ID    uuid.UUID `json:"id"`
			Links []struct {
				Kind  string `json:"kind"`
				Batch string `json:"batch_number"`
			} `json:"links"`
		}
		e.must(json.Unmarshal(rows[0], &result))
		if result.ID != o || len(result.Links) != 2 {
			t.Fatal(string(rows[0]))
		}
		if bytes.Contains(rows[0], []byte("unit_cost")) || bytes.Contains(rows[0], []byte("total_cost")) {
			t.Fatal("trace leaked costs")
		}
	}
	if _, _, err := e.flow.Genealogy(e.ctx, uuid.New(), &e.rawV, nil, "", "", 1); code(err) != "INVALID_TRACKING_REFERENCE" {
		t.Fatal(err)
	}
	rows, total, err := e.flow.Genealogy(e.ctx, e.tn, &e.rawV, nil, "", "UNKNOWN", 1)
	e.must(err)
	if len(rows) != 0 || total != 0 {
		t.Fatal("batch filter ignored")
	}
}

func TestSerialReturnCancellationKeepsOriginalIdentity(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE products SET tracking_type='serial'WHERE id=$1`, e.rawP)
	e.must(err)
	e.trackedStock(invdomain.TransactionLineInput{VariantID: e.rawV, Quantity: dec("1"), UnitCost: dec("10"), Serials: []string{"ORIGINAL-S"}})
	o := e.order("1", "absorb")
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, VariantID: &e.rawV, Quantity: dec("1"), Serials: []string{"ORIGINAL-S"}}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID))
	ret, err := e.flow.CreateReturn(e.ctx, e.tn, usecase.CreateReturnInput{ProductionOrderID: o, WarehouseID: e.wRaw, ReturnDate: date(3), Items: []usecase.ReturnItemInput{{IssueItemID: issue.Items[0].ID, Quantity: dec("1"), Serials: []string{"ORIGINAL-S"}}}})
	e.must(err)
	e.must(e.flow.PostReturn(e.ctx, e.tn, e.user, ret))
	e.must(e.flow.CancelReturn(e.ctx, e.tn, e.user, ret))
	var status string
	e.must(e.db.QueryRow(e.ctx, `SELECT status FROM inventory_serials WHERE tenant_id=$1 AND serial_number='ORIGINAL-S'`, e.tn).Scan(&status))
	if status != "issued" {
		t.Fatal(status)
	}
	e.must(e.flow.CancelIssue(e.ctx, e.tn, e.user, issue.ID))
	e.must(e.db.QueryRow(e.ctx, `SELECT status FROM inventory_serials WHERE tenant_id=$1 AND serial_number='ORIGINAL-S'`, e.tn).Scan(&status))
	if status != "available" {
		t.Fatal(status)
	}
	q, value := e.stock(e.rawV, e.wRaw)
	eq(t, "cancel serial documents quantity", q, "1")
	eq(t, "cancel serial documents value", value, "10")
}
