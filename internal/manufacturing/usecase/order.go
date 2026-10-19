package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ProductionOrderUseCase struct {
	flow   *CostFlow // نهایی‌سازی بها هنگام تکمیل
	orders domain.ProductionOrderRepository
	boms   domain.BOMRepository
}

func NewProductionOrderUseCase(
	orders domain.ProductionOrderRepository,
	boms domain.BOMRepository,
) *ProductionOrderUseCase {
	return &ProductionOrderUseCase{orders: orders, boms: boms}
}

func (uc *ProductionOrderUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateProductionOrderInput) (*domain.ProductionOrder, error) {
	if in.ProductID == uuid.Nil {
		return nil, apperror.New("INVALID_PRODUCT", "محصول الزامی است", 400)
	}
	if in.BOMID == uuid.Nil {
		return nil, apperror.New("INVALID_BOM", "فرمول ساخت الزامی است", 400)
	}
	if in.PlannedQuantity.IsZero() || in.PlannedQuantity.IsNegative() {
		return nil, apperror.New("INVALID_QTY", "تعداد برنامه‌ریزی‌شده باید بزرگ‌تر از صفر باشد", 400)
	}

	// تأیید تطابق BOM با محصول
	bom, err := uc.boms.GetByID(ctx, tenantID, in.BOMID)
	if err != nil {
		return nil, err
	}
	if bom.ProductID != in.ProductID {
		return nil, apperror.New("BOM_PRODUCT_MISMATCH",
			"فرمول انتخابی برای این محصول معتبر نیست", 400)
	}
	if !bom.IsActive {
		return nil, apperror.New("BOM_INACTIVE", "فرمول انتخابی غیرفعال است", 400)
	}

	// تولید شماره سفارش اگر نداده
	orderNo := strings.TrimSpace(in.OrderNo)
	if orderNo == "" {
		orderNo, err = uc.orders.NextOrderNo(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	}

	// روش‌های پیش‌فرض بهای تمام‌شده
	allocMethod := in.CostAllocMethod
	if allocMethod != domain.AllocByQuantity && allocMethod != domain.AllocByActualMaterials {
		allocMethod = domain.AllocByActualMaterials
	}
	scrapMethod := in.ScrapMethod
	if scrapMethod != domain.ScrapAbsorb && scrapMethod != domain.ScrapSeparate {
		scrapMethod = domain.ScrapAbsorb
	}
	// انبار اجباری: اگر داده نشده (مثل تولید برای سفارش فروش)، انبار پیش‌فرض شرکت؛ حواله و رسید بدون انبار ثبت نمی‌شوند
	if in.SourceWarehouseID == nil || in.DestinationWarehouseID == nil {
		def, err := uc.orders.DefaultWarehouse(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		if def == nil {
			return nil, apperror.New("NO_WAREHOUSE", "انبار مبدأ مواد و انبار مقصد محصول را تعیین کنید (شرکت انبار فعالی ندارد)", 400)
		}
		if in.SourceWarehouseID == nil {
			in.SourceWarehouseID = def
		}
		if in.DestinationWarehouseID == nil {
			in.DestinationWarehouseID = def
		}
	}
	if in.CostCenterID != nil {
		if err := uc.orders.ValidateProductionCostCenter(ctx, tenantID, *in.CostCenterID); err != nil {
			return nil, err
		}
	}

	o := &domain.ProductionOrder{
		TenantID:               tenantID,
		FiscalYearID:           in.FiscalYearID,
		OrderNo:                orderNo,
		ProductID:              in.ProductID,
		BOMID:                  in.BOMID,
		PlannedQuantity:        in.PlannedQuantity,
		SourceWarehouseID:      in.SourceWarehouseID,
		DestinationWarehouseID: in.DestinationWarehouseID,
		CostCenterID:           in.CostCenterID,
		Status:                 domain.OrderStatusDraft,
		PlannedStartDate:       in.PlannedStartDate,
		PlannedEndDate:         in.PlannedEndDate,
		CostAllocMethod:        allocMethod,
		ScrapMethod:            scrapMethod,
		Notes:                  in.Notes,
		SalesDocumentID:        in.SalesDocumentID,
		SalesLineID:            in.SalesLineID,
	}

	if err := uc.orders.Create(ctx, o); err != nil {
		return nil, err
	}
	return uc.orders.GetByID(ctx, tenantID, o.ID)
}

func (uc *ProductionOrderUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdateProductionOrderInput) (*domain.ProductionOrder, error) {
	o, err := uc.orders.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if o.Status != domain.OrderStatusDraft {
		return nil, apperror.New("ORDER_NOT_EDITABLE",
			"فقط سفارش‌های در حالت پیش‌نویس قابل ویرایش‌اند", 400)
	}
	if in.PlannedQuantity.IsZero() || in.PlannedQuantity.IsNegative() {
		return nil, apperror.New("INVALID_QTY", "تعداد باید بزرگ‌تر از صفر باشد", 400)
	}

	o.PlannedQuantity = in.PlannedQuantity
	o.SourceWarehouseID = in.SourceWarehouseID
	o.DestinationWarehouseID = in.DestinationWarehouseID
	if in.CostCenterID != nil {
		if err := uc.orders.ValidateProductionCostCenter(ctx, tenantID, *in.CostCenterID); err != nil {
			return nil, err
		}
	}
	o.CostCenterID = in.CostCenterID
	o.PlannedStartDate = in.PlannedStartDate
	o.PlannedEndDate = in.PlannedEndDate
	o.Notes = in.Notes
	if in.CostAllocMethod == domain.AllocByQuantity || in.CostAllocMethod == domain.AllocByActualMaterials {
		o.CostAllocMethod = in.CostAllocMethod
	}
	if in.ScrapMethod == domain.ScrapAbsorb || in.ScrapMethod == domain.ScrapSeparate {
		o.ScrapMethod = in.ScrapMethod
	}

	if err := uc.orders.Update(ctx, o); err != nil {
		return nil, err
	}
	return uc.orders.GetByID(ctx, tenantID, id)
}

func (uc *ProductionOrderUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductionOrder, error) {
	return uc.orders.GetByID(ctx, tenantID, id)
}

func (uc *ProductionOrderUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.ProductionOrderListFilter) ([]*domain.ProductionOrder, int64, error) {
	return uc.orders.List(ctx, tenantID, filter)
}

func (uc *ProductionOrderUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.orders.Delete(ctx, tenantID, id)
}

// StartProduction — تغییر وضعیت از draft به in_progress
func (uc *ProductionOrderUseCase) StartProduction(ctx context.Context, tenantID, id uuid.UUID) error {
	o, err := uc.orders.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if o.Status != domain.OrderStatusDraft {
		return apperror.New("INVALID_STATE",
			"فقط سفارش‌های پیش‌نویس قابل شروع‌اند", 400)
	}
	return uc.orders.UpdateStatus(ctx, tenantID, id, domain.OrderStatusInProgress)
}

// CancelProduction — لغو سفارش
func (uc *ProductionOrderUseCase) CancelProduction(ctx context.Context, tenantID, id uuid.UUID) error {
	o, err := uc.orders.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if o.Status == domain.OrderStatusCompleted {
		return apperror.New("INVALID_STATE",
			"سفارش‌های تکمیل‌شده قابل لغو نیستند", 400)
	}
	return uc.orders.UpdateStatus(ctx, tenantID, id, domain.OrderStatusCancelled)
}

// CompleteOrder — تکمیل سفارش: status می‌شود completed
// WithCostFlow — تکمیل دستور = نهایی‌سازی بها (پس از آن سند تازه یا ابطال بر دستور ممکن نیست)
func (uc *ProductionOrderUseCase) WithCostFlow(f *CostFlow) *ProductionOrderUseCase {
	uc.flow = f
	return uc
}

func (uc *ProductionOrderUseCase) CompleteOrder(ctx context.Context, tenantID, id uuid.UUID) error {
	o, err := uc.orders.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if o.Status != domain.OrderStatusInProgress {
		return apperror.New("INVALID_STATE",
			"فقط سفارش‌های در حال تولید قابل تکمیل‌اند", 400)
	}
	if o.ProducedQuantity.IsZero() {
		return apperror.New("NO_PRODUCTION",
			"سفارشی که هیچ رسیدی برای آن ثبت نشده، قابل تکمیل نیست", 400)
	}
	if uc.flow != nil {
		if err := uc.flow.FinalizeCost(ctx, tenantID, id); err != nil {
			return err
		}
		if err := uc.orders.UpdateStatus(ctx, tenantID, id, domain.OrderStatusCompleted); err != nil {
			_ = uc.flow.ReopenCost(ctx, tenantID, id)
			return err
		}
		return nil
	}
	return uc.orders.UpdateStatus(ctx, tenantID, id, domain.OrderStatusCompleted)
}
