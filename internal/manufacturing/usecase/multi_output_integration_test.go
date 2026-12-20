package usecase_test

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"testing"
)

func TestMultiOutputsConserveActualValueWithByproductCredit(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("2", "absorb")
	_, err := e.db.Exec(e.ctx, `UPDATE production_orders SET status='draft'WHERE id=$1`, o)
	e.must(err)
	jointP, jointV := e.product("JOINT", "محصول مشترک")
	_, byV := e.product("BY", "محصول فرعی")
	e.must(e.flow.SaveOutputPlan(e.ctx, e.tn, e.user, o, usecase.OutputPlan{Method: "weighted", Rows: []usecase.OrderOutput{{VariantID: e.fgV, Role: "main", Planned: dec("2"), Weight: dec("1")}, {VariantID: jointV, Role: "joint", Planned: dec("4"), Weight: dec("0.5")}, {VariantID: byV, Role: "byproduct", Planned: dec("1"), Credit: dec("10")}}}))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusReleased, ""))
	e.issue(o, "10", 2)
	plan, err := e.flow.OutputPlan(e.ctx, e.tn, o)
	e.must(err)
	ids := map[string]uuid.UUID{}
	for _, r := range plan.Rows {
		ids[r.Role] = r.ID
	}
	receipt := func(role, qty string) {
		id := ids[role]
		r, err := e.receiptUC().Create(e.ctx, e.tn, usecase.CreateReceiptInput{ProductionOrderID: o, OrderOutputID: &id, Quantity: dec(qty), ReceiptDate: date(3)})
		e.must(err)
		e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID))
		e.must(e.flow.PostReceipt(e.ctx, e.tn, e.user, r.ID))
		if r.OrderOutputID == nil {
			t.Fatal("missing output reference")
		}
	}
	receipt("main", "1")
	receipt("joint", "4")
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""); code(err) != "OUTPUTS_PENDING" {
		t.Fatal(err)
	}
	receipt("byproduct", "1")
	receipt("main", "1")
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusCompleted, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusClosed, ""))
	q, v := e.stock(e.fgV, e.wFG)
	eq(t, "main qty", q, "2")
	eq(t, "main cost", v, "45")
	q, v = e.stock(jointV, e.wFG)
	eq(t, "joint qty", q, "4")
	eq(t, "joint cost", v, "45")
	q, v = e.stock(byV, e.wFG)
	eq(t, "byproduct qty", q, "1")
	eq(t, "byproduct credit", v, "10")
	order, err := mfgrepo.NewProductionOrderRepo(e.db).GetByID(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "primary progress only", order.ProducedQuantity, "2")
	eq(t, "primary unit cost", order.UnitCost, "22.5")
	receipts, err := mfgrepo.NewProductionReceiptRepo(e.db).ListByOrder(e.ctx, e.tn, o)
	e.must(err)
	found := false
	for _, r := range receipts {
		if r.VariantID != nil && *r.VariantID == jointV {
			found = true
			if r.ProductName != "محصول مشترک" || len(r.AllocationSnapshot) == 0 {
				t.Fatal(r.ProductName, string(r.AllocationSnapshot))
			}
		}
	}
	if !found {
		t.Fatal(jointP)
	}
	if _, err := e.flow.OutputPlan(e.ctx, uuid.New(), o); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
}
func TestOutputAllocationMethods(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	for _, method := range []string{"quantity", "sales_value", "nrv", "weighted", "direct"} {
		t.Run(method, func(t *testing.T) {
			rows := []usecase.OrderOutput{{ID: a, Role: "main", Planned: dec("2"), Weight: dec("1"), SalesValue: dec("10"), FinishingCost: dec("2"), DirectAmount: dec("40")}, {ID: b, Role: "joint", Planned: dec("3"), Weight: dec("1"), SalesValue: dec("10"), FinishingCost: dec("2"), DirectAmount: dec("60")}}
			value, err := usecase.AllocateOutput(dec("100"), method, rows, a, dec("2"))
			if err != nil {
				t.Fatal(err)
			}
			eq(t, "allocation", value, "40")
		})
	}
}
