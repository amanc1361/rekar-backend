package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	"github.com/shopspring/decimal"
)

// ── Cash Box Use Case ─────────────────────────────────────────

type CashBoxUseCase struct {
	repo domain.CashBoxRepository
}

func NewCashBoxUseCase(r domain.CashBoxRepository) *CashBoxUseCase {
	return &CashBoxUseCase{repo: r}
}

func (uc *CashBoxUseCase) Create(ctx context.Context, in *domain.CreateCashBoxInput) (*domain.CashBox, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_INPUT", "نام صندوق الزامی است", 400)
	}
	if in.Code == "" {
		code, _ := uc.repo.NextCode(ctx, in.TenantID)
		in.Code = code
	}
	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}
	return uc.repo.Create(ctx, in)
}

func (uc *CashBoxUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.CashBox, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *CashBoxUseCase) List(ctx context.Context, f *domain.ListCashBoxesFilter) ([]*domain.CashBox, error) {
	return uc.repo.List(ctx, f)
}

func (uc *CashBoxUseCase) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateCashBoxInput) (*domain.CashBox, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_INPUT", "نام صندوق الزامی است", 400)
	}
	return uc.repo.Update(ctx, id, tenantID, in)
}

func (uc *CashBoxUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.repo.Delete(ctx, id, tenantID)
}

func (uc *CashBoxUseCase) GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error) {
	return uc.repo.GetBalance(ctx, id, tenantID)
}

// ── Bank Account Use Case ─────────────────────────────────────

type BankAccountUseCase struct {
	repo domain.BankAccountRepository
}

func NewBankAccountUseCase(r domain.BankAccountRepository) *BankAccountUseCase {
	return &BankAccountUseCase{repo: r}
}

func (uc *BankAccountUseCase) Create(ctx context.Context, in *domain.CreateBankAccountInput) (*domain.BankAccount, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("INVALID_INPUT", "نام حساب الزامی است", 400)
	}
	if strings.TrimSpace(in.BankName) == "" {
		return nil, apperror.New("INVALID_INPUT", "نام بانک الزامی است", 400)
	}
	if strings.TrimSpace(in.AccountNumber) == "" {
		return nil, apperror.New("INVALID_INPUT", "شماره حساب الزامی است", 400)
	}
	if in.Code == "" {
		code, _ := uc.repo.NextCode(ctx, in.TenantID)
		in.Code = code
	}
	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}
	return uc.repo.Create(ctx, in)
}

func (uc *BankAccountUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.BankAccount, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *BankAccountUseCase) List(ctx context.Context, f *domain.ListBankAccountsFilter) ([]*domain.BankAccount, error) {
	return uc.repo.List(ctx, f)
}

func (uc *BankAccountUseCase) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdateBankAccountInput) (*domain.BankAccount, error) {
	return uc.repo.Update(ctx, id, tenantID, in)
}

func (uc *BankAccountUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.repo.Delete(ctx, id, tenantID)
}

func (uc *BankAccountUseCase) GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error) {
	return uc.repo.GetBalance(ctx, id, tenantID)
}

// ── Settings Use Case ─────────────────────────────────────────

type SettingsUseCase struct {
	repo domain.TreasurySettingsRepository
}

func NewSettingsUseCase(r domain.TreasurySettingsRepository) *SettingsUseCase {
	return &SettingsUseCase{repo: r}
}

func (uc *SettingsUseCase) Get(ctx context.Context, tenantID uuid.UUID) (*domain.TreasurySettings, error) {
	return uc.repo.Get(ctx, tenantID)
}

func (uc *SettingsUseCase) Update(ctx context.Context, s *domain.TreasurySettings) error {
	return uc.repo.Upsert(ctx, s)
}

// ── Cheque Book Use Case ─────────────────────────────────────

type ChequeBookUseCase struct {
	repo domain.ChequeBookRepository
}

func NewChequeBookUseCase(r domain.ChequeBookRepository) *ChequeBookUseCase {
	return &ChequeBookUseCase{repo: r}
}

func (uc *ChequeBookUseCase) Create(ctx context.Context, in *domain.CreateChequeBookInput) (*domain.ChequeBook, error) {
	if in.StartNumber >= in.EndNumber {
		return nil, apperror.New("INVALID_RANGE", "شماره ابتدا باید کمتر از شماره انتها باشد", 400)
	}
	return uc.repo.Create(ctx, in)
}

func (uc *ChequeBookUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.ChequeBook, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *ChequeBookUseCase) ListByBank(ctx context.Context, tenantID, bankID uuid.UUID) ([]*domain.ChequeBook, error) {
	return uc.repo.ListByBank(ctx, tenantID, bankID)
}

func (uc *ChequeBookUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.repo.Delete(ctx, id, tenantID)
}
