package usecase_test

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"testing"
)

func (e *env) routing() *domain.Routing {
	r, err := e.flow.SaveRouting(e.ctx, e.tn, e.user, nil, domain.Routing{ProductID: e.fgP, Code: "R1", Name: "مسیر مونتاژ", Version: "1", IsActive: true, Steps: []domain.RoutingStep{{Key: "cut", Name: "برش", ConsumptionScope: "operation"}, {Key: "assemble", Name: "مونتاژ", DependsOn: []string{"cut"}, ConsumptionScope: "operation"}}})
	e.must(err)
	e.must(e.flow.PublishRouting(e.ctx, e.tn, e.user, r.ID))
	return r
}
func (e *env) routedOrder() (uuid.UUID, *domain.Routing, []domain.ProductionOperation) {
	r := e.routing()
	id := e.order("4", "absorb")
	_, err := e.db.Exec(e.ctx, `UPDATE production_orders SET status='draft' WHERE id=$1`, id)
	e.must(err)
	e.must(e.flow.AssignRouting(e.ctx, e.tn, e.user, id, &r.ID))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, id, domain.OrderStatusApproved, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, id, domain.OrderStatusReleased, ""))
	ops, err := e.flow.ListOperations(e.ctx, e.tn, id)
	e.must(err)
	if len(ops) != 2 {
		e.t.Fatalf("operations %d", len(ops))
	}
	return id, r, ops
}
func TestRoutingSnapshotAndVersionImmutability(t *testing.T) {
	e := setup(t)
	o, r, ops := e.routedOrder()
	if ops[1].Step.DependsOn[0] != "cut" {
		t.Fatal("dependency lost")
	}
	r.Name = "ویرایش مخرب"
	if _, err := e.flow.SaveRouting(e.ctx, e.tn, e.user, &r.ID, *r); code(err) != "ROUTING_PUBLISHED" {
		t.Fatal(err)
	}
	r.Version = "2"
	r.RevisionOfID = &r.ID
	r.Steps[0].Name = "برش جدید"
	rev, err := e.flow.SaveRouting(e.ctx, e.tn, e.user, nil, *r)
	e.must(err)
	e.must(e.flow.PublishRouting(e.ctx, e.tn, e.user, rev.ID))
	old, err := mfgrepo.NewProductionOrderRepo(e.db).GetByID(e.ctx, e.tn, o)
	e.must(err)
	if old.RoutingSnapshot == nil || old.RoutingSnapshot.Version != "1" || old.RoutingSnapshot.Steps[0].Name != "برش" {
		t.Fatalf("snapshot %+v", old.RoutingSnapshot)
	}
	if err := e.flow.AssignRouting(e.ctx, e.tn, e.user, o, &rev.ID); code(err) != "ORDER_NOT_EDITABLE" {
		t.Fatal(err)
	}
	if _, err := e.flow.GetRouting(e.ctx, uuid.New(), r.ID); code(err) != "ROUTING_NOT_FOUND" {
		t.Fatal(err)
	}
}
func TestOperationDependenciesAndPartialReceipt(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o, _, ops := e.routedOrder()
	event := func(op int, key, action string, good string) error {
		_, err := e.flow.RecordOperation(e.ctx, e.tn, e.user, o, ops[op].ID, domain.OperationInput{RequestKey: key, Action: action, GoodQuantity: dec(good)})
		return err
	}
	if err := event(1, "too-early", "start", "0"); code(err) != "DEPENDENCIES_PENDING" {
		t.Fatal(err)
	}
	e.must(event(0, "s1", "start", "0"))
	e.must(event(0, "c1", "complete", "4"))
	e.must(event(1, "s2", "start", "0"))
	e.issue(o, "4", 2)
	var receipt uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity)VALUES($1,$2,'OP-R1',$3,2)RETURNING id`, e.tn, o, date(3)).Scan(&receipt))
	if err := e.flow.PostReceipt(e.ctx, e.tn, e.user, receipt); code(err) != "OPERATION_OUTPUT_PENDING" {
		t.Fatal(err)
	}
	e.must(event(1, "report-2", "report", "2"))
	e.must(event(1, "report-2", "report", "2"))
	if err := event(1, "report-2", "report", "3"); code(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(err)
	}
	e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, receipt))
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""); code(err) != "OPERATIONS_PENDING" {
		t.Fatal(err)
	}
	e.must(event(1, "last-2", "complete", "2"))
	e.receipt(o, "2", "0", 4)
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusClosed, ""))
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "partial output units", q, "4")
	eq(t, "no duplicate operation cost", value, "40")
	if _, err := e.flow.RecordOperation(e.ctx, uuid.New(), e.user, o, ops[0].ID, domain.OperationInput{RequestKey: "foreign", Action: "start"}); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
}
func TestOperationAndOrderConsumptionShareLedger(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o, _, ops := e.routedOrder()
	create := func(op *uuid.UUID) *domain.MaterialIssue {
		m, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, OperationID: op, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("2"), Unit: "عدد"}}})
		e.must(err)
		return m
	}
	stage := create(&ops[0].ID)
	if err := e.flow.PostIssue(e.ctx, e.tn, e.user, stage.ID); code(err) != "OPERATION_NOT_RUNNING" {
		t.Fatal(err)
	}
	_, err := e.flow.RecordOperation(e.ctx, e.tn, e.user, o, ops[0].ID, domain.OperationInput{RequestKey: "start", Action: "start"})
	e.must(err)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, stage.ID))
	global := create(nil)
	e.must(e.flow.PostIssue(e.ctx, e.tn, e.user, global.ID))
	actual, err := e.flow.NetMaterialActuals(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "one shared consumption quantity", actual[0].Quantity, "4")
	eq(t, "one shared material cost", actual[0].Cost, "40")
	trace, err := e.flow.Trace(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "order WIP", trace.InProcess, "40")
	list, err := mfgrepo.NewMaterialIssueRepo(e.db).ListByOrder(e.ctx, e.tn, o)
	e.must(err)
	found := false
	for _, m := range list {
		if m.ID == stage.ID {
			found = m.OperationID != nil && *m.OperationID == ops[0].ID
		}
	}
	if !found {
		t.Fatal("stage attribution lost")
	}
	foreign := uuid.New()
	_, err = e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, OperationID: &foreign, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("1")}}})
	if code(err) != "INVALID_OPERATION" {
		t.Fatal(err)
	}
}
func TestRoutingResourcesRejectForeignCompany(t *testing.T) {
	e := setup(t)
	foreign := uuid.New()
	_, err := e.flow.SaveResource(e.ctx, e.tn, e.user, domain.ProductionResource{Code: "M1", Name: "ماشین", ResourceType: "machine", WorkCenterID: &foreign, IsActive: true})
	if code(err) != "INVALID_WORK_CENTER" {
		t.Fatal(err)
	}
	c, err := e.flow.SaveWorkCenter(e.ctx, e.tn, e.user, domain.WorkCenter{Code: "WC", Name: "مرکز", DailyMinutes: dec("480"), IsActive: true})
	e.must(err)
	machine, err := e.flow.SaveResource(e.ctx, e.tn, e.user, domain.ProductionResource{Code: "M1", Name: "ماشین", ResourceType: "machine", WorkCenterID: &c.ID, IsActive: true})
	e.must(err)
	_, err = e.flow.SaveRouting(e.ctx, e.tn, e.user, nil, domain.Routing{ProductID: e.fgP, Code: "BAD", Name: "مسیر", Version: "1", IsActive: true, Steps: []domain.RoutingStep{{Key: "a", Name: "مرحله", ResourceID: &machine.ID, WorkCenterID: &foreign}}})
	if code(err) != "RESOURCE_CENTER_MISMATCH" {
		t.Fatal(err)
	}
	if _, err := e.flow.SaveWorkCenter(e.ctx, uuid.New(), e.user, *c); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
}
