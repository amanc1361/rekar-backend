package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// POS Product — نمای ساده‌ای از محصول برای صفحه فروش
// ════════════════════════════════════════════════════════════════════

// POSProduct اطلاعات لازم برای نمایش محصول در POS
//
// این یک "view" است که از products + stock_items + price_list
// جمع‌بندی می‌شود. در inventory.Product یک entity سنگین‌تر است
// که شامل valuation و GL account هاست — POS به آن نیازی ندارد.
type POSProduct struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Code         string
	Name         string
	Barcode      string
	SKU          string
	ImageURL     string
	BaseUnit     string
	TaxRate      decimal.Decimal

	// قیمت فروش پیش‌فرض (می‌تواند از price_list تغییر کند)
	SalePrice    decimal.Decimal

	// موجودی کل (جمع تمام warehouse ها)
	StockOnHand  decimal.Decimal

	// آیا قابل فروش است (track_stock=true و موجودی>0، یا سرویس)
	Sellable     bool

	// آیا خدماتی است (track_stock=false)
	IsService    bool

	CategoryID   *uuid.UUID
	CategoryName string

	UpdatedAt time.Time
}

// POSProductFilter
type POSProductFilter struct {
	TenantID   uuid.UUID
	CategoryID *uuid.UUID
	// اگر true، فقط محصولاتی که قابل فروش هستند (track_stock=false یا موجودی>0)
	SellableOnly bool
	Search       string // برای جستجو در name/code/barcode/sku
	// TopSelling — مرتب‌سازی بر اساس فروش ۳۰ روز اخیر (برای دکمه‌های سریع صندوق:
	// نان، میوه و کالاهای بدون بارکد که اسکن نمی‌شوند)
	TopSelling bool
	Limit      int
	Offset     int
}

// POSProductRepository
type POSProductRepository interface {
	List(ctx context.Context, f POSProductFilter) ([]*POSProduct, error)
	// LookupByCode — جستجو دقیق بر اساس code/barcode/sku (تک نتیجه)
	LookupByCode(ctx context.Context, tenantID uuid.UUID, code string) (*POSProduct, error)
}
