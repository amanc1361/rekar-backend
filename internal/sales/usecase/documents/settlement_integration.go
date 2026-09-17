package documents

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/sales/domain"
)

// PaymentIntegration — ثبت دریافت (برای تسویه‌ی خودکار فاکتور نقدی/کارت).
// nil-safe: اگر تزریق نشده باشد، تسویه‌ی خودکار انجام نمی‌شود و فاکتور نسیه می‌ماند.
// payments.UseCase این interface را برآورده می‌کند.
type PaymentIntegration interface {
	Create(ctx context.Context, in *domain.CreatePaymentInput) (*domain.SalesPayment, error)
	Void(ctx context.Context, tenantID, id, userID uuid.UUID, reason string) error
}

// SetPaymentIntegration — تزریق (setter تا امضای NewCRUDUseCase دست‌نخورده بماند)
func (uc *CRUDUseCase) SetPaymentIntegration(p PaymentIntegration) { uc.payments = p }
