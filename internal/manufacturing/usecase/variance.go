package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
)

// VarianceUseCase — تحلیل انحراف برنامه‌ریزی از واقعی برای سفارش تولید
type VarianceUseCase struct {
	flow   *CostFlow
	orders domain.ProductionOrderRepository
	boms   domain.BOMRepository
	issues domain.MaterialIssueRepository
	costs  ProductionCostReader
}

func NewVarianceUseCase(
	orders domain.ProductionOrderRepository,
	boms domain.BOMRepository,
	issues domain.MaterialIssueRepository,
	costs ProductionCostReader,
) *VarianceUseCase {
	return &VarianceUseCase{orders: orders, boms: boms, issues: issues, costs: costs}
}

func (uc *VarianceUseCase) WithCostFlow(f *CostFlow) *VarianceUseCase { uc.flow = f; return uc }

// Analyze — انحراف یک سفارش را محاسبه می‌کند:
//   - انحراف مقدار تولید (planned vs produced)
//   - انحراف مواد به‌تفکیک (استاندارد BOM × برنامه vs مصرف واقعی)
//   - جمع‌بندی هزینه (مواد استاندارد/واقعی + سربار + دستمزد)
func (uc *VarianceUseCase) Analyze(
	ctx context.Context, tenantID, orderID uuid.UUID,
) (*domain.ProductionVariance, error) {
	order, err := uc.orders.GetByID(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}

	// فرمول استاندارد سفارش
	bom := order.BOMSnapshot
	if bom == nil {
		bom, err = uc.boms.GetByID(ctx, tenantID, order.BOMID)
		if err != nil {
			return nil, err
		}
	}

	// ضریب استاندارد = مقدار مبنا / مقدار خروجی فرمول
	//
	// مبنا «تولید واقعی» است نه «برنامه‌ریزی‌شده»: اگر برنامه ۱۰۰ بود و ۵۰ تولید شد،
	// انتظار مصرف مواد هم نصف است. با مبنای برنامه، همه‌ی مواد مصرف‌نشده به‌عنوان
	// «صرفه‌جویی» نشان داده می‌شد که گمراه‌کننده است. این تفکیک، انحراف مقدارِ تولید
	// (که در QuantityVariance دیده می‌شود) را از انحراف کاراییِ مصرف جدا می‌کند.
	// تا وقتی تولیدی ثبت نشده، مبنا همان برنامه می‌ماند تا گزارش خالی نباشد.
	outputQty := bom.OutputQuantity
	if outputQty.IsZero() || outputQty.IsNegative() {
		outputQty = decimal.NewFromInt(1)
	}
	basisQty := order.ProducedQuantity
	if !basisQty.IsPositive() {
		basisQty = order.PlannedQuantity
	}
	stdFactor := basisQty.Div(outputQty)

	// مقدار استاندارد هر ماده (با احتساب ضایعات BOM)
	type stdEntry struct {
		qty  decimal.Decimal
		unit string
		code string
		name string
	}
	stdByProduct := map[uuid.UUID]*stdEntry{}
	for _, it := range bom.Items {
		wastageFactor := decimal.NewFromInt(1).Add(it.WastagePercent.Div(decimal.NewFromInt(100)))
		factor := it.Factor
		if !factor.IsPositive() {
			factor = decimal.NewFromInt(1)
		}
		stdQty := it.Quantity.Mul(factor).Mul(stdFactor).Mul(wastageFactor)
		unit := it.BaseUnit
		if unit == "" {
			unit = it.Unit
		}
		if e, ok := stdByProduct[it.ComponentProductID]; ok {
			e.qty = e.qty.Add(stdQty)
		} else {
			stdByProduct[it.ComponentProductID] = &stdEntry{
				qty: stdQty, unit: unit, code: it.ComponentCode, name: it.ComponentName,
			}
		}
	}

	// مصرف واقعی از حواله‌های posted
	type actEntry struct {
		qty  decimal.Decimal
		cost decimal.Decimal
		unit string
		code string
		name string
	}
	actByProduct := map[uuid.UUID]*actEntry{}
	if uc.flow != nil {
		actuals, err := uc.flow.NetMaterialActuals(ctx, tenantID, orderID)
		if err != nil {
			return nil, err
		}
		for _, a := range actuals {
			actByProduct[a.ProductID] = &actEntry{qty: a.Quantity, cost: a.Cost, unit: a.Unit, code: a.Code, name: a.Name}
		}
	} else {
		issueList, err := uc.issues.ListByOrder(ctx, tenantID, orderID)
		if err != nil {
			return nil, err
		}
		for _, mi := range issueList {
			if mi.Status != domain.IssueStatusPosted {
				continue
			}
			full, err := uc.issues.GetByID(ctx, tenantID, mi.ID)
			if err != nil {
				return nil, err
			}
			for _, item := range full.Items {
				if e, ok := actByProduct[item.ProductID]; ok {
					e.qty = e.qty.Add(item.Quantity)
					e.cost = e.cost.Add(item.TotalCost)
				} else {
					actByProduct[item.ProductID] = &actEntry{
						qty: item.Quantity, cost: item.TotalCost,
						unit: item.Unit, code: item.ProductCode, name: item.ProductName,
					}
				}
			}
		}

	}

	// ادغام: همه‌ی محصولاتی که یا استاندارد یا واقعی دارند
	seen := map[uuid.UUID]bool{}
	rows := make([]*domain.MaterialVarianceRow, 0)
	totalStdCost := decimal.Zero
	totalActCost := decimal.Zero

	build := func(pid uuid.UUID) {
		if seen[pid] {
			return
		}
		seen[pid] = true
		std := stdByProduct[pid]
		act := actByProduct[pid]

		row := &domain.MaterialVarianceRow{ProductID: pid}
		stdQty, actQty := decimal.Zero, decimal.Zero
		actCost := decimal.Zero

		if std != nil {
			stdQty = std.qty
			row.ProductCode, row.ProductName, row.Unit = std.code, std.name, std.unit
		}
		if act != nil {
			actQty = act.qty
			actCost = act.cost
			row.ProductCode, row.ProductName, row.Unit = act.code, act.name, act.unit
		}

		// نرخ واقعی هر واحد (برای محاسبه‌ی بهای استاندارد در همان نرخ)
		actRate := decimal.Zero
		if actQty.IsPositive() {
			actRate = actCost.Div(actQty)
		}
		stdCost := stdQty.Mul(actRate).Round(2)

		row.StandardQty = stdQty.Round(4)
		row.ActualQty = actQty.Round(4)
		row.QtyVariance = actQty.Sub(stdQty).Round(4)
		row.StandardCost = stdCost
		row.ActualCost = actCost.Round(2)
		row.CostVariance = actCost.Sub(stdCost).Round(2)

		totalStdCost = totalStdCost.Add(stdCost)
		totalActCost = totalActCost.Add(actCost)
		rows = append(rows, row)
	}

	for pid := range stdByProduct {
		build(pid)
	}
	for pid := range actByProduct {
		build(pid)
	}

	// سربار و دستمزد
	overhead, labor := decimal.Zero, decimal.Zero
	if uc.costs != nil {
		oh, lab, err := uc.costs.SumByType(ctx, tenantID, orderID)
		if err == nil {
			overhead, labor = oh, lab
		}
	}

	return &domain.ProductionVariance{
		OrderID:              order.ID,
		OrderNo:              order.OrderNo,
		ProductName:          order.ProductName,
		Status:               string(order.Status),
		PlannedQuantity:      order.PlannedQuantity,
		ProducedQuantity:     order.ProducedQuantity,
		WastedQuantity:       order.WastedQuantity,
		QuantityVariance:     order.ProducedQuantity.Sub(order.PlannedQuantity),
		Materials:            rows,
		StandardMaterialCost: totalStdCost.Round(2),
		ActualMaterialCost:   totalActCost.Round(2),
		MaterialCostVariance: totalActCost.Sub(totalStdCost).Round(2),
		OverheadCost:         overhead,
		LaborCost:            labor,
		TotalActualCost:      totalActCost.Add(overhead).Add(labor).Round(2),
	}, nil
}
