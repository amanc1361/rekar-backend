package usecase

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
)

// StockReader — واسط خواندن موجودی انبار (adapter به ماژول inventory).
// با این طراحی، ماژول تولید مستقیماً به inventory وابسته نمی‌شود.
type StockReader interface {
	// AvailableQty موجودی یک محصول را برمی‌گرداند.
	// اگر warehouseID تعیین شده باشد فقط همان انبار، وگرنه مجموع همه‌ی انبارها.
	AvailableQty(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID) (decimal.Decimal, error)
}

// AvailabilityUseCase — تحلیل کفایت مواد قبل از تولید
type AvailabilityUseCase struct {
	explode *ExplodeUseCase
	stock   StockReader
}

func NewAvailabilityUseCase(explode *ExplodeUseCase, stock StockReader) *AvailabilityUseCase {
	return &AvailabilityUseCase{explode: explode, stock: stock}
}

// Check — برای یک BOM و مقدار هدف، نیازمندی مواد را با موجودی انبار مقایسه می‌کند.
func (uc *AvailabilityUseCase) Check(
	ctx context.Context, tenantID, bomID uuid.UUID,
	targetQty decimal.Decimal, warehouseID *uuid.UUID,
) (*domain.MaterialAvailability, error) {
	if targetQty.LessThanOrEqual(decimal.Zero) {
		targetQty = decimal.NewFromInt(1)
	}

	// ۱. explode کردن BOM برای مقدار هدف → فهرست تجمیعی مواد خام
	exploded, err := uc.explode.Explode(ctx, tenantID, bomID, targetQty)
	if err != nil {
		return nil, err
	}

	result := &domain.MaterialAvailability{
		BOMID:          exploded.BOMID,
		ProductID:      exploded.ProductID,
		ProductName:    exploded.ProductName,
		TargetQuantity: targetQty,
		AllSufficient:  true,
		WarehouseID:    warehouseID,
		Rows:           make([]*domain.MaterialAvailabilityRow, 0, len(exploded.RawMaterials)),
	}

	// نسبت محدودکننده برای محاسبه‌ی «حداکثر قابل تولید»
	// can_produce = targetQty × min(available_i / required_i)
	minRatio := decimal.NewFromInt(-1) // -1 یعنی هنوز مقداردهی نشده

	for _, req := range exploded.RawMaterials {
		available := decimal.Zero
		if uc.stock != nil {
			a, sErr := uc.stock.AvailableQty(ctx, tenantID, req.ProductID, warehouseID)
			if sErr != nil {
				return nil, fmt.Errorf("خواندن موجودی انبار: %w", sErr)
			}
			available = a
		}

		shortage := decimal.Zero
		sufficient := true
		if available.LessThan(req.TotalQuantity) {
			shortage = req.TotalQuantity.Sub(available)
			sufficient = false
			result.AllSufficient = false
		}

		// نسبت کفایت این ماده (برای محاسبه‌ی حداکثر تولید)
		if req.TotalQuantity.IsPositive() {
			// مقدار موردنیاز هر واحد محصول = TotalQuantity / targetQty
			perUnit := req.TotalQuantity.Div(targetQty)
			if perUnit.IsPositive() {
				ratio := available.Div(perUnit) // چند واحد محصول با این ماده می‌توان ساخت
				if minRatio.IsNegative() || ratio.LessThan(minRatio) {
					minRatio = ratio
				}
			}
		}

		result.Rows = append(result.Rows, &domain.MaterialAvailabilityRow{
			ProductID:   req.ProductID,
			ProductCode: req.ProductCode,
			ProductName: req.ProductName,
			Unit:        req.Unit,
			Required:    req.TotalQuantity,
			Available:   available,
			Shortage:    shortage,
			Sufficient:  sufficient,
		})
	}

	// حداکثر قابل تولید
	if minRatio.IsNegative() {
		// هیچ ماده‌ای نبود → محدودیتی نیست
		result.CanProduce = targetQty
	} else {
		// کف می‌گیریم تا عدد صحیح واحد محصول باشد
		result.CanProduce = minRatio.Floor()
		if result.CanProduce.IsNegative() {
			result.CanProduce = decimal.Zero
		}
	}

	return result, nil
}
