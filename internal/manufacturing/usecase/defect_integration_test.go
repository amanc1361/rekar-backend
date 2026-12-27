package usecase_test

import (
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"testing"
)

func TestDefectiveReceiptIsOfficialOutputAndSeparateFromHealthy(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE warehouses SET sale_blocked=true WHERE id=$1`, e.wFG)
	e.must(err)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("4", "absorb")
	e.issue(o, "4", 2)
	input := usecase.CreateReceiptInput{ProductionOrderID: o, Quantity: dec("1"), ReceiptDate: date(3), WarehouseID: &e.wFG, OutputKind: "defective", DefectType: "reworkable", DefectReason: "عیب سطح"}
	if _, err := e.receiptUC().Create(e.ctx, e.tn, input); code(err) != "DEFECT_PERMISSION_REQUIRED" {
		t.Fatal(err)
	}
	ctx := contextkey.WithPermissions(e.ctx, []string{"prd:defect:record"})
	r, err := e.receiptUC().Create(ctx, e.tn, input)
	e.must(err)
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID); code(err) != "DEFECT_PERMISSION_REQUIRED" {
		t.Fatal(err)
	}
	e.must(e.flow.PostReceipt(ctx, e.tn, e.user, r.ID))
	e.must(e.flow.PostReceipt(ctx, e.tn, e.user, r.ID))
	e.receipt(o, "3", "0", 4)
	summary, err := e.flow.OutputSummary(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "healthy", summary.Healthy, "3")
	eq(t, "defective", summary.Defective, "1")
	eq(t, "reworkable", summary.Reworkable, "1")
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "official all outputs", q, "4")
	eq(t, "all output allocation", value, "40")
	got, err := mfgrepo.NewProductionReceiptRepo(e.db).GetByID(e.ctx, e.tn, r.ID)
	e.must(err)
	if got.OutputKind != "defective" || got.DefectType != "reworkable" || got.InventoryTransactionID == nil {
		t.Fatal(got)
	}
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusClosed, ""))
}

func TestRejectedQCAllowsControlledDefectiveStorage(t *testing.T) {
	e := setup(t)
	_, err := e.db.Exec(e.ctx, `UPDATE warehouses SET sale_blocked=true WHERE id=$1`, e.wFG)
	e.must(err)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("1", "absorb")
	e.issue(o, "1", 2)
	ctx := contextkey.WithPermissions(e.ctx, []string{"prd:defect:record"})
	r, err := e.receiptUC().Create(ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: o, Quantity: dec("1"), ReceiptDate: date(3), WarehouseID: &e.wFG, OutputKind: "defective", DefectType: "reworkable", DefectReason: "عیب"})
	e.must(err)
	qc := e.qualityTemplate()
	id, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, domain.QualityInput{RequestKey: "rejected-rework", TemplateID: qc.ID, TargetType: "receipt", TargetID: r.ID, Measurements: []domain.QualityMeasurement{{Key: "look", Value: "false"}}, Disposition: "rework", Notes: "سطح نیازمند اصلاح"})
	e.must(err)
	e.must(e.flow.ApproveQuality(e.ctx, e.tn, e.user, o, id))
	e.must(e.flow.PostReceipt(ctx, e.tn, e.user, r.ID))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusClosed, ""))
	summary, err := e.flow.OutputSummary(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "rejected not healthy", summary.Healthy, "0")
	eq(t, "rejected stored separately", summary.Defective, "1")
}
