// Package documents — commission integration interface
//
// این فایل interface را برای ادغام sales با ماژول agents/commission تعریف می‌کند.
// برای جلوگیری از circular dependency، sales به agents مستقیم import نمی‌کند.
package documents

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// AgentShareInput — برای پاس‌دادن split از sales به commission
type AgentShareInput struct {
	AgentID      uuid.UUID
	SharePercent decimal.Decimal // 0-100
}

// CommissionIntegration — interface مورد نیاز sales برای ساخت/لغو کمیسیون
type CommissionIntegration interface {
	// CreateForDocument — هنگام confirm فاکتور، کمیسیون(های) آن را می‌سازد.
	// shares می‌تواند خالی باشد؛ در آن حالت چیزی ساخته نمی‌شود.
	//
	// Phase 3.2: amounts بر حسب base مختلف:
	//   grossAmount: قبل از تخفیف (sum of line totals before discount)
	//   netAmount:   پس از تخفیف، قبل از مالیات (همان subtotal)
	//   totalAmount: کل فاکتور (با مالیات)
	// engine بر اساس rule.Base یکی را انتخاب می‌کند.
	CreateForDocument(
		ctx context.Context,
		tenantID, salesDocumentID, customerID uuid.UUID,
		shares []AgentShareInput,
		grossAmount, netAmount, totalAmount decimal.Decimal,
		productIDs []uuid.UUID,
	) error

	// CancelByDoc — هنگام void فاکتور، کمیسیون‌های مرتبط را cancel می‌کند.
	// (paid را پاک نمی‌کند، فقط pending/approved/cancelled را)
	CancelByDoc(ctx context.Context, tenantID, salesDocumentID uuid.UUID) error

	// FindActiveMarketerForCustomer — اگر مشتری توسط بازاریاب فعالی معرفی شده،
	// agent ID آن را برمی‌گرداند (برای auto-attach).
	FindActiveMarketerForCustomer(
		ctx context.Context,
		tenantID, customerID uuid.UUID,
	) (*uuid.UUID, error)
}
