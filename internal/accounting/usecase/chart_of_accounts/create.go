package chart_of_accounts

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CreateUseCase — تعریف سرفصل توسط کاربر در کدینگ چهارسطحی.
//
// قواعد (مشخصات مالک محصول):
//   - گروه‌ها ثابت‌اند؛ سرفصل بدون والد ساخته نمی‌شود.
//   - زیر گروه ← کل: کد = کد گروه + دو رقم؛ atr (ماهیت) الزامی؛ قابل ثبت نیست.
//   - زیر کل ← معین: کد = کد کل + دو رقم؛ قابل ثبت؛ ماهیت ندارد؛ انواع
//     تفصیلی مجاز همراهش ذخیره می‌شود.
//   - زیر معین سرفصلی ساخته نمی‌شود؛ سطح چهارم (تفصیلی) موجودیت جداست.
//   - ساخته‌ی کاربر: rsv = false.
//
// نوع حساب و ماهیت داخلی از والد استنتاج می‌شوند، نه از ورودی؛ پس هیچ
// فرمی نمی‌تواند سرفصل ناسازگار با گروهش بسازد.
type CreateUseCase struct {
	accounts domain.AccountRepository
	tafsilis domain.TafsiliRepository
	audit    domain.AuditLogRepository
}

func NewCreateUseCase(
	accounts domain.AccountRepository,
	tafsilis domain.TafsiliRepository,
	audit domain.AuditLogRepository,
) *CreateUseCase {
	return &CreateUseCase{accounts: accounts, tafsilis: tafsilis, audit: audit}
}

func (uc *CreateUseCase) Execute(
	ctx context.Context,
	in *domain.CreateAccountInput,
	userID uuid.UUID,
) (*domain.LedgerAccount, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "شرح سرفصل الزامی است", 400)
	}
	if in.ParentID == nil {
		return nil, apperror.New("GROUPS_FIXED", "گروه‌های حساب ثابت‌اند؛ سرفصل جدید را زیر یک گروه یا کل تعریف کنید", 400)
	}
	parent, err := uc.accounts.GetByID(ctx, in.TenantID, *in.ParentID)
	if err != nil {
		return nil, apperror.New("PARENT_NOT_FOUND", "حساب والد یافت نشد", 400)
	}

	isMoen, err := PrepareChild(parent, in)
	if err != nil {
		return nil, err
	}

	// کد: خالی = بعدی خودکار؛ داده‌شده = باید «کد والد + دو رقم» باشد
	if in.Code == "" {
		if in.Code, err = uc.accounts.NextChildCode(ctx, in.TenantID, in.ParentID); err != nil {
			return nil, err
		}
	} else if !validChildCode(parent.Code, in.Code) {
		return nil, apperror.New("INVALID_CODE",
			"کد باید با کد والد ("+parent.Code+") شروع شود و دو رقم بعد از آن داشته باشد", 400)
	}
	if existing, err := uc.accounts.GetByCode(ctx, in.TenantID, in.Code); err == nil && existing != nil {
		return nil, apperror.New("ACCOUNT_CODE_DUPLICATE", "سرفصلی با این کد قبلاً ثبت شده است", 409)
	}

	in.IsSystem = false
	in.Rsv = false // ساخته‌ی کاربر
	in.RequiredDimensions = []string{}
	in.AllowedDimensions = []string{}
	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}

	created, err := uc.accounts.Create(ctx, in)
	if err != nil {
		return nil, err
	}
	if isMoen && len(in.TafsiliTypes) > 0 {
		if err := uc.tafsilis.SetMoenTypes(ctx, in.TenantID, created.ID, in.TafsiliTypes); err != nil {
			return nil, err
		}
	}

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

// validChildCode — «کد والد + دو رقم»
func validChildCode(parentCode, code string) bool {
	if len(code) != len(parentCode)+2 || !strings.HasPrefix(code, parentCode) {
		return false
	}
	for _, c := range code[len(parentCode):] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// PrepareChild — قواعد سرفصل تازه زیر والدش (کل زیر گروه، معین زیر کل)؛ مشترک
// میان فرم و ورود از اکسل تا سرفصل ساخته‌شده از هر دو راه یکسان باشد.
// نوع، ماهیت، قابلیت ثبت و انواع تفصیلی را روی in تعیین می‌کند.
func PrepareChild(parent *domain.LedgerAccount, in *domain.CreateAccountInput) (bool, error) {
	isMoen := false
	switch parent.Level {
	case 0: // کل زیر گروه
		if in.Atr == nil || *in.Atr < 1 || *in.Atr > 3 {
			return false, apperror.New("ATR_REQUIRED",
				"ماهیت سرفصل کل را مشخص کنید: بدون ماهیت، مانده بدهکار یا مانده بستانکار", 400)
		}
		in.AccountType = parent.AccountType
		switch *in.Atr {
		case 2:
			in.Nature = domain.NatureDebit
		case 3:
			in.Nature = domain.NatureCredit
		default:
			in.Nature = parent.Nature
		}
		in.IsPostable = false
		in.TafsiliTypes = nil
	case 1: // معین زیر کل
		isMoen = true
		in.Atr = nil // معین ماهیت ندارد؛ ماهیت در سطح کل است
		in.AccountType = parent.AccountType
		in.Nature = parent.Nature // کپی داخلی برای محاسبات گزارش
		in.IsPostable = true
	default:
		return false, apperror.New("MOEN_HAS_NO_CHILDREN",
			"زیر معین سرفصلی ساخته نمی‌شود؛ تفصیلی را از بخش تفصیلی تعریف کنید", 400)
	}

	in.IsSystem = false
	in.Rsv = false
	in.RequiredDimensions = []string{}
	in.AllowedDimensions = []string{}
	if in.CurrencyCode == "" {
		in.CurrencyCode = "IRR"
	}
	return isMoen, nil
}

// ValidChildCode — «کد والد + دو رقم»
func ValidChildCode(parentCode, code string) bool { return validChildCode(parentCode, code) }
