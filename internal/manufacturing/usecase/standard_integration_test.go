package usecase_test

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"testing"
)

func (e *env) standardOrder() (uuid.UUID, uuid.UUID) {
	repo := mfgrepo.NewBOMRepo(e.db)
	b, err := usecase.NewBOMUseCase(repo).Create(e.ctx, e.tn, domain.CreateBOMInput{ProductID: e.fgP, Code: "STD-BOM", Name: "ساخت استاندارد", OutputQuantity: dec("1"), OutputUnit: "عدد", IsActive: true, Items: []domain.CreateBOMItemInput{{ComponentProductID: e.rawP, Quantity: dec("1"), Unit: "عدد", UnitID: &e.unit}}})
	e.must(err)
	e.must(e.flow.PublishBOM(e.ctx, e.tn, e.user, b.ID))
	order, err := usecase.NewProductionOrderUseCase(mfgrepo.NewProductionOrderRepo(e.db), repo).Create(e.ctx, e.tn, domain.CreateProductionOrderInput{ProductID: e.fgP, BOMID: b.ID, PlannedQuantity: dec("4"), SourceWarehouseID: &e.wRaw, DestinationWarehouseID: &e.wFG, FiscalYearID: &e.fy})
	e.must(err)
	return order.ID, b.ID
}
func TestStandardSnapshotDoesNotRevalueActualStock(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o, bom := e.standardOrder()
	in := domain.StandardCost{ProductID: e.fgP, BOMID: bom, Code: "STD", Name: "استاندارد ساخت", Version: "1", MaterialPerUnit: dec("12"), LaborPerUnit: dec("3"), OverheadPerUnit: dec("5"), ValidFrom: "2026-01-01"}
	first, err := e.flow.CreateStandard(e.ctx, e.tn, e.user, in)
	e.must(err)
	e.must(e.flow.PublishStandard(e.ctx, e.tn, e.user, first.ID))
	e.must(e.flow.PublishStandard(e.ctx, e.tn, e.user, first.ID))
	e.must(e.flow.AssignStandard(e.ctx, e.tn, e.user, o, &first.ID))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""))
	e.must(e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusReleased, ""))
	in.Version = "2"
	in.MaterialPerUnit = dec("100")
	newer, err := e.flow.CreateStandard(e.ctx, e.tn, e.user, in)
	e.must(err)
	e.must(e.flow.PublishStandard(e.ctx, e.tn, e.user, newer.ID))
	if err := e.flow.AssignStandard(e.ctx, e.tn, e.user, o, &newer.ID); code(err) != "ORDER_NOT_EDITABLE" {
		t.Fatal(err)
	}
	e.issue(o, "4", 2)
	e.cost(o, "labor", "4")
	e.receipt(o, "2", "0", 3)
	comparison, err := e.flow.CompareStandard(e.ctx, e.tn, o)
	e.must(err)
	if !comparison.Frozen || comparison.Standard.Version != "1" {
		t.Fatal(comparison)
	}
	eq(t, "standard total budget", comparison.Budget, "80")
	eq(t, "standard completed", comparison.StandardCompleted, "40")
	eq(t, "actual accumulated", comparison.ActualTotal, "44")
	eq(t, "actual allocated", comparison.Allocated, "22")
	eq(t, "completed variance excludes WIP", comparison.CompletedVariance, "-18")
	eq(t, "actual WIP", comparison.InProcess, "22")
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "standard output qty", q, "2")
	eq(t, "standard never reprices inventory", value, "22")
	if _, err := e.flow.CompareStandard(e.ctx, uuid.New(), o); code(err) != "NOT_FOUND" {
		t.Fatal(err)
	}
	if _, err := e.flow.CreateStandard(e.ctx, uuid.New(), e.user, in); code(err) != "INVALID_STANDARD_BOM" {
		t.Fatal(err)
	}
	if _, err := e.flow.CreateStandard(e.ctx, e.tn, e.user, in); code(err) != "STANDARD_VERSION_EXISTS" {
		t.Fatal(err)
	}
}
func TestExpiredStandardRollsBackOrderApproval(t *testing.T) {
	e := setup(t)
	o, bom := e.standardOrder()
	end := "2020-12-31"
	standard, err := e.flow.CreateStandard(e.ctx, e.tn, e.user, domain.StandardCost{ProductID: e.fgP, BOMID: bom, Code: "OLD", Name: "نسخه قدیمی", Version: "1", ValidFrom: "2020-01-01", ValidTo: &end, MaterialPerUnit: dec("10")})
	e.must(err)
	e.must(e.flow.PublishStandard(e.ctx, e.tn, e.user, standard.ID))
	e.must(e.flow.AssignStandard(e.ctx, e.tn, e.user, o, &standard.ID))
	if err := e.flow.TransitionOrder(e.ctx, e.tn, e.user, o, domain.OrderStatusApproved, ""); code(err) != "STANDARD_EXPIRED" {
		t.Fatal(err)
	}
	var status string
	var frozen bool
	e.must(e.db.QueryRow(e.ctx, `SELECT status,bom_snapshot IS NOT NULL OR standard_cost_snapshot IS NOT NULL FROM production_orders WHERE id=$1`, o).Scan(&status, &frozen))
	if status != "draft" || frozen {
		t.Fatal("partial approval", status, frozen)
	}
}
func TestStandardAmountsAndDates(t *testing.T) {
	valid := domain.StandardCost{Code: "S", Name: "S", Version: "1", ValidFrom: "2026-01-01", MaterialPerUnit: dec("1.2345")}
	if err := usecase.ValidateStandardCost(valid); err != nil {
		t.Fatal(err)
	}
	valid.MaterialPerUnit = dec("-1")
	if err := usecase.ValidateStandardCost(valid); err == nil {
		t.Fatal("negative standard accepted")
	}
	valid.MaterialPerUnit = dec("1.23456")
	if err := usecase.ValidateStandardCost(valid); err == nil {
		t.Fatal("precision accepted")
	}
}
