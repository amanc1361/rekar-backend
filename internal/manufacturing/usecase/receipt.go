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
	receipts domain.ProductionReceiptRepository
	orders   domain.ProductionOrderRepository
	issues   domain.MaterialIssueRepository
	posting  ReceiptPostingEngine
}

// ReceiptPostingEngine — interface
type ReceiptPostingEngine interface {
	PostProductionReceipt(ctx context.Context, r *domain.ProductionReceipt, userID uuid.UUID) (*uuid.UUID, error)
}

func NewProductionReceiptUseCase(
	receipts domain.ProductionReceiptRepository,
	orders domain.ProductionOrderRepository,
	issues domain.MaterialIssueRepository,
) *ProductionReceiptUseCase {
	return &ProductionReceiptUseCase{receipts: receipts, orders: orders, issues: issues}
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

	// محاسبه‌ی unit cost: مجموع هزینه‌ی حواله‌های posted تقسیم بر تعداد تولیدشده
	// نکته: در Session C با cost rollup دقیق جایگزین می‌شود. الان تخمینی است.
	postedIssues, err := uc.issues.ListByOrder(ctx, tenantID, order.ID)
	if err != nil {
		return nil, err
	}
	totalIssueCost := decimal.Zero
	for _, mi := range postedIssues {
		if mi.Status == domain.IssueStatusPosted {
			totalIssueCost = totalIssueCost.Add(mi.TotalCost)
		}
	}

	// تخصیص نسبتی از هزینه‌ی کل به این رسید
	// نسبت = quantity این رسید / (planned_qty یا مجموع تولید تا کنون + این)
	allocBase := order.PlannedQuantity
	if allocBase.IsZero() || allocBase.IsNegative() {
		allocBase = in.Quantity
	}
	allocatedCost := decimal.Zero
	unitCost := decimal.Zero
	if !totalIssueCost.IsZero() && !allocBase.IsZero() {
		allocatedCost = totalIssueCost.Mul(in.Quantity).Div(allocBase)
		if !in.Quantity.IsZero() {
			unitCost = allocatedCost.Div(in.Quantity).Round(4)
		}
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
		TotalCost:         allocatedCost.Round(2),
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

	// صدور سند حسابداری (اگر engine ست شده باشد)
	var journalEntryID *uuid.UUID
	if uc.posting != nil {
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
	_ = uc.orders.UpdateProgress(ctx, tenantID, rec.ProductionOrderID,
		totalProduced.String(), totalWasted.String(), totalCost.String(), unitCost.String())

	return nil
}

func (uc *ProductionReceiptUseCase) Cancel(ctx context.Context, tenantID, id uuid.UUID) error {
	rec, err := uc.receipts.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if rec.Status == domain.ReceiptStatusCancelled {
		return nil
	}
	return uc.receipts.UpdateStatus(ctx, tenantID, id, domain.ReceiptStatusCancelled, nil)
}
