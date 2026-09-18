package domain

import (
	"context"

	"github.com/saas-accounting/backend/internal/shared/apperror"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── تسویه‌ی ترکیبی ────────────────────────────────────────────────
//
// مشتری اغلب ترکیبی می‌پردازد: بخشی نقد، بخشی کارت، بقیه نسیه.
// هر خط یک روش و مبلغ است؛ باقی‌مانده‌ی مبلغ فاکتور خودکار نسیه می‌شود
// (پس نسیه خط جداگانه ندارد).

type SettlementLine struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	DocumentID    uuid.UUID
	Method        SettlementMethod // cash | card | transfer
	Amount        decimal.Decimal
	CashAccountID *uuid.UUID // خالی = حساب پیش‌فرض تنظیمات
	Reference     string
	SortOrder     int
	AutoPaymentID *uuid.UUID
}

// SettlementLineInput — ورودی ساخت/به‌روزرسانی خطوط
type SettlementLineInput struct {
	Method        SettlementMethod
	Amount        decimal.Decimal
	CashAccountID *uuid.UUID
	Reference     string
}

// ValidateSettlementLines — جمع خطوط نباید از مبلغ فاکتور بیشتر باشد.
// کمتر بودن مجاز است: باقی‌مانده نسیه می‌شود.
func ValidateSettlementLines(lines []SettlementLineInput, docTotal decimal.Decimal) error {
	sum := decimal.Zero
	for _, l := range lines {
		if !l.Amount.IsPositive() {
			return ErrInvalidSettlementAmount
		}
		switch l.Method {
		case SettlementCash, SettlementCard, SettlementTransfer:
		default:
			return ErrInvalidSettlementMethod
		}
		sum = sum.Add(l.Amount)
	}
	if sum.GreaterThan(docTotal) {
		return ErrSettlementExceedsTotal
	}
	return nil
}

// CreditRemainder — مبلغی که نسیه می‌ماند
func CreditRemainder(lines []SettlementLineInput, docTotal decimal.Decimal) decimal.Decimal {
	sum := decimal.Zero
	for _, l := range lines {
		sum = sum.Add(l.Amount)
	}
	rem := docTotal.Sub(sum)
	if rem.IsNegative() {
		return decimal.Zero
	}
	return rem
}

type SettlementLineRepository interface {
	ReplaceForDocument(ctx context.Context, tenantID, documentID uuid.UUID, lines []SettlementLineInput) error
	ListByDocument(ctx context.Context, tenantID, documentID uuid.UUID) ([]*SettlementLine, error)
	SetAutoPayment(ctx context.Context, tenantID, lineID, paymentID uuid.UUID) error
	ClearAutoPayments(ctx context.Context, tenantID, documentID uuid.UUID) error
}


var (
	ErrInvalidSettlementAmount = apperror.New("INVALID_SETTLEMENT_AMOUNT", "مبلغ هر خط تسویه باید بزرگ‌تر از صفر باشد", 400)
	ErrInvalidSettlementMethod = apperror.New("INVALID_SETTLEMENT_METHOD", "روش تسویه نامعتبر است", 400)
	ErrSettlementExceedsTotal  = apperror.New("SETTLEMENT_EXCEEDS_TOTAL", "جمع مبالغ تسویه از مبلغ فاکتور بیشتر است", 400)
)
