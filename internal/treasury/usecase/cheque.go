package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/treasury/domain"
	"github.com/saas-accounting/backend/internal/treasury/posting"
)

// ── Cheque Use Case ─────────────────────────────────────────

type ChequeUseCase struct {
	repo     domain.ChequeRepository
	posting  *posting.Engine
}

func NewChequeUseCase(r domain.ChequeRepository, p *posting.Engine) *ChequeUseCase {
	return &ChequeUseCase{repo: r, posting: p}
}

// Create — ثبت چک جدید با وضعیت اولیه بر اساس direction
func (uc *ChequeUseCase) Create(ctx context.Context, in *domain.CreateChequeInput) (*domain.Cheque, error) {
	if strings.TrimSpace(in.ChequeNumber) == "" {
		return nil, apperror.New("INVALID_INPUT", "شماره چک الزامی است", 400)
	}
	if strings.TrimSpace(in.PayerName) == "" {
		return nil, apperror.New("INVALID_INPUT", "نام صاحب چک الزامی است", 400)
	}
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ چک باید بزرگ‌تر از صفر باشد", 400)
	}

	// Status اولیه بر اساس direction
	var initialStatus domain.ChequeStatus
	if in.Direction == domain.ChequeReceived {
		initialStatus = domain.ChequeInHand
	} else {
		initialStatus = domain.ChequeDrafted
	}

	return uc.repo.Create(ctx, in, initialStatus)
}

func (uc *ChequeUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.Cheque, error) {
	return uc.repo.GetByID(ctx, id, tenantID)
}

func (uc *ChequeUseCase) List(ctx context.Context, f *domain.ListChequesFilter) ([]*domain.Cheque, int64, error) {
	return uc.repo.List(ctx, f)
}

func (uc *ChequeUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.repo.Delete(ctx, id, tenantID)
}

// ── State transitions for RECEIVED cheques ─────────────────────

// Deposit — سپرده‌گذاری چک دریافتی به بانک
// in_hand → deposited
func (uc *ChequeUseCase) Deposit(
	ctx context.Context,
	id, tenantID, bankAccountID, fyID, userID uuid.UUID,
	depositDate time.Time,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeReceived {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک دریافتی قابل اجراست", 400)
	}
	if c.Status != domain.ChequeInHand {
		return nil, apperror.New("INVALID_STATUS", "وضعیت چک باید «در دست» باشد", 400)
	}

	// Post journal entry
	journalID, err := uc.posting.PostChequeDeposit(ctx, c, bankAccountID, fyID, userID)
	if err != nil {
		return nil, err
	}

	fields := map[string]any{
		"deposited_to_account_id": bankAccountID,
		"deposited_at":            depositDate,
		"journal_entry_id":        *journalID,
	}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeDeposited, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// Clear — وصول چک دریافتی
// in_hand یا deposited → cleared
func (uc *ChequeUseCase) Clear(
	ctx context.Context,
	id, tenantID uuid.UUID,
	clearedDate time.Time,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeReceived {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک دریافتی قابل اجراست", 400)
	}
	if c.Status != domain.ChequeInHand && c.Status != domain.ChequeDeposited {
		return nil, apperror.New("INVALID_STATUS", "چک باید در دست یا سپرده‌شده باشد", 400)
	}

	fields := map[string]any{
		"cleared_at":   time.Now(),
		"cleared_date": clearedDate,
	}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeCleared, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// Bounce — برگشت چک دریافتی
func (uc *ChequeUseCase) Bounce(
	ctx context.Context,
	id, tenantID, customerAccountID, fyID, userID uuid.UUID,
	bouncedDate time.Time,
	reason string,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeReceived {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک دریافتی قابل اجراست", 400)
	}
	if c.Status != domain.ChequeInHand && c.Status != domain.ChequeDeposited {
		return nil, apperror.New("INVALID_STATUS", "چک باید در دست یا سپرده باشد", 400)
	}

	// Post bounce journal entry
	journalID, err := uc.posting.PostChequeBounce(ctx, c, customerAccountID, fyID, userID)
	if err != nil {
		return nil, err
	}

	fields := map[string]any{
		"bounced_at":              bouncedDate,
		"bounce_reason":           reason,
		"bounce_journal_entry_id": *journalID,
	}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeBounced, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// ReturnToPayer — برگرداندن چک به صاحب آن (نگرفتن وجه)
func (uc *ChequeUseCase) ReturnToPayer(
	ctx context.Context,
	id, tenantID uuid.UUID,
	notes string,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeReceived {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک دریافتی قابل اجراست", 400)
	}
	if c.Status != domain.ChequeInHand {
		return nil, apperror.New("INVALID_STATUS", "چک باید در دست باشد", 400)
	}
	fields := map[string]any{"notes": notes}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeReturnedToPayer, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// ── State transitions for ISSUED cheques ────────────────────────

// Issue — صدور چک (تحویل به طرف مقابل)
// drafted → issued
func (uc *ChequeUseCase) Issue(
	ctx context.Context,
	id, tenantID uuid.UUID,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeIssued {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک صادره قابل اجراست", 400)
	}
	if c.Status != domain.ChequeDrafted {
		return nil, apperror.New("INVALID_STATUS", "چک باید پیش‌نویس باشد", 400)
	}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeIssuedSt, map[string]any{}); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// Pay — پرداخت چک صادره (از حساب ما کسر شد)
func (uc *ChequeUseCase) Pay(
	ctx context.Context,
	id, tenantID uuid.UUID,
	paidDate time.Time,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeIssued {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک صادره قابل اجراست", 400)
	}
	if c.Status != domain.ChequeIssuedSt {
		return nil, apperror.New("INVALID_STATUS", "چک باید صادرشده باشد", 400)
	}
	fields := map[string]any{
		"cleared_at":   time.Now(),
		"cleared_date": paidDate,
	}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequePaid, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// BounceIssued — برگشت چک صادره (عدم موجودی)
func (uc *ChequeUseCase) BounceIssued(
	ctx context.Context,
	id, tenantID uuid.UUID,
	bouncedDate time.Time,
	reason string,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeIssued {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک صادره قابل اجراست", 400)
	}
	if c.Status != domain.ChequeIssuedSt {
		return nil, apperror.New("INVALID_STATUS", "چک باید صادرشده باشد", 400)
	}
	fields := map[string]any{
		"bounced_at":    bouncedDate,
		"bounce_reason": reason,
	}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeBounced, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}

// Cancel — ابطال چک
func (uc *ChequeUseCase) Cancel(
	ctx context.Context,
	id, tenantID uuid.UUID,
	reason string,
) (*domain.Cheque, error) {
	c, err := uc.repo.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if c.Direction != domain.ChequeIssued {
		return nil, apperror.New("INVALID_DIRECTION", "این عملیات فقط روی چک صادره قابل اجراست", 400)
	}
	if c.Status != domain.ChequeDrafted && c.Status != domain.ChequeIssuedSt {
		return nil, apperror.New("INVALID_STATUS", "چک باید پیش‌نویس یا صادرشده باشد", 400)
	}
	fields := map[string]any{"notes": reason}
	if err := uc.repo.UpdateStatus(ctx, id, domain.ChequeCancelled, fields); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, id, tenantID)
}
