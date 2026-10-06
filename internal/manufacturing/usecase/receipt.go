package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ProductionReceiptUseCase struct {
	flow     *CostFlow
	receipts domain.ProductionReceiptRepository
	orders   domain.ProductionOrderRepository
	issues   domain.MaterialIssueRepository
	costs    ProductionCostReader
	posting  ReceiptPostingEngine
}

// ProductionCostReader — خواندن ردیف‌های سربار/دستمزد سفارش
type ProductionCostReader interface {
	ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionOrderCost, error)
	SumByType(ctx context.Context, tenantID, orderID uuid.UUID) (overhead, labor decimal.Decimal, err error)
}

// ReceiptPostingEngine — interface
type ReceiptPostingEngine interface {
	PostProductionReceipt(ctx context.Context, r *domain.ProductionReceipt, userID uuid.UUID) (*uuid.UUID, error)
	ApplyOverheadLabor(ctx context.Context, tenantID uuid.UUID, orderNo string, entryDate time.Time, sourceRef *uuid.UUID, costs []*domain.ProductionOrderCost, userID uuid.UUID) (*uuid.UUID, error)
}

func NewProductionReceiptUseCase(
	receipts domain.ProductionReceiptRepository,
	orders domain.ProductionOrderRepository,
	issues domain.MaterialIssueRepository,
) *ProductionReceiptUseCase {
	return &ProductionReceiptUseCase{receipts: receipts, orders: orders, issues: issues}
}

// WithCosts — تزریق خواننده‌ی هزینه‌های سربار/دستمزد
// WithCostFlow — مالکیت بها: تخصیص در Production، ثبت رسید در Inventory، جذب دستمزد/سربار و ضایعات با موتور مرکزی
func (uc *ProductionReceiptUseCase) WithCostFlow(f *CostFlow) *ProductionReceiptUseCase {
	uc.flow = f
	return uc
}

func (uc *ProductionReceiptUseCase) WithCosts(costs ProductionCostReader) *ProductionReceiptUseCase {
	uc.costs = costs
	return uc
}

func (uc *ProductionReceiptUseCase) WithPosting(engine ReceiptPostingEngine) *ProductionReceiptUseCase {
	uc.posting = engine
	return uc
}

type CreateReceiptInput struct {
	ProductionOrderID uuid.UUID
	ReceiptNo         string
	ReceiptDate       time.Time
	WarehouseID       *uuid.UUID
	Quantity          decimal.Decimal
	WastedQuantity    decimal.Decimal
	Notes             string
}

func (uc *ProductionReceiptUseCase) Create(ctx context.Context, tenantID uuid.UUID, in CreateReceiptInput) (*domain.ProductionReceipt, error) {
	if in.ProductionOrderID == uuid.Nil {
		return nil, apperror.New("INVALID_ORDER", "سفارش تولید الزامی است", 400)
	}
	if in.Quantity.IsZero() || in.Quantity.IsNegative() {
		return nil, apperror.New("INVALID_QTY", "مقدار تولیدشده باید بزرگ‌تر از صفر باشد", 400)
	}
	if in.WastedQuantity.IsNegative() {
		return nil, apperror.New("INVALID_WASTE", "مقدار ضایعات نمی‌تواند منفی باشد", 400)
	}

	order, err := uc.orders.GetByID(ctx, tenantID, in.ProductionOrderID)
	if err != nil {
		return nil, err
	}
	if order.Status == domain.OrderStatusCompleted || order.Status == domain.OrderStatusCancelled {
		return nil, apperror.New("ORDER_CLOSED",
			"این سفارش بسته شده و نمی‌توان رسید جدید برای آن صادر کرد", 400)
	}

	// شماره رسید
	receiptNo := strings.TrimSpace(in.ReceiptNo)
	if receiptNo == "" {
		receiptNo, err = uc.receipts.NextReceiptNo(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	}

	if in.ReceiptDate.IsZero() {
		in.ReceiptDate = time.Now()
	}

	// ── بهای تمام‌شده‌ی واقعی: مواد + سربار + دستمزد ──────────────────
	postedIssues, err := uc.issues.ListByOrder(ctx, tenantID, order.ID)
	if err != nil {
		return nil, err
	}
	totalMaterialCost := decimal.Zero
	for _, mi := range postedIssues {
		if mi.Status == domain.IssueStatusPosted {
			totalMaterialCost = totalMaterialCost.Add(mi.TotalCost)
		}
	}

	// سربار و دستمزد سفارش (مجموع ردیف‌های ثبت‌شده)
	totalOverhead, totalLabor := decimal.Zero, decimal.Zero
	if uc.costs != nil {
		oh, lab, e := uc.costs.SumByType(ctx, tenantID, order.ID)
		if e != nil {
			return nil, e
		}
		totalOverhead, totalLabor = oh, lab
	}

	// هزینه‌ی کل تبدیل = مواد + سربار + دستمزد
	totalConversionCost := totalMaterialCost.Add(totalOverhead).Add(totalLabor)

	// مبنای تخصیص: تعداد واحدهای این رسید نسبت به کل واحدهایی که از این سفارش
	// دریافت می‌شوند. برای جلوگیری از تخصیص بیش از ۱۰۰٪ وقتی تولید واقعی از
	// برنامه‌ریزی بیشتر می‌شود، مبنا = بیشینه‌ی (برنامه‌ریزی، دریافت‌شده تاکنون + این رسید).
	receiptUnits := in.Quantity.Add(in.WastedQuantity) // کل واحدهای این رسید

	// مجموع واحدهای دریافت‌شده‌ی قبلی (رسیدهای posted)
	priorReceipts, err := uc.receipts.ListByOrder(ctx, tenantID, order.ID)
	if err != nil {
		return nil, err
	}
	receivedSoFar := decimal.Zero
	for _, pr := range priorReceipts {
		if pr.Status == domain.ReceiptStatusPosted {
			receivedSoFar = receivedSoFar.Add(pr.Quantity).Add(pr.WastedQuantity)
		}
	}

	allocBase := order.PlannedQuantity
	totalUnits := receivedSoFar.Add(receiptUnits)
	if totalUnits.GreaterThan(allocBase) {
		// تولید واقعی از برنامه بیشتر شده — مبنا را به واقعی تنظیم کن
		allocBase = totalUnits
	}
	if allocBase.IsZero() || allocBase.IsNegative() {
		allocBase = receiptUnits
	}

	allocatedTotal := decimal.Zero
	if !totalConversionCost.IsZero() && !allocBase.IsZero() {
		allocatedTotal = totalConversionCost.Mul(receiptUnits).Div(allocBase)
	}

	// تفکیک هزینه‌ی سالم و ضایعات
	healthyCost := allocatedTotal
	wastedCost := decimal.Zero
	if order.ScrapMethod == domain.ScrapSeparate && receiptUnits.IsPositive() && in.WastedQuantity.IsPositive() {
		// سهم ضایعات بر اساس نسبت تعداد ضایعات
		wastedCost = allocatedTotal.Mul(in.WastedQuantity).Div(receiptUnits).Round(2)
		healthyCost = allocatedTotal.Sub(wastedCost)
	}
	// در حالت absorb: کل allocatedTotal روی محصول سالم می‌نشیند (healthyCost = allocatedTotal)

	// مالکیت بها: برآورد پیش‌نویس با همان قاعده‌ی ثبت قطعی (مواد خالص پس از برگشت، تخصیص از باقی‌مانده)
	if uc.flow != nil {
		h, wst, err := uc.flow.EstimateReceipt(ctx, tenantID, order.ID, in.Quantity, in.WastedQuantity)
		if err != nil {
			return nil, err
		}
		healthyCost, wastedCost = h, wst
	}
	unitCost := decimal.Zero
	if in.Quantity.IsPositive() {
		unitCost = healthyCost.Div(in.Quantity).Round(4)
	}

	rec := &domain.ProductionReceipt{
		TenantID:          tenantID,
		ProductionOrderID: in.ProductionOrderID,
		ReceiptNo:         receiptNo,
		ReceiptDate:       in.ReceiptDate,
		WarehouseID:       in.WarehouseID,
		Quantity:          in.Quantity,
		WastedQuantity:    in.WastedQuantity,
		UnitCost:          unitCost,
		TotalCost:         healthyCost.Round(2),
		Status:            domain.ReceiptStatusDraft,
		Notes:             in.Notes,
	}

	if err := uc.receipts.Create(ctx, rec); err != nil {
		return nil, err
	}
	return uc.receipts.GetByID(ctx, tenantID, rec.ID)
}

func (uc *ProductionReceiptUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductionReceipt, error) {
	return uc.receipts.GetByID(ctx, tenantID, id)
}

func (uc *ProductionReceiptUseCase) ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionReceipt, error) {
	return uc.receipts.ListByOrder(ctx, tenantID, orderID)
}

func (uc *ProductionReceiptUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.ProductionReceiptListFilter) ([]*domain.ProductionReceipt, int64, error) {
	return uc.receipts.List(ctx, tenantID, filter)
}

func (uc *ProductionReceiptUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.receipts.Delete(ctx, tenantID, id)
}

// Post — ثبت قطعی رسید + به‌روزرسانی پیشرفت سفارش + صدور سند
func (uc *ProductionReceiptUseCase) Post(ctx context.Context, tenantID, userID uuid.UUID, id uuid.UUID) error {
	rec, err := uc.receipts.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if rec.Status != domain.ReceiptStatusDraft {
		return apperror.New("INVALID_STATE", "فقط رسیدهای پیش‌نویس قابل ثبت قطعی‌اند", 400)
	}
	if uc.flow != nil {
		return uc.flow.PostReceipt(ctx, tenantID, userID, id)
	}

	// صدور سند حسابداری (اگر engine ست شده باشد)
	var journalEntryID *uuid.UUID
	if uc.posting != nil {
		// اگر این اولین رسیدِ posted این سفارش است، سربار/دستمزد را یک‌بار به WIP جذب کن
		if uc.costs != nil {
			existing, e := uc.receipts.ListByOrder(ctx, tenantID, rec.ProductionOrderID)
			if e != nil {
				return e
			}
			alreadyPosted := false
			for _, r := range existing {
				if r.ID != rec.ID && r.Status == domain.ReceiptStatusPosted {
					alreadyPosted = true
					break
				}
			}
			if !alreadyPosted {
				costRows, e := uc.costs.ListByOrder(ctx, tenantID, rec.ProductionOrderID)
				if e != nil {
					return e
				}
				if len(costRows) > 0 {
					order, e := uc.orders.GetByID(ctx, tenantID, rec.ProductionOrderID)
					if e != nil {
						return e
					}
					if _, e := uc.posting.ApplyOverheadLabor(
						ctx, tenantID, order.OrderNo, rec.ReceiptDate, &rec.ProductionOrderID, costRows, userID,
					); e != nil {
						return e
					}
				}
			}
		}

		jeID, err := uc.posting.PostProductionReceipt(ctx, rec, userID)
		if err != nil {
			return err
		}
		journalEntryID = jeID
	}

	if err := uc.receipts.UpdateStatus(ctx, tenantID, id, domain.ReceiptStatusPosted, journalEntryID); err != nil {
		return err
	}

	// به‌روزرسانی پیشرفت سفارش: مجموع تولید و ضایعات
	receipts, err := uc.receipts.ListByOrder(ctx, tenantID, rec.ProductionOrderID)
	if err != nil {
		return err
	}
	totalProduced := decimal.Zero
	totalWasted := decimal.Zero
	totalCost := decimal.Zero
	for _, r := range receipts {
		if r.Status == domain.ReceiptStatusPosted {
			totalProduced = totalProduced.Add(r.Quantity)
			totalWasted = totalWasted.Add(r.WastedQuantity)
			totalCost = totalCost.Add(r.TotalCost)
		}
	}
	unitCost := decimal.Zero
	if !totalProduced.IsZero() {
		unitCost = totalCost.Div(totalProduced).Round(4)
	}

	// ابتدا پیشرفت (تعداد تولید/ضایعات) را به‌روز کن
	_ = uc.orders.UpdateProgress(ctx, tenantID, rec.ProductionOrderID,
		totalProduced.String(), totalWasted.String(), totalCost.String(), unitCost.String())

	// سپس تفکیک دقیق بهای تمام‌شده را بنویس (مواد جدا از سربار/دستمزد).
	// این بعد از UpdateProgress اجرا می‌شود تا total_material_cost درست بماند.
	if ext, ok := uc.orders.(interface {
		UpdateCosting(ctx context.Context, tenantID, id uuid.UUID, materialCost, overheadCost, laborCost, totalCost, unitCost string) error
	}); ok && uc.costs != nil {
		oh, lab, _ := uc.costs.SumByType(ctx, tenantID, rec.ProductionOrderID)
		materialPortion := totalCost.Sub(oh).Sub(lab)
		if materialPortion.IsNegative() {
			materialPortion = decimal.Zero
		}
		_ = ext.UpdateCosting(ctx, tenantID, rec.ProductionOrderID,
			materialPortion.String(), oh.String(), lab.String(), totalCost.String(), unitCost.String())
	}

	return nil
}

func (uc *ProductionReceiptUseCase) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	rec, err := uc.receipts.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if rec.Status == domain.ReceiptStatusCancelled {
		return nil
	}
	if uc.flow != nil && rec.Status == domain.ReceiptStatusPosted {
		if rec.IsLegacy {
			return apperror.New("LEGACY_DOCUMENT", "این رسید پیش از قواعد جدید بهای تمام‌شده ثبت شده (بدون سند انبار)؛ ابطال آن از این مسیر ممکن نیست", 400)
		}
		return uc.flow.CancelReceipt(ctx, tenantID, userID, id)
	}
	return uc.receipts.UpdateStatus(ctx, tenantID, id, domain.ReceiptStatusCancelled, nil)
}
