// Package payments — commission integration interface
//
// این فایل interface را تعریف می‌کند که payment پس از وصول، کمیسیون‌های
// مرتبط با base=collected را به status approved منتقل کند.
package payments

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// CommissionIntegration — interface برای auto-approve کمیسیون با base=collected
type CommissionIntegration interface {
	// OnPaymentReceived — هنگام دریافت پول، کمیسیون‌های فاکتور را پروسس می‌کند.
	// برای commission های با base=collected: اگر فاکتور fully paid شد، approved می‌شوند.
	OnPaymentReceived(
		ctx context.Context,
		tenantID, salesDocumentID, userID uuid.UUID,
		paidAmount, totalAmount decimal.Decimal,
	) error
}
