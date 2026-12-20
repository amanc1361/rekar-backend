package usecase

import (
	"context"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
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
	OrderOutputID *uuid.UUID
	OutputKind    string
	DefectType    string
	DefectReason  string

	VariantID            *uuid.UUID
	BatchNumber          string
	Serials              []string
	ProductionDate       *time.Time
	ExpirationDate       *time.Time
	OverproductionReason string
	ProductionOrderID    uuid.UUID
	ReceiptNo            string
	ReceiptDate          time.Time
	WarehouseID          *uuid.UUID
	Quantity             decimal.Decimal
	WastedQuantity       decimal.Decimal
	Notes                string
}

func (uc *ProductionReceiptUseCase) Create(ctx context.Context, tenantID uuid.UUID, in CreateReceiptInput) (*domain.ProductionReceipt, error) {
	if in.OutputKind == "" {
		in.OutputKind = "healthy"
	}
	if in.OutputKind != "healthy" && in.OutputKind != "defective" {
		return nil, apperror.New("INVALID_OUTPUT_KIND", "نوع خروجی معتبر نیست", 400)
	}
	in.DefectReason = strings.TrimSpace(in.DefectReason)
	if in.OutputKind == "defective" {
		if !contextkey.IsOwner(ctx) && !contextkey.HasPermission(ctx, "prd:defect:record") {
			return nil, apperror.New("DEFECT_PERMISSION_REQUIRED", "ثبت معیوب به مجوز جدا نیاز دارد", 403)
		}
		if (in.DefectType != "reworkable" && in.DefectType != "irreparable") || in.DefectReason == "" || len(in.DefectReason) > 4000 || in.WarehouseID == nil {
			return nil, apperror.New("INVALID_DEFECT_DETAILS", "نوع معیوب، علت و انبار مقصد را مشخص کنید", 400)
		}
	} else if in.DefectType != "" || in.DefectReason != "" {
		return nil, apperror.New("INVALID_DEFECT_DETAILS", "جزئیات معیوب برای خروجی سالم پذیرفته نیست", 400)
	}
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
	if order.Status == domain.OrderStatusCompleted || order.Status == domain.OrderStatusCancelled || order.Status == domain.OrderStatusClosed {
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
		h, wst, err := uc.flow.EstimateReceipt(ctx, tenantID, order.ID, in.Quantity, in.WastedQuantity, in.OrderOutputID)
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
		OrderOutputID: in.OrderOutputID,
		OutputKind:    in.OutputKind, DefectType: in.DefectType, DefectReason: in.DefectReason,
		VariantID: in.VariantID, BatchNumber: strings.TrimSpace(in.BatchNumber), Serials: in.Serials, ProductionDate: in.ProductionDate, ExpirationDate: in.ExpirationDate,
		OverproductionReason: strings.TrimSpace(in.OverproductionReason),
		TenantID:             tenantID,
		ProductionOrderID:    in.ProductionOrderID,
		ReceiptNo:            receiptNo,
		ReceiptDate:          in.ReceiptDate,
		WarehouseID:          in.WarehouseID,
		Quantity:             in.Quantity,
		WastedQuantity:       in.WastedQuantity,
		UnitCost:             unitCost,
		TotalCost:            healthyCost.Round(2),
		Status:               domain.ReceiptStatusDraft,
		Notes:                in.Notes,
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
func (uc *ProductionReceiptUseCase) Post(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	if uc.flow == nil {
		return apperror.New("COST_FLOW_UNAVAILABLE", "سرویس یکپارچه انبار و حسابداری در دسترس نیست", 503)
	}
	return uc.flow.PostReceipt(ctx, tenantID, userID, id)
}

func (uc *ProductionReceiptUseCase) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	rec, err := uc.receipts.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if rec.Status == domain.ReceiptStatusCancelled {
		return nil
	}
	if uc.flow == nil && rec.Status == domain.ReceiptStatusPosted {
		return apperror.New("COST_FLOW_UNAVAILABLE", "سرویس یکپارچه انبار و حسابداری در دسترس نیست", 503)
	}
	if uc.flow != nil && rec.Status == domain.ReceiptStatusPosted {
		if rec.IsLegacy {
			return apperror.New("LEGACY_DOCUMENT", "این رسید پیش از قواعد جدید بهای تمام‌شده ثبت شده (بدون سند انبار)؛ ابطال آن از این مسیر ممکن نیست", 400)
		}
		return uc.flow.CancelReceipt(ctx, tenantID, userID, id)
	}
	return uc.receipts.UpdateStatus(ctx, tenantID, id, domain.ReceiptStatusCancelled, nil)
}
