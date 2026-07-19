// Package journal — Soft Delete Use Case
//
// حذف نرم یک سند حسابداری. این کار سند را فیزیکاً حذف نمی‌کند، فقط
// deleted_at را تنظیم می‌کند. در گزارش‌ها و دفاتر، سندهای حذف‌شده دیده
// نمی‌شوند ولی توسط ادمین قابل بازیابی هستند.
//
// محدودیت‌ها:
//   - دلیل حذف اجباری است (حداقل ۵ کاراکتر)
//   - سال مالی نباید بسته/بایگانی باشد
//   - سندهای سیستمی (closing/opening) با soft_delete قابل حذف نیستند
//     (برای آنها باید reopen سال مالی استفاده شود)

package journal

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SoftDeleteUseCase struct {
	journals    domain.JournalRepository
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
	compact     *CompactNumbersUseCase
}

func NewSoftDeleteUseCase(
	j domain.JournalRepository,
	f domain.FiscalYearRepository,
	a domain.AuditLogRepository,
	compact *CompactNumbersUseCase,
) *SoftDeleteUseCase {
	return &SoftDeleteUseCase{journals: j, fiscalYears: f, audit: a, compact: compact}
}

type SoftDeleteInput struct {
	TenantID uuid.UUID
	EntryID  uuid.UUID
	UserID   uuid.UUID
	Reason   string
	// Renumber اگر true باشد، پس از حذف، شماره‌گذاری اسناد سال مالی به‌صورت
	// پیوسته (بدون گپ) از نو محاسبه می‌شود.
	Renumber bool
}

// SoftDeleteResult نتیجه‌ی حذف نرم — در صورت درخواست renumber، خلاصه‌ی
// شماره‌گذاری مجدد را نیز شامل می‌شود.
type SoftDeleteResult struct {
	Deleted        bool           `json:"deleted"`
	RenumberResult *CompactResult `json:"renumber_result,omitempty"`
}

func (uc *SoftDeleteUseCase) Execute(ctx context.Context, in SoftDeleteInput) (*SoftDeleteResult, error) {
	// 1) دلیل اجباری
	reason := strings.TrimSpace(in.Reason)
	if len(reason) < 5 {
		return nil, apperror.New("REASON_REQUIRED",
			"دلیل حذف باید حداقل ۵ کاراکتر باشد", 400)
	}

	// 2) دریافت سند
	entry, err := uc.journals.GetByID(ctx, in.TenantID, in.EntryID)
	if err != nil {
		return nil, err
	}
	if entry.DeletedAt != nil {
		return nil, apperror.New("ALREADY_DELETED", "سند قبلاً حذف شده است", 409)
	}

	// 3) سندهای سیستمی قابل حذف نیستند
	if entry.Source == domain.SourceClosing || entry.Source == domain.SourceOpening {
		return nil, apperror.New("SYSTEM_ENTRY_NOT_DELETABLE",
			"سندهای سیستمی (اختتامیه/افتتاحیه) قابل حذف نیستند. برای حذف، سال مالی را بازکنید.", 400)
	}

	// 4) سال مالی نباید بسته/بایگانی باشد
	fy, err := uc.fiscalYears.GetByID(ctx, in.TenantID, entry.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return nil, apperror.New("FY_CLOSED",
			"حذف سند در سال مالی بسته یا بایگانی شده مجاز نیست", 400)
	}

	// 5) soft delete
	if err := uc.journals.SoftDelete(ctx, in.TenantID, in.EntryID, in.UserID, reason); err != nil {
		return nil, err
	}

	// 6) audit
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "journal_entry",
		EntityID:   in.EntryID,
		Action:     "soft_delete",
		UserID:     in.UserID,
		Before: map[string]any{
			"status":          string(entry.Status),
			"document_number": entry.DocumentNumber,
			"journal_number":  entry.JournalNumber,
		},
		Note: reason,
	})

	result := &SoftDeleteResult{Deleted: true}

	// 7) شماره‌گذاری مجدد پس از حذف (اختیاری) — گپِ ناشی از حذف را می‌بندد.
	//    best-effort: اگر شکست بخورد، حذف معتبر است و کاربر می‌تواند دستی فشرده‌سازی کند.
	if in.Renumber && uc.compact != nil {
		if cr, cErr := uc.compact.Execute(ctx, in.TenantID, entry.FiscalYearID, in.UserID); cErr == nil {
			result.RenumberResult = cr
		}
	}

	return result, nil
}
