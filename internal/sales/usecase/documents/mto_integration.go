package documents

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/shopspring/decimal"
)

// ── ساخت بر اساس سفارش (MTO) ─────────────────────────────────────
//
// فروش کالای سفارشی (بنر با ابعاد، محصول تولیدی) → سفارش تولید خودکار.
// مقدار سفارش تولید:
//   - base_units: مبنای پارامتری همان ردیف (مساحت/طول/مقدار) × تعداد ردیف
//     مثال: بنر ۲×۳ با تعداد ۲ → ۶ مترمربع × ۲ = ۱۲ مترمربع
//   - quantity: تعداد ردیف فاکتور
//
// nil-safe: اگر ماژول تولید در دسترس نباشد، فاکتور مثل قبل ثبت می‌شود.

// MTOIntegration — ساخت و لغو سفارش تولید از فروش
type MTOIntegration interface {
	// ProductionModeFor — حالت تولید کالا: none | on_order | manual
	ProductionModeFor(ctx context.Context, tenantID, productID uuid.UUID) (mode string, qtySource string, err error)
	// CreateForSalesLine — سفارش تولید برای یک ردیف فاکتور
	CreateForSalesLine(ctx context.Context, tenantID uuid.UUID, in MTOOrderInput) (orderNo string, err error)
	// CancelForSalesDocument — لغو سفارش‌های تولید یک فاکتور (هنگام ابطال)
	CancelForSalesDocument(ctx context.Context, tenantID, documentID, userID uuid.UUID, reason string) error
}

type MTOOrderInput struct {
	ProductID       uuid.UUID
	Quantity        decimal.Decimal
	SalesDocumentID uuid.UUID
	SalesLineID     uuid.UUID
	FiscalYearID    uuid.UUID
	WarehouseID     *uuid.UUID
	Notes           string
}

// SetMTOIntegration — تزریق (setter تا امضای NewCRUDUseCase دست‌نخورده بماند)
func (uc *CRUDUseCase) SetMTOIntegration(m MTOIntegration) { uc.mto = m }

// SetSettlementLines — تزریق repository تسویه‌ی ترکیبی (nil-safe)
func (uc *CRUDUseCase) SetSettlementLines(r domain.SettlementLineRepository) {
	uc.settlementLines = r
}

// mtoQuantityFor — مقدار سفارش تولید برای یک ردیف
// برای کالای پارامتری، مبنا (مساحت/طول) از options_snapshot خوانده می‌شود.
func mtoQuantityFor(line *domain.SalesDocumentLine, qtySource string) decimal.Decimal {
	if qtySource != "base_units" {
		return line.Quantity
	}
	units := baseUnitsFromSnapshot(line.OptionsSnapshot)
	if units.IsZero() {
		// snapshot نداشت یا خوانا نبود — به تعداد ردیف برگرد
		return line.Quantity
	}
	return units.Mul(line.Quantity)
}

// baseUnitsFromSnapshot — مبنای پارامتری را از گزینه‌های ذخیره‌شده بازمی‌سازد.
// snapshot آرایه‌ای از {key,value,num} است؛ نقش‌ها (width/height/length/quantity)
// در خود گزینه‌ها هستند، ولی برای اجتناب از وابستگی به ماژول انبار، از کلیدهای
// قراردادی استفاده می‌کنیم که پنل هنگام ساخت الگو تولید می‌کند.
func baseUnitsFromSnapshot(snapshot string) decimal.Decimal {
	if snapshot == "" {
		return decimal.Zero
	}
	var sel []struct {
		Key string `json:"key"`
		Num string `json:"num"`
	}
	if err := json.Unmarshal([]byte(snapshot), &sel); err != nil {
		return decimal.Zero
	}
	get := func(k string) (decimal.Decimal, bool) {
		for _, s := range sel {
			if s.Key == k && s.Num != "" {
				if d, err := decimal.NewFromString(s.Num); err == nil && d.IsPositive() {
					return d, true
				}
			}
		}
		return decimal.Zero, false
	}
	w, okW := get("width")
	h, okH := get("height")
	if okW && okH {
		return w.Mul(h) // مساحت
	}
	if l, ok := get("length"); ok {
		return l
	}
	if q, ok := get("quantity"); ok {
		return q
	}
	return decimal.Zero
}

// createProductionOrders — بعد از تأیید فاکتور، برای ردیف‌های MTO سفارش تولید می‌سازد.
// خطای یک ردیف کل فاکتور را نمی‌شکند؛ لاگ می‌شود و بقیه ادامه می‌یابند.
func (uc *CRUDUseCase) createProductionOrders(ctx context.Context, doc *domain.SalesDocument) []string {
	if uc.mto == nil || doc.DocumentType != domain.SalesDocInvoice {
		return nil
	}
	var created []string
	for _, line := range doc.Lines {
		mode, qtySource, err := uc.mto.ProductionModeFor(ctx, doc.TenantID, line.ProductID)
		if err != nil || mode != "on_order" {
			continue
		}
		qty := mtoQuantityFor(line, qtySource)
		if !qty.IsPositive() {
			continue
		}
		notes := "سفارش تولید خودکار از فاکتور " + intToStr(doc.DocumentNumber)
		if line.OptionsSummary != "" {
			notes += " — " + line.OptionsSummary
		}
		orderNo, err := uc.mto.CreateForSalesLine(ctx, doc.TenantID, MTOOrderInput{
			ProductID:       line.ProductID,
			Quantity:        qty,
			SalesDocumentID: doc.ID,
			SalesLineID:     line.ID,
			FiscalYearID:    doc.FiscalYearID,
			WarehouseID:     doc.WarehouseID,
			Notes:           notes,
		})
		if err != nil {
			slog.Warn("mto: production order failed",
				slog.String("doc", intToStr(doc.DocumentNumber)),
				slog.String("product", line.ProductID.String()),
				slog.String("err", err.Error()))
			continue
		}
		created = append(created, orderNo)
	}
	return created
}
