package chart_of_accounts

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CreateUseCase ایجاد سرفصل توسط کاربر
type CreateUseCase struct {
	accounts domain.AccountRepository
	audit    domain.AuditLogRepository
}

func NewCreateUseCase(accounts domain.AccountRepository, audit domain.AuditLogRepository) *CreateUseCase {
	return &CreateUseCase{accounts: accounts, audit: audit}
}

// Execute
func (uc *CreateUseCase) Execute(
	ctx context.Context,
	in *domain.CreateAccountInput,
	userID uuid.UUID,
) (*domain.LedgerAccount, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام سرفصل الزامی است", 400)
	}

	// اگر code توسط کاربر داده نشده، خودکار محاسبه کن
	if in.Code == "" {
		nextCode, err := uc.accounts.NextChildCode(ctx, in.TenantID, in.ParentID)
		if err != nil {
			return nil, err
		}
		in.Code = nextCode
	}

	// چک یکتایی code
	if existing, err := uc.accounts.GetByCode(ctx, in.TenantID, in.Code); err == nil && existing != nil {
		return nil, apperror.New("ACCOUNT_CODE_DUPLICATE", "سرفصلی با این کد قبلاً ثبت شده است", 409)
	}

	// validation: parent باید وجود داشته باشد و سازگار باشد
	if in.ParentID != nil {
		parent, err := uc.accounts.GetByID(ctx, in.TenantID, *in.ParentID)
		if err != nil {
			return nil, apperror.New("PARENT_NOT_FOUND", "parent account not found", 400)
		}
		// تست همخوانی account_type
		dummy := &domain.LedgerAccount{AccountType: in.AccountType}
		if !dummy.CanBeChildOf(parent) {
			return nil, apperror.New("INVALID_PARENT_TYPE",
				"child account type does not match parent", 400)
		}
		// parent نباید postable باشد (اگر فرزند می‌گیرد)
		if parent.IsPostable {
			return nil, apperror.New("PARENT_IS_POSTABLE",
				"cannot add child to a postable account", 400)
		}
	}

	// nature پیش‌فرض از account_type
	if in.Nature == "" {
		switch in.AccountType {
		case domain.AccountTypeAsset, domain.AccountTypeExpense:
			in.Nature = domain.NatureDebit
		case domain.AccountTypeContraAsset, domain.AccountTypeContraRevenue:
			in.Nature = domain.NatureCredit
			if in.AccountType == domain.AccountTypeContraRevenue {
				in.Nature = domain.NatureDebit
			}
		default:
			in.Nature = domain.NatureCredit
		}
	}

	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}
	if in.RequiredDimensions == nil {
		in.RequiredDimensions = []string{}
	}
	if in.AllowedDimensions == nil {
		in.AllowedDimensions = []string{}
	}

	created, err := uc.accounts.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	// audit log
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "account",
		EntityID:   created.ID,
		Action:     "create",
		UserID:     userID,
		After:      map[string]any{"code": created.Code, "name": created.Name},
	})

	return created, nil
}
