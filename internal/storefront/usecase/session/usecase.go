package session

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Session UseCases
// ════════════════════════════════════════════════════════════════════

// SalesTotalsProvider واسط برای گرفتن آمار فروش یک session
// در فاز B وقتی pos_sales جدول ساخته شد، این interface پیاده‌سازی می‌شود.
// در فاز A یک stub که 0 برمی‌گرداند می‌گذاریم.
type SalesTotalsProvider interface {
	GetSessionTotals(ctx context.Context, sessionID uuid.UUID) (domain.SessionTotals, error)
}

// nullTotalsProvider — برای فاز A
type nullTotalsProvider struct{}

func (nullTotalsProvider) GetSessionTotals(
	ctx context.Context, sessionID uuid.UUID,
) (domain.SessionTotals, error) {
	return domain.SessionTotals{}, nil
}

// NullTotalsProvider برای استفاده در فاز A قبل از پیاده‌سازی sales
func NullTotalsProvider() SalesTotalsProvider {
	return nullTotalsProvider{}
}

type UseCase struct {
	sessions  domain.SessionRepository
	registers domain.RegisterRepository
	cashiers  domain.CashierRepository
	totals    SalesTotalsProvider
}

func NewUseCase(
	sessions domain.SessionRepository,
	registers domain.RegisterRepository,
	cashiers domain.CashierRepository,
	totals SalesTotalsProvider,
) *UseCase {
	if totals == nil {
		totals = NullTotalsProvider()
	}
	return &UseCase{
		sessions:  sessions,
		registers: registers,
		cashiers:  cashiers,
		totals:    totals,
	}
}

// Open افتتاحیه شیفت
// اگر registerID nil باشد، register پیش‌فرض tenant استفاده می‌شود.
func (uc *UseCase) Open(
	ctx context.Context, tenantID, cashierID uuid.UUID,
	registerID *uuid.UUID, openingCash decimal.Decimal,
) (*domain.Session, error) {
	// validate
	if openingCash.IsNegative() {
		return nil, apperror.New("INVALID_AMOUNT",
			"موجودی شروع نمی‌تواند منفی باشد", 400)
	}

	// تأیید صندوقدار وجود دارد و فعال است
	c, err := uc.cashiers.GetByID(ctx, cashierID, tenantID)
	if err != nil {
		return nil, err
	}
	if !c.IsActive {
		return nil, apperror.New("CASHIER_INACTIVE",
			"این صندوقدار غیرفعال است", 403)
	}

	// چک: این صندوقدار قبلاً session باز ندارد
	existing, err := uc.sessions.GetOpenForCashier(ctx, cashierID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("CASHIER_BUSY",
			"این صندوقدار در حال حاضر شیفت باز دارد", 409)
	}

	// register
	var reg *domain.Register
	if registerID != nil {
		reg, err = uc.registers.GetByID(ctx, *registerID, tenantID)
		if err != nil {
			return nil, err
		}
	} else {
		reg, err = uc.registers.GetOrCreateDefault(ctx, tenantID)
		if err != nil {
			return nil, err
		}
	}

	return uc.sessions.Open(ctx, &domain.OpenSessionInput{
		TenantID:    tenantID,
		RegisterID:  reg.ID,
		CashierID:   cashierID,
		OpeningCash: openingCash,
	})
}

// Close بستن شیفت با شمارش نقد
// اگر این صندوقدار session باز ندارد، خطا.
// اگر session متعلق به صندوقدار دیگری است، خطا.
func (uc *UseCase) Close(
	ctx context.Context, tenantID, sessionID, cashierID uuid.UUID,
	closingCashCounted decimal.Decimal, notes string,
) (*domain.Session, error) {
	if closingCashCounted.IsNegative() {
		return nil, apperror.New("INVALID_AMOUNT",
			"موجودی پایان نمی‌تواند منفی باشد", 400)
	}

	sess, err := uc.sessions.GetByID(ctx, sessionID, tenantID)
	if err != nil {
		return nil, err
	}
	if sess.ClosedAt != nil {
		return nil, apperror.New("SESSION_CLOSED",
			"این شیفت قبلاً بسته شده است", 409)
	}
	if sess.CashierID != cashierID {
		return nil, apperror.New("NOT_OWNER",
			"این شیفت متعلق به صندوقدار دیگری است", 403)
	}

	// گرفتن آمار فروش از sales module (در فاز A همه صفر)
	totals, err := uc.totals.GetSessionTotals(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	// expected cash = opening + cash_sales
	// (در آینده: + cash_in_payouts - cash_out_payouts)
	expectedCash := sess.OpeningCash.Add(totals.TotalCash)

	return uc.sessions.Close(ctx, &domain.CloseSessionInput{
		SessionID:          sessionID,
		TenantID:           tenantID,
		ClosingCashCounted: closingCashCounted,
		Notes:              notes,
	}, expectedCash, totals)
}

// GetMine — session باز فعلی این صندوقدار (یا nil)
func (uc *UseCase) GetMine(
	ctx context.Context, cashierID uuid.UUID,
) (*domain.Session, error) {
	return uc.sessions.GetOpenForCashier(ctx, cashierID)
}

// GetByID
func (uc *UseCase) GetByID(
	ctx context.Context, id, tenantID uuid.UUID,
) (*domain.Session, error) {
	return uc.sessions.GetByID(ctx, id, tenantID)
}

// List
func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, openOnly bool, limit int,
) ([]*domain.Session, error) {
	return uc.sessions.List(ctx, tenantID, openOnly, limit)
}
