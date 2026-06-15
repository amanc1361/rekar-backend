package cashier

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"golang.org/x/crypto/bcrypt"
)

// ════════════════════════════════════════════════════════════════════
// Manage UseCase — CRUD کاربری (مدیر فروشگاه)
// ════════════════════════════════════════════════════════════════════

type ManageUseCase struct {
	cashiers domain.CashierRepository
}

func NewManageUseCase(cashiers domain.CashierRepository) *ManageUseCase {
	return &ManageUseCase{cashiers: cashiers}
}

// validatePIN: ۴ تا ۸ رقم عددی
func validatePIN(pin string) error {
	pin = strings.TrimSpace(pin)
	if len(pin) < 4 || len(pin) > 8 {
		return apperror.New("INVALID_PIN", "PIN باید بین ۴ تا ۸ رقم باشد", 400)
	}
	for _, ch := range pin {
		if ch < '0' || ch > '9' {
			return apperror.New("INVALID_PIN", "PIN فقط می‌تواند عدد باشد", 400)
		}
	}
	return nil
}

func hashPIN(pin string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(strings.TrimSpace(pin)), bcrypt.DefaultCost)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return string(h), nil
}

func (uc *ManageUseCase) Create(
	ctx context.Context, in *domain.CreateCashierInput,
) (*domain.Cashier, error) {
	in.FullName = strings.TrimSpace(in.FullName)
	in.DisplayCode = strings.TrimSpace(in.DisplayCode)
	if in.FullName == "" {
		return nil, apperror.New("INVALID_INPUT", "نام صندوقدار الزامی است", 400)
	}
	if in.DisplayCode == "" {
		return nil, apperror.New("INVALID_INPUT", "کد صندوقدار الزامی است", 400)
	}
	if err := validatePIN(in.PIN); err != nil {
		return nil, err
	}
	hash, err := hashPIN(in.PIN)
	if err != nil {
		return nil, err
	}
	return uc.cashiers.Create(ctx, in, hash)
}

func (uc *ManageUseCase) Get(
	ctx context.Context, id, tenantID uuid.UUID,
) (*domain.Cashier, error) {
	return uc.cashiers.GetByID(ctx, id, tenantID)
}

func (uc *ManageUseCase) List(
	ctx context.Context, tenantID uuid.UUID, activeOnly bool,
) ([]*domain.Cashier, error) {
	return uc.cashiers.List(ctx, tenantID, activeOnly)
}

func (uc *ManageUseCase) Update(
	ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateCashierInput,
) (*domain.Cashier, error) {
	return uc.cashiers.Update(ctx, id, tenantID, in)
}

func (uc *ManageUseCase) ChangePIN(
	ctx context.Context, id, tenantID uuid.UUID, newPIN string,
) error {
	if err := validatePIN(newPIN); err != nil {
		return err
	}
	hash, err := hashPIN(newPIN)
	if err != nil {
		return err
	}
	return uc.cashiers.UpdatePIN(ctx, id, tenantID, hash)
}

func (uc *ManageUseCase) Delete(
	ctx context.Context, id, tenantID uuid.UUID,
) error {
	return uc.cashiers.Delete(ctx, id, tenantID)
}

// ════════════════════════════════════════════════════════════════════
// Login UseCase — برای POS terminal
// ════════════════════════════════════════════════════════════════════

// JWTGenerator واسط (در container با pkg/jwt پیاده می‌شود)
type JWTGenerator interface {
	GenerateCashierToken(cashierID, tenantID uuid.UUID, ttl time.Duration) (string, error)
}

type LoginInput struct {
	TenantID    uuid.UUID
	DisplayCode string
	PIN         string
}

type LoginOutput struct {
	Token       string
	Cashier     *domain.Cashier
	ExpiresAt   time.Time
}

type LoginUseCase struct {
	cashiers domain.CashierRepository
	jwt      JWTGenerator
	ttl      time.Duration
}

func NewLoginUseCase(cashiers domain.CashierRepository, jwt JWTGenerator) *LoginUseCase {
	return &LoginUseCase{
		cashiers: cashiers,
		jwt:      jwt,
		ttl:      12 * time.Hour, // یک شیفت کاری معمولی
	}
}

func (uc *LoginUseCase) Execute(
	ctx context.Context, in LoginInput,
) (*LoginOutput, error) {
	in.DisplayCode = strings.TrimSpace(in.DisplayCode)
	in.PIN = strings.TrimSpace(in.PIN)
	if in.DisplayCode == "" || in.PIN == "" {
		return nil, apperror.New("INVALID_LOGIN",
			"کد و PIN صندوقدار الزامی است", 400)
	}

	// rate-limiting در آینده اضافه می‌شود
	c, err := uc.cashiers.GetByDisplayCode(ctx, in.TenantID, in.DisplayCode)
	if err != nil {
		return nil, err
	}
	if !c.IsActive {
		return nil, apperror.New("CASHIER_INACTIVE",
			"این صندوقدار غیرفعال است", 403)
	}

	// چک PIN
	if err := bcrypt.CompareHashAndPassword(
		[]byte(c.PINHash), []byte(in.PIN),
	); err != nil {
		return nil, apperror.New("INVALID_PIN",
			"کد یا PIN نادرست است", 401)
	}

	// last_login_at آپدیت — non-fatal
	_ = uc.cashiers.UpdateLastLogin(ctx, c.ID)

	// JWT
	tok, err := uc.jwt.GenerateCashierToken(c.ID, c.TenantID, uc.ttl)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	return &LoginOutput{
		Token:     tok,
		Cashier:   c,
		ExpiresAt: time.Now().Add(uc.ttl),
	}, nil
}
