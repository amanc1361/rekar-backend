package container

import (
	"context"

	"github.com/google/uuid"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	mfgdomain "github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfguc "github.com/saas-accounting/backend/internal/manufacturing/usecase"
	salesdocs "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ════════════════════════════════════════════════════════════════════
// MTO adapter — فروش سفارشی → سفارش تولید خودکار
// ════════════════════════════════════════════════════════════════════
//
// سه ماژول را بدون وابستگی مستقیم به هم وصل می‌کند:
//   فروش (Confirm) → این adapter → انبار (حالت تولید کالا) + تولید (BOM و سفارش)

type mtoAdapter struct {
	products invdomain.ProductRepository
	boms     mfgdomain.BOMRepository
	orders   mfgdomain.ProductionOrderRepository
	orderUC  *mfguc.ProductionOrderUseCase
}

func newMTOAdapter(
	products invdomain.ProductRepository,
	boms mfgdomain.BOMRepository,
	orders mfgdomain.ProductionOrderRepository,
	orderUC *mfguc.ProductionOrderUseCase,
) *mtoAdapter {
	return &mtoAdapter{products: products, boms: boms, orders: orders, orderUC: orderUC}
}

func (a *mtoAdapter) ProductionModeFor(ctx context.Context, tenantID, productID uuid.UUID) (string, string, error) {
	p, err := a.products.GetByID(ctx, tenantID, productID)
	if err != nil {
		return "", "", err
	}
	mode := string(p.ProductionMode)
	if mode == "" {
		mode = string(invdomain.ProductionNone)
	}
	src := string(p.MTOQuantitySource)
	if src == "" {
		src = string(invdomain.MTOFromQuantity)
	}
	return mode, src, nil
}

func (a *mtoAdapter) CreateForSalesLine(ctx context.Context, tenantID uuid.UUID, in salesdocs.MTOOrderInput) (string, error) {
	bom, err := a.boms.GetDefaultForProduct(ctx, tenantID, in.ProductID)
	if err != nil {
		return "", apperror.New("NO_BOM",
			"برای این کالا فرمول ساخت (BOM) پیش‌فرض تعریف نشده است", 400)
	}
	var fyID *uuid.UUID
	if in.FiscalYearID != uuid.Nil {
		id := in.FiscalYearID
		fyID = &id
	}
	order, err := a.orderUC.Create(ctx, tenantID, mfgdomain.CreateProductionOrderInput{
		ProductID:              in.ProductID,
		BOMID:                  bom.ID,
		PlannedQuantity:        in.Quantity,
		SourceWarehouseID:      in.WarehouseID,
		DestinationWarehouseID: in.WarehouseID,
		FiscalYearID:           fyID,
		Notes:                  in.Notes,
		SalesDocumentID:        &in.SalesDocumentID,
		SalesLineID:            &in.SalesLineID,
	})
	if err != nil {
		return "", err
	}
	return order.OrderNo, nil
}

// CancelForSalesDocument — با ابطال فاکتور، سفارش‌های تولیدِ هنوز شروع‌نشده لغو می‌شوند.
// سفارشی که مواد برایش صادر شده یا تولید شده، لغو نمی‌شود (کار انجام شده)؛
// فقط هشدار در لاگ و ادامه، تا ابطال فاکتور مسدود نشود.
func (a *mtoAdapter) CancelForSalesDocument(ctx context.Context, tenantID, documentID, _ uuid.UUID, _ string) error {
	list, err := a.orders.ListBySalesDocument(ctx, tenantID, documentID)
	if err != nil {
		return err
	}
	for _, o := range list {
		switch o.Status {
		case mfgdomain.OrderStatusCancelled, mfgdomain.OrderStatusCompleted:
			continue
		}
		if o.ProducedQuantity.IsPositive() {
			continue // تولید شروع شده — دست نمی‌زنیم
		}
		if err := a.orderUC.CancelProduction(ctx, tenantID, o.ID); err != nil {
			return err
		}
	}
	return nil
}
