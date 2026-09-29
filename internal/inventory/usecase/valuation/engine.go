package valuation

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// Engine — موتور محاسبه قیمت تمام‌شده برای حرکت‌های موجودی
//
// منطق:
//
//   - ورود (Incoming): unit_cost از کاربر می‌آید، آنرا نگه می‌داریم،
//     stock_items.avg_cost به‌روزرسانی می‌شود (weighted/moving avg)
//
//   - خروج (Outgoing): unit_cost = میانگین موزون متحرک فعلی
//
//
//   - Weighted/Moving Avg: avg_cost فعلی استفاده می‌شود
type Engine struct {
	stock    domain.StockRepository
	products domain.ProductRepository
}

func NewEngine(
	stock domain.StockRepository,
	products domain.ProductRepository,
) *Engine {
	return &Engine{stock: stock, products: products}
}

// IncomingResult نتیجه‌ی محاسبه برای حرکت ورودی
type IncomingResult struct {
	NewQuantity   decimal.Decimal
	NewAvgCost    decimal.Decimal
	NewTotalValue decimal.Decimal
}

// ApplyIncoming — اعمال یک حرکت ورودی روی stock_items (میانگین موزون متحرک)
//
// قبل از فراخوانی این متد، movement باید در DB ثبت شده باشد (movement.ID نباید خالی باشد)
// (movementID برای ردیابی حرکت نگه داشته می‌شود)
func (e *Engine) ApplyIncoming(
	ctx context.Context,
	tenantID, productID, warehouseID uuid.UUID,
	quantity, unitCost decimal.Decimal,
	movementID uuid.UUID,
	movementDate interface{}, // time.Time
) (*IncomingResult, error) {
	_, err := e.products.GetByID(ctx, tenantID, productID) // کالا باید وجود داشته باشد
	if err != nil {
		return nil, err
	}

	// بازیابی stock فعلی
	current, err := e.stock.GetItem(ctx, tenantID, productID, warehouseID)
	if err != nil {
		return nil, err
	}

	// محاسبه avg_cost جدید بر اساس روش
	newQty := current.Quantity.Add(quantity)
	var newAvg decimal.Decimal

	if current.Quantity.IsZero() {
		newAvg = unitCost
	} else {
		// moving/weighted average: (old_qty * old_avg + new_qty * new_cost) / total_qty
		oldValue := current.Quantity.Mul(current.AvgCost)
		newValue := quantity.Mul(unitCost)
		newAvg = oldValue.Add(newValue).Div(newQty).Round(4)
	}

	newTotalValue := newQty.Mul(newAvg)

	// به‌روزرسانی stock_items
	if err := e.stock.UpsertStock(ctx, tenantID, productID, warehouseID, newQty, newAvg); err != nil {
		return nil, err
	}

	return &IncomingResult{
		NewQuantity:   newQty,
		NewAvgCost:    newAvg,
		NewTotalValue: newTotalValue,
	}, nil
}

// OutgoingResult نتیجه‌ی محاسبه برای حرکت خروجی
type OutgoingResult struct {
	UnitCost    decimal.Decimal // قیمت تمام‌شده per unit
	TotalCost   decimal.Decimal // قیمت تمام‌شده کل
	NewQuantity decimal.Decimal
	NewAvgCost  decimal.Decimal
}

// CalculateOutgoingCost — محاسبه‌ی cost برای خروج
//
// بها = میانگین موزون متحرک فعلی × مقدار
// برای Avg: avg_cost فعلی استفاده می‌شود
func (e *Engine) CalculateOutgoingCost(
	ctx context.Context,
	tenantID, productID, warehouseID uuid.UUID,
	quantity decimal.Decimal,
	allowNegative bool,
) (*OutgoingResult, error) {
	_, err := e.products.GetByID(ctx, tenantID, productID) // کالا باید وجود داشته باشد
	if err != nil {
		return nil, err
	}

	current, err := e.stock.GetItem(ctx, tenantID, productID, warehouseID)
	if err != nil {
		// موجودی ناموجود
		if !allowNegative {
			return nil, err
		}
		// منفی مجاز است → با موجودی صفر کار کن
		current = &domain.StockItem{
			TenantID:    tenantID,
			ProductID:   productID,
			WarehouseID: warehouseID,
			Quantity:    decimal.Zero,
			AvgCost:     decimal.Zero,
		}
	}

	if current.Quantity.LessThan(quantity) && !allowNegative {
		return nil, apperror.New("INSUFFICIENT_STOCK",
			"موجودی کافی نیست", 400)
	}

	// بهای خروج: میانگین موزون متحرک برای همه‌ی کالاها. روش دفاتر رسمی در
	// سطح شرکت، همراه اتصال انبار به حسابداری تصمیم‌گیری می‌شود؛ گزارش‌ها
	// روش‌های دیگر را از روی تراکنش‌ها حساب می‌کنند.
	unitCost := current.AvgCost
	totalCost := unitCost.Mul(quantity)
	// به‌روزرسانی stock
	newQty := current.Quantity.Sub(quantity)
	// avg_cost برای روش‌های avg دست‌نخورده می‌ماند (موجودی صرفاً کم می‌شود)
	newAvg := current.AvgCost
	if newQty.IsZero() {
		newAvg = decimal.Zero
	}

	if err := e.stock.UpsertStock(ctx, tenantID, productID, warehouseID, newQty, newAvg); err != nil {
		return nil, err
	}

	return &OutgoingResult{
		UnitCost:    unitCost,
		TotalCost:   totalCost,
		NewQuantity: newQty,
		NewAvgCost:  newAvg,
	}, nil
}
