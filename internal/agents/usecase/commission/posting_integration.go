// Package commission — posting interface for journal entries
//
// این interface توسط container پیاده می‌شود و به موتور journal accounting وصل می‌شود.
// approve/pay یک commission ممکن است سند حسابداری ایجاد کند.
package commission

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PostingIntegration — interface برای ساخت journal entry هنگام approve/pay
type PostingIntegration interface {
	// PostCommissionApproval — هنگام approve یک commission:
	//   Dr هزینه کمیسیون
	//   Cr کمیسیون قابل پرداخت
	// خروجی: ID سند حسابداری ساخته‌شده (یا nil اگر ساخته نشد)
	PostCommissionApproval(
		ctx context.Context,
		tenantID, commissionID, agentID, salesDocumentID, userID uuid.UUID,
		amount decimal.Decimal,
		description string,
	) (*uuid.UUID, error)

	// PostCommissionPayment — هنگام pay یک commission:
	//   Dr کمیسیون قابل پرداخت
	//   Cr صندوق/بانک (cashAccountID پاس داده می‌شود)
	PostCommissionPayment(
		ctx context.Context,
		tenantID, commissionID, agentID, userID uuid.UUID,
		amount decimal.Decimal,
		cashAccountID uuid.UUID,
		description string,
	) (*uuid.UUID, error)
}
