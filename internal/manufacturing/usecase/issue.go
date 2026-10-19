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

type MaterialIssueUseCase struct {
	flow    *CostFlow // مالکیت بها (Inventory/موتور مرکزی)؛ اگر ست باشد مسیر قطعی همین است
	issues  domain.MaterialIssueRepository
	orders  domain.ProductionOrderRepository
	boms    domain.BOMRepository
	posting IssuePostingEngine // optional — اگر nil باشد، حسابداری اعمال نمی‌شود
}

// IssuePostingEngine — interface برای جلوگیری از circular import
type IssuePostingEngine interface {
	PostMaterialIssue(ctx context.Context, m *domain.MaterialIssue, userID uuid.UUID) (*uuid.UUID, error)
}

func NewMaterialIssueUseCase(
	issues domain.MaterialIssueRepository,
	orders domain.ProductionOrderRepository,
	boms domain.BOMRepository,
) *MaterialIssueUseCase {
	return &MaterialIssueUseCase{issues: issues, orders: orders, boms: boms}
}

// WithPosting — ست کردن موتور حسابداری (optional)
// WithCostFlow — مالکیت بها: ثبت/ابطال حواله از مسیر Inventory (بهای واقعی) و موتور مرکزی
func (uc *MaterialIssueUseCase) WithCostFlow(f *CostFlow) *MaterialIssueUseCase {
	uc.flow = f
	return uc
}

func (uc *MaterialIssueUseCase) WithPosting(engine IssuePostingEngine) *MaterialIssueUseCase {
	uc.posting = engine
	return uc
}

type CreateIssueItemInput struct {
	ProductID uuid.UUID
	Quantity  decimal.Decimal
	Unit      string
	UnitID    *uuid.UUID
	UnitCost  decimal.Decimal
	SortOrder int
	Notes     string
}

type CreateIssueInput struct {
	ProductionOrderID uuid.UUID
	IssueNo           string
	IssueDate         time.Time
	WarehouseID       *uuid.UUID
	Notes             string
	Items             []CreateIssueItemInput
}

func (uc *MaterialIssueUseCase) Create(ctx context.Context, tenantID uuid.UUID, in CreateIssueInput) (*domain.MaterialIssue, error) {
	if in.ProductionOrderID == uuid.Nil {
		return nil, apperror.New("INVALID_ORDER", "سفارش تولید الزامی است", 400)
	}
	if len(in.Items) == 0 {
		return nil, apperror.New("NO_ITEMS", "حداقل یک ماده باید برداشت شود", 400)
	}

	// بررسی وضعیت سفارش
	order, err := uc.orders.GetByID(ctx, tenantID, in.ProductionOrderID)
	if err != nil {
		return nil, err
	}
	if order.Status == domain.OrderStatusCompleted || order.Status == domain.OrderStatusCancelled {
		return nil, apperror.New("ORDER_CLOSED",
			"این سفارش بسته شده و نمی‌توان حواله جدید برای آن صادر کرد", 400)
	}

	// شماره حواله
	issueNo := strings.TrimSpace(in.IssueNo)
	if issueNo == "" {
		issueNo, err = uc.issues.NextIssueNo(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	}

	// محاسبه مجموع
	total := decimal.Zero
	items := make([]*domain.MaterialIssueItem, 0, len(in.Items))
	for i, it := range in.Items {
		if it.ProductID == uuid.Nil {
			return nil, apperror.New("INVALID_PRODUCT", "ماده انتخابی نامعتبر", 400)
		}
		if it.Quantity.IsZero() || it.Quantity.IsNegative() {
			return nil, apperror.New("INVALID_QTY", "مقدار باید بزرگ‌تر از صفر باشد", 400)
		}
		// بهای مواد فقط از Inventory (هنگام ثبت قطعی)؛ بهای ورودی کاربر پذیرفته نمی‌شود
		if uc.flow != nil {
			it.UnitCost = decimal.Zero
		} else if it.UnitCost.IsNegative() {
			return nil, apperror.New("INVALID_COST", "بهای واحد نمی‌تواند منفی باشد", 400)
		}
		lineTotal := it.Quantity.Mul(it.UnitCost)
		so := it.SortOrder
		if so == 0 {
			so = i + 1
		}
		items = append(items, &domain.MaterialIssueItem{
			ProductID: it.ProductID,
			Quantity:  it.Quantity,
			Unit:      it.Unit,
			UnitID:    it.UnitID,
			UnitCost:  it.UnitCost,
			TotalCost: lineTotal,
			SortOrder: so,
			Notes:     it.Notes,
		})
		total = total.Add(lineTotal)
	}

	if in.IssueDate.IsZero() {
		in.IssueDate = time.Now()
	}

	m := &domain.MaterialIssue{
		TenantID:          tenantID,
		ProductionOrderID: in.ProductionOrderID,
		IssueNo:           issueNo,
		IssueDate:         in.IssueDate,
		WarehouseID:       in.WarehouseID,
		Status:            domain.IssueStatusDraft,
		TotalCost:         total,
		Notes:             in.Notes,
	}

	if err := uc.issues.Create(ctx, m, items); err != nil {
		return nil, err
	}
	return uc.issues.GetByID(ctx, tenantID, m.ID)
}

func (uc *MaterialIssueUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.MaterialIssue, error) {
	return uc.issues.GetByID(ctx, tenantID, id)
}

func (uc *MaterialIssueUseCase) ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.MaterialIssue, error) {
	return uc.issues.ListByOrder(ctx, tenantID, orderID)
}

func (uc *MaterialIssueUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.MaterialIssueListFilter) ([]*domain.MaterialIssue, int64, error) {
	return uc.issues.List(ctx, tenantID, filter)
}

func (uc *MaterialIssueUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.issues.Delete(ctx, tenantID, id)
}

// Post — ثبت قطعی حواله + صدور سند حسابداری (اگر engine ست شده باشد)
func (uc *MaterialIssueUseCase) Post(ctx context.Context, tenantID, userID uuid.UUID, id uuid.UUID) error {
	m, err := uc.issues.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if m.Status != domain.IssueStatusDraft {
		return apperror.New("INVALID_STATE", "فقط حواله‌های پیش‌نویس قابل ثبت قطعی‌اند", 400)
	}
	if uc.flow != nil {
		return uc.flow.PostIssue(ctx, tenantID, userID, id)
	}

	// به‌روزرسانی پیشرفت سفارش: اگر draft است، to in_progress
	order, err := uc.orders.GetByID(ctx, tenantID, m.ProductionOrderID)
	if err != nil {
		return err
	}
	if order.Status == domain.OrderStatusDraft {
		_ = uc.orders.UpdateStatus(ctx, tenantID, order.ID, domain.OrderStatusInProgress)
	}

	// صدور سند حسابداری (اگر engine ست شده باشد)
	var journalEntryID *uuid.UUID
	if uc.posting != nil {
		jeID, err := uc.posting.PostMaterialIssue(ctx, m, userID)
		if err != nil {
			return err
		}
		journalEntryID = jeID
	}

	return uc.issues.UpdateStatus(ctx, tenantID, id, domain.IssueStatusPosted, journalEntryID)
}

func (uc *MaterialIssueUseCase) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	m, err := uc.issues.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if m.Status == domain.IssueStatusCancelled {
		return nil
	}
	if uc.flow != nil && m.Status == domain.IssueStatusPosted {
		if m.IsLegacy {
			return apperror.New("LEGACY_DOCUMENT", "این حواله پیش از قواعد جدید بهای تمام‌شده ثبت شده (بدون سند انبار)؛ ابطال آن از این مسیر ممکن نیست", 400)
		}
		return uc.flow.CancelIssue(ctx, tenantID, userID, id)
	}
	return uc.issues.UpdateStatus(ctx, tenantID, id, domain.IssueStatusCancelled, nil)
}
