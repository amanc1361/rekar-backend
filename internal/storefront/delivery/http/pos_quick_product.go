package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/storefront/delivery/dto"
	"github.com/shopspring/decimal"
)

// QuickProductUseCase — ساخت کالا از صندوق (حداقل فیلدها)
type QuickProductUseCase interface {
	Create(ctx context.Context, in *invdomain.CreateProductInput) (*invdomain.Product, error)
	UpdatePricing(ctx context.Context, tenantID, productID uuid.UUID, mode invdomain.PricingMode, basePrice decimal.Decimal, unitLabel string) error
}

// SetQuickProduct — تزریق usecase محصولات انبار برای «تعریف سریع کالا»
func (h *Handler) SetQuickProduct(uc QuickProductUseCase) { h.quickProduct = uc }

// PosQuickCreateProduct — POST /pos/products/quick
//
// صندوقدار بارکد ناشناس اسکن می‌کند؛ به‌جای «کالا یافت نشد» و ایستادن صف،
// همان‌جا با نام و قیمت، کالا ساخته می‌شود و به سبد می‌رود.
// کالا با track_stock=false ساخته می‌شود تا فروش بدون رسید انبار ممکن باشد؛
// مدیر بعداً در پنل آن را تکمیل می‌کند (دسته، حساب‌ها، ردیابی موجودی).
func (h *Handler) PosQuickCreateProduct(w http.ResponseWriter, r *http.Request) {
	if h.quickProduct == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "تعریف سریع کالا در دسترس نیست", 503))
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	var req struct {
		Name      string `json:"name"`
		SalePrice string `json:"sale_price"`
		Barcode   string `json:"barcode"`
		Code      string `json:"code"`
		TaxRate   string `json:"tax_rate"`
		BaseUnit  string `json:"base_unit"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		response.Error(w, apperror.New("INVALID_INPUT", "نام کالا الزامی است", 400))
		return
	}
	price, err := decimal.NewFromString(strings.TrimSpace(req.SalePrice))
	if err != nil || price.IsNegative() {
		response.Error(w, apperror.New("INVALID_INPUT", "قیمت فروش نامعتبر است", 400))
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		// کد خودکار از بارکد یا تصادفی — مدیر بعداً می‌تواند عوض کند
		if bc := strings.TrimSpace(req.Barcode); bc != "" {
			code = bc
		} else {
			code = "Q-" + strings.ToUpper(uuid.New().String()[:6])
		}
	}
	unit := strings.TrimSpace(req.BaseUnit)
	if unit == "" {
		unit = "عدد"
	}
	taxRate := decimal.Zero
	if t, err := decimal.NewFromString(strings.TrimSpace(req.TaxRate)); err == nil {
		taxRate = t
	}

	in := &invdomain.CreateProductInput{
		TenantID:    tenantID,
		Code:        code,
		Name:        req.Name,
		ProductType: invdomain.ProductTypeGoods,
		BaseUnit:    unit,
		Barcode:     strings.TrimSpace(req.Barcode),
		TaxRate:     taxRate,
		TrackStock:  false, // بدون ردیابی موجودی تا فروش فوری ممکن باشد
	}
	p, err := h.quickProduct.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	// قیمت فروش روی base_price کالا می‌نشیند — همان زنجیره‌ای که صندوق می‌خواند
	if err := h.quickProduct.UpdatePricing(r.Context(), tenantID, p.ID, invdomain.PricingFixed, price, ""); err != nil {
		response.Error(w, err)
		return
	}
	// همان شکل خروجی lookup تا کلاینت مستقیم به سبد اضافه کند
	pos, lerr := h.products.LookupByCode(r.Context(), tenantID, code)
	if lerr == nil {
		response.OK(w, dto.ConvertPOSProduct(pos))
		return
	}
	response.OK(w, map[string]any{
		"id": p.ID.String(), "code": p.Code, "name": p.Name,
		"barcode": p.Barcode, "base_unit": p.BaseUnit,
		"sale_price": price.String(), "tax_rate": taxRate.String(),
		"sellable": true, "is_service": false,
	})
}
