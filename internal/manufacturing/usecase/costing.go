package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CostingUseCase — مدیریت هزینه‌های سربار/دستمزد سفارش و تنظیمات تولید
type CostingUseCase struct {
	costs    ProductionCostRepo
	settings ManufacturingSettingsRepo
	orders   domain.ProductionOrderRepository
	issues   domain.MaterialIssueRepository
}

type ProductionCostRepo interface {
	Add(ctx context.Context, tenantID uuid.UUID, in *domain.AddProductionCostInput) (*domain.ProductionOrderCost, error)
	ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionOrderCost, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	SumByType(ctx context.Context, tenantID, orderID uuid.UUID) (overhead, labor decimal.Decimal, err error)
}

type ManufacturingSettingsRepo interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*domain.ManufacturingSettings, error)
	Upsert(ctx context.Context, s *domain.ManufacturingSettings) error
}

func NewCostingUseCase(
	costs ProductionCostRepo,
	settings ManufacturingSettingsRepo,
	orders domain.ProductionOrderRepository,
	issues domain.MaterialIssueRepository,
) *CostingUseCase {
	return &CostingUseCase{costs: costs, settings: settings, orders: orders, issues: issues}
}

// ── Cost rows ─────────────────────────────────────────────────────

func (uc *CostingUseCase) AddCost(ctx context.Context, tenantID uuid.UUID, in *domain.AddProductionCostInput) (*domain.ProductionOrderCost, error) {
	if err := in.NormalizeCostBasis(); err != nil {
		return nil, apperror.New("INVALID_COST_BASIS", err.Error(), 400)
	}
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ باید بزرگ‌تر از صفر باشد", 400)
	}
	if in.CostType != domain.CostTypeOverhead && in.CostType != domain.CostTypeLabor {
		return nil, apperror.New("INVALID_COST_TYPE", "نوع هزینه نامعتبر است", 400)
	}
	// فقط روی سفارش‌های باز (نه تکمیل/لغو)
	order, err := uc.orders.GetByID(ctx, tenantID, in.ProductionOrderID)
	if err != nil {
		return nil, err
	}
	if order.Status == domain.OrderStatusClosed || order.Status == domain.OrderStatusCancelled {
		return nil, apperror.New("ORDER_CLOSED", "این سفارش بسته است و هزینه‌ی جدید نمی‌پذیرد", 400)
	}
	return uc.costs.Add(ctx, tenantID, in)
}

func (uc *CostingUseCase) ListCosts(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionOrderCost, error) {
	return uc.costs.ListByOrder(ctx, tenantID, orderID)
}

func (uc *CostingUseCase) DeleteCost(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.costs.Delete(ctx, tenantID, id)
}

// ApplyDefaultRates — نرخ‌های پیش‌فرض سربار/دستمزد را به سفارش اعمال می‌کند.
// سربار = درصد از هزینه‌ی مواد مصرف‌شده؛ دستمزد = نرخ هر واحد × تعداد برنامه‌ریزی‌شده.
func (uc *CostingUseCase) ApplyDefaultRates(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionOrderCost, error) {
	s, err := uc.settings.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	order, err := uc.orders.GetByID(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	if order.Status == domain.OrderStatusClosed || order.Status == domain.OrderStatusCancelled {
		return nil, apperror.New("ORDER_CLOSED", "این سفارش بسته است", 400)
	}

	// هزینه‌ی مواد مصرف‌شده (حواله‌های posted)
	issues, err := uc.issues.ListByOrder(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	materialCost := decimal.Zero
	for _, mi := range issues {
		if mi.Status == domain.IssueStatusPosted {
			materialCost = materialCost.Add(mi.TotalCost)
		}
	}

	var added []*domain.ProductionOrderCost

	// سربار: درصدی از هزینه‌ی مواد
	if s.DefaultOverheadPercent.IsPositive() && materialCost.IsPositive() {
		ohAmount := materialCost.Mul(s.DefaultOverheadPercent).Div(decimal.NewFromInt(100)).Round(2)
		if ohAmount.IsPositive() {
			c, err := uc.costs.Add(ctx, tenantID, &domain.AddProductionCostInput{
				ProductionOrderID: orderID,
				CostType:          domain.CostTypeOverhead,
				RequestKey:        "default-overhead",
				Description:       "سربار پیش‌فرض (" + s.DefaultOverheadPercent.String() + "٪ مواد)",
				Amount:            ohAmount,
				SourceAccountID:   s.OverheadAccountID,
			})
			if err != nil {
				return nil, err
			}
			added = append(added, c)
		}
	}

	// دستمزد: نرخ هر واحد × تعداد برنامه‌ریزی‌شده
	if s.DefaultLaborPerUnit.IsPositive() && order.PlannedQuantity.IsPositive() {
		laborAmount := s.DefaultLaborPerUnit.Mul(order.PlannedQuantity).Round(2)
		if laborAmount.IsPositive() {
			c, err := uc.costs.Add(ctx, tenantID, &domain.AddProductionCostInput{
				ProductionOrderID: orderID,
				CostType:          domain.CostTypeLabor,
				RequestKey:        "default-labor",
				Description:       "دستمزد پیش‌فرض (" + s.DefaultLaborPerUnit.String() + " هر واحد)",
				Amount:            laborAmount,
				SourceAccountID:   s.LaborAccountID,
			})
			if err != nil {
				return nil, err
			}
			added = append(added, c)
		}
	}

	return added, nil
}

// ── Settings ──────────────────────────────────────────────────────

func (uc *CostingUseCase) GetSettings(ctx context.Context, tenantID uuid.UUID) (*domain.ManufacturingSettings, error) {
	return uc.settings.Get(ctx, tenantID)
}

func (uc *CostingUseCase) UpdateSettings(ctx context.Context, s *domain.ManufacturingSettings) error {
	if s.DefaultOverheadPercent.IsNegative() || s.DefaultLaborPerUnit.IsNegative() {
		return apperror.New("INVALID_RATE", "نرخ‌ها نمی‌توانند منفی باشند", 400)
	}
	return uc.settings.Upsert(ctx, s)
}
