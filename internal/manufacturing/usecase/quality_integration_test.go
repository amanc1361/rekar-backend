package usecase_test

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"testing"
)

func (e *env) qualityTemplate() *domain.QualityTemplate {
	t, err := e.flow.CreateQualityTemplate(e.ctx, e.tn, e.user, domain.QualityTemplate{Code: "QC", Name: "ظاهر", Version: "1", Criteria: []domain.QualityCriterion{{Key: "look", Name: "ظاهر", Type: "boolean"}}})
	e.must(err)
	return t
}
func TestQualityGatesReceiptAndPreservesCorrection(t *testing.T) {
	e := setup(t)
	template := e.qualityTemplate()
	o := e.order("2", "absorb")
	e.stockIn(e.rawV, "10", "10", 1)
	e.issue(o, "2", 2)
	r, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: o, Quantity: dec("1"), ReceiptDate: date(3), VariantID: &e.fgV})
	e.must(err)
	in := domain.QualityInput{RequestKey: "first", TemplateID: template.ID, TargetType: "receipt", TargetID: r.ID, Measurements: []domain.QualityMeasurement{{Key: "look", Value: "false"}}, Disposition: "review", Notes: "سطح نامناسب"}
	id, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, in)
	e.must(err)
	again, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, in)
	e.must(err)
	if again != id {
		t.Fatal("duplicate inspection")
	}
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID); code(err) != "QUALITY_PENDING" {
		t.Fatal(err)
	}
	e.must(e.flow.ApproveQuality(e.ctx, e.tn, e.user, o, id))
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID); code(err) != "QUALITY_PENDING" {
		t.Fatal("approved rejection released stock", err)
	}
	in.RequestKey = "second"
	in.Measurements[0].Value = "true"
	in.Disposition = "accept"
	in.SupersedesID = &id
	in.Notes = "رفع نقص و بازرسی مجدد"
	corrected, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, in)
	e.must(err)
	e.must(e.flow.ApproveQuality(e.ctx, e.tn, e.user, o, corrected))
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID))
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID))
	rows, total, err := e.flow.ListQuality(e.ctx, e.tn, o, 1)
	e.must(err)
	if total != 2 || len(rows) != 2 || !rows[1].Superseded || rows[0].ApprovedAt == nil {
		t.Fatal(rows, total)
	}
	q, _ := e.stock(e.fgV, e.wFG)
	eq(t, "QC single receipt", q, "1")
	if _, _, err := e.flow.ListQuality(e.ctx, uuid.New(), o, 1); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
	if err := e.flow.ApproveQuality(e.ctx, uuid.New(), e.user, o, id); err == nil {
		t.Fatal("cross company approval")
	}
	in.RequestKey = "second"
	in.Notes = "changed"
	if _, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, in); code(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(err)
	}
}
func TestQualityMaterialTargetAndChangedQuantity(t *testing.T) {
	e := setup(t)
	template := e.qualityTemplate()
	o := e.order("2", "absorb")
	e.stockIn(e.rawV, "10", "10", 1)
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("2")}}})
	e.must(err)
	in := domain.QualityInput{RequestKey: "raw", TemplateID: template.ID, TargetType: "material", TargetID: issue.ID, Measurements: []domain.QualityMeasurement{{Key: "look", Value: "true"}}, Disposition: "accept"}
	id, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, in)
	e.must(err)
	_, err = e.db.Exec(e.ctx, `UPDATE material_issue_items SET quantity=3 WHERE issue_id=$1`, issue.ID)
	e.must(err)
	if err := e.flow.ApproveQuality(e.ctx, e.tn, e.user, o, id); code(err) != "QUALITY_TARGET_CHANGED" {
		t.Fatal(err)
	}
	if err := e.flow.PostIssue(e.ctx, e.tn, e.user, issue.ID); code(err) != "QUALITY_PENDING" {
		t.Fatal(err)
	}
	options, err := e.flow.QualityTargets(e.ctx, e.tn, o)
	e.must(err)
	if len(options) != 1 || options[0].Type != "material" {
		t.Fatal(options)
	}
}

func TestRoutingRequiredQualitySnapshot(t *testing.T) {
	e := setup(t)
	qc := e.qualityTemplate()
	route, err := e.flow.SaveRouting(e.ctx, e.tn, e.user, nil, domain.Routing{ProductID: e.fgP, Code: "RQC", Name: "مسیر بازرسی", Version: "1", IsActive: true, Steps: []domain.RoutingStep{{Key: "test", Name: "آزمون", QualityTemplateID: &qc.ID}}})
	e.must(err)
	e.must(e.flow.PublishRouting(e.ctx, e.tn, e.user, route.ID))
	o := e.order("2", "absorb")
	_, err = e.db.Exec(e.ctx, `UPDATE production_orders SET status='draft' WHERE id=$1`, o)
	e.must(err)
	e.must(e.flow.AssignRouting(e.ctx, e.tn, e.user, o, &route.ID))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusReleased, ""))
	ops, err := e.flow.ListOperations(e.ctx, e.tn, o)
	e.must(err)
	op := ops[0]
	if op.Step.QualityTemplate == nil || op.Step.QualityTemplate.Version != "1" {
		t.Fatal("QC version not frozen")
	}
	_, err = e.flow.RecordOperation(e.ctx, e.tn, e.user, o, op.ID, domain.OperationInput{RequestKey: "start", Action: "start"})
	e.must(err)
	_, err = e.flow.RecordOperation(e.ctx, e.tn, e.user, o, op.ID, domain.OperationInput{RequestKey: "report", Action: "report", GoodQuantity: dec("2")})
	e.must(err)
	_, err = e.flow.RecordOperation(e.ctx, e.tn, e.user, o, op.ID, domain.OperationInput{RequestKey: "finish", Action: "complete"})
	if code(err) != "QUALITY_REQUIRED" {
		t.Fatal(err)
	}
	in := domain.QualityInput{RequestKey: "operation-qc", TemplateID: qc.ID, TargetType: "operation", TargetID: op.ID, Measurements: []domain.QualityMeasurement{{Key: "look", Value: "true"}}, Disposition: "accept"}
	id, err := e.flow.RecordQuality(e.ctx, e.tn, e.user, o, in)
	e.must(err)
	e.must(e.flow.ApproveQuality(e.ctx, e.tn, e.user, o, id))
	_, err = e.flow.RecordOperation(e.ctx, e.tn, e.user, o, op.ID, domain.OperationInput{RequestKey: "finish", Action: "complete"})
	e.must(err)
	targets, err := e.flow.QualityTargets(e.ctx, e.tn, o)
	e.must(err)
	if len(targets) != 1 || targets[0].TemplateID == nil || *targets[0].TemplateID != qc.ID {
		t.Fatal(targets)
	}
}
