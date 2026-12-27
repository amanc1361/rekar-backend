package usecase_test

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"testing"
)

func TestReworkUsesOriginalStockAndRequiresQuality(t *testing.T) {
	for _, tracking := range []string{"none", "serial"} {
		t.Run(tracking, func(t *testing.T) { testReworkFlow(t, tracking) })
	}
}
func testReworkFlow(t *testing.T, tracking string) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE warehouses SET sale_blocked=true WHERE id=$1`, e.wFG)
	e.must(err)
	serials := []string{}
	if tracking == "serial" {
		_, err := e.db.Exec(e.ctx, `UPDATE products SET tracking_type='serial'WHERE id=$1`, e.fgP)
		e.must(err)
		serials = []string{"RW-S1", "RW-S2"}
	}
	e.stockIn(e.rawV, "10", "10", 1)
	original := e.order("2", "absorb")
	e.issue(original, "2", 2)
	ctx := contextkey.WithPermissions(e.ctx, []string{"prd:defect:record"})
	source, err := e.receiptUC().Create(ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: original, Quantity: dec("2"), ReceiptDate: date(3), WarehouseID: &e.wFG, OutputKind: "defective", DefectType: "reworkable", DefectReason: "عیب سطح", Serials: serials})
	e.must(err)
	e.must(e.flow.PostReceipt(ctx, e.tn, e.user, source.ID))
	bomRepo := mfgrepo.NewBOMRepo(e.db)
	recipe, err := usecase.NewBOMUseCase(bomRepo).Create(e.ctx, e.tn, domain.CreateBOMInput{Purpose: "rework", ProductID: e.fgP, Code: "REPAIR", Name: "اصلاح بدون مواد اضافه", Version: "1", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true})
	e.must(err)
	e.must(e.flow.PublishBOM(e.ctx, e.tn, e.user, recipe.ID))
	orderUC := usecase.NewProductionOrderUseCase(mfgrepo.NewProductionOrderRepo(e.db), bomRepo)
	created, err := orderUC.Create(e.ctx, e.tn, domain.CreateProductionOrderInput{ProductID: e.fgP, BOMID: recipe.ID, PlannedQuantity: dec("2"), SourceWarehouseID: &e.wFG, DestinationWarehouseID: &e.wFG, FiscalYearID: &e.fy})
	e.must(err)
	target := created.ID
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, target, domain.OrderStatusApproved, ""); code(err) != "REWORK_SOURCE_REQUIRED" {
		t.Fatal(err)
	}
	in := usecase.ReworkInput{SourceReceiptID: source.ID, Quantity: dec("2"), Reason: "اصلاح سطح", RequestKey: "rework-1"}
	id, err := e.flow.LinkRework(e.ctx, e.tn, e.user, target, in)
	e.must(err)
	again, err := e.flow.LinkRework(e.ctx, e.tn, e.user, target, in)
	e.must(err)
	if id != again {
		t.Fatal("duplicate rework link")
	}
	if err := e.flow.CancelReceipt(ctx, e.tn, e.user, source.ID); code(err) != "RECEIPT_HAS_REWORK" {
		t.Fatal(err)
	}
	available, err := e.flow.OrderAvailability(e.ctx, e.tn, target)
	e.must(err)
	if len(available.Rows) != 1 || available.Rows[0].VariantID != e.fgV || !available.AllSufficient {
		t.Fatal(available)
	}
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, target, domain.OrderStatusApproved, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, target, domain.OrderStatusReleased, ""))
	output, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: target, Quantity: dec("2"), ReceiptDate: date(5), Serials: serials})
	e.must(err)
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, output.ID); code(err) != "REWORK_QUALITY_REQUIRED" {
		t.Fatal(err)
	}
	qc := e.qualityTemplate()
	inspection, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, target, domain.QualityInput{RequestKey: "fixed-qc", TemplateID: qc.ID, TargetType: "receipt", TargetID: output.ID, Measurements: []domain.QualityMeasurement{{Key: "look", Value: "true"}}, Disposition: "accept"})
	e.must(err)
	e.must(e.flow.ApproveQuality(e.ctx, e.tn, e.user, target, inspection))
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, output.ID); code(err) != "REWORK_INPUT_PENDING" {
		t.Fatal(err)
	}
	consumed, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: target, Items: []usecase.CreateIssueItemInput{{ProductID: e.fgP, VariantID: &e.fgV, Quantity: dec("2"), Serials: serials}}})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, consumed.ID))
	e.cost(target, "labor", "5")
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, output.ID))
	if tracking == "serial" {
		e.must(e.flow.CancelReceipt(e.ctx, e.tn, e.user, output.ID))
		var issued int
		e.must(e.db.QueryRow(e.ctx, `SELECT count(*)FROM inventory_serials WHERE tenant_id=$1 AND variant_id=$2 AND status='issued'AND serial_number=ANY($3)`, e.tn, e.fgV, serials).Scan(&issued))
		if issued != 2 {
			t.Fatal("cancel rework must preserve issued serial identity", issued)
		}
		replacement, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: target, Quantity: dec("2"), ReceiptDate: date(6), Serials: serials})
		e.must(err)
		qi, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, target, domain.QualityInput{RequestKey: "replacement-qc", TemplateID: qc.ID, TargetType: "receipt", TargetID: replacement.ID, Measurements: []domain.QualityMeasurement{{Key: "look", Value: "true"}}, Disposition: "accept"})
		e.must(err)
		e.must(e.flow.ApproveQuality(e.ctx, e.tn, e.user, target, qi))
		e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, replacement.ID))
	}
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, target, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, target, domain.OrderStatusClosed, ""))
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "rework conserves stock", q, "2")
	eq(t, "rework adds actual service", value, "25")
	var preserved bool
	e.must(e.db.QueryRow(e.ctx, `SELECT status='posted' FROM production_receipts WHERE id=$1`, source.ID).Scan(&preserved))
	if !preserved {
		t.Fatal("original output lost")
	}
	info, err := e.flow.Rework(e.ctx, e.tn, target)
	e.must(err)
	if len(info) == 0 {
		t.Fatal("missing lineage")
	}
	options, total, err := e.flow.ReworkSources(e.ctx, e.tn, target, 1)
	e.must(err)
	if len(options) != 1 || total != 1 {
		t.Fatal(total, options)
	}
	if _, err := e.flow.LinkRework(e.ctx, uuid.New(), e.user, target, in); err == nil {
		t.Fatal("cross company link")
	}
}
