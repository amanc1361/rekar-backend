package usecase_test

import (
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"testing"
)

func TestCostBasisDecimalCalculation(t *testing.T) {
	in := domain.AddProductionCostInput{CalculationBasis: "hours", BasisQuantity: dec("1.2345"), UnitRate: dec("100.125")}
	if err := in.NormalizeCostBasis(); err != nil {
		t.Fatal(err)
	}
	eq(t, "decimal wage", in.Amount, "123.60")
	in.Amount = dec("123.61")
	if err := in.NormalizeCostBasis(); err == nil {
		t.Fatal("amount mismatch accepted")
	}
	in.CalculationBasis = "amount"
	if err := in.NormalizeCostBasis(); err == nil {
		t.Fatal("direct amount included hidden rate")
	}
}
func TestCostBasisSavedOnceAndAbsorbedOnce(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("2", "absorb")
	e.issue(o, "2", 2)
	repo := mfgrepo.NewProductionCostRepo(e.db)
	in := &domain.AddProductionCostInput{ProductionOrderID: o, CostType: domain.CostTypeLabor, CalculationBasis: "hours", BasisQuantity: dec("1.25"), UnitRate: dec("40"), WorkLabel: "گروه تعمیر", RequestKey: "hours-1"}
	first, err := repo.Add(e.ctx, e.tn, in)
	e.must(err)
	eq(t, "hour wage amount", first.Amount, "50")
	again, err := repo.Add(e.ctx, e.tn, in)
	e.must(err)
	if again.ID != first.ID {
		t.Fatal("duplicate calculated cost")
	}
	changed := *in
	changed.WorkLabel = "other"
	if _, err := repo.Add(e.ctx, e.tn, &changed); code(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(err)
	}
	rows, err := repo.ListByOrder(e.ctx, e.tn, o)
	e.must(err)
	if len(rows) != 1 || rows[0].CalculationBasis != "hours" || !rows[0].BasisQuantity.Equal(dec("1.25")) {
		t.Fatal(rows)
	}
	e.receipt(o, "1", "0", 3)
	e.receipt(o, "1", "0", 4)
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "calculated cost units", q, "2")
	eq(t, "calculated cost absorbed once", value, "70")
}
