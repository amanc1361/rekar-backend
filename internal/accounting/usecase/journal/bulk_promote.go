package journal

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ─── تبدیل گروهی وضعیت اسناد ──────────────────────────────────────
//
// اسناد پیش‌نویس (draft) را به‌صورت دسته‌ای به وضعیت موقت (temp) یا
// نهایی (final) می‌برد. می‌توان بر اساس بازه‌ی شماره سند یا تاریخ فیلتر کرد.

// BulkPromoteUseCase — تبدیل گروهی وضعیت اسناد
type BulkPromoteUseCase struct {
	journals    domain.JournalRepository
	promoteTemp *PromoteToTempUseCase
	postFinal   *PostFinalUseCase
}

func NewBulkPromoteUseCase(
	journals domain.JournalRepository,
	promoteTemp *PromoteToTempUseCase,
	postFinal *PostFinalUseCase,
) *BulkPromoteUseCase {
	return &BulkPromoteUseCase{journals: journals, promoteTemp: promoteTemp, postFinal: postFinal}
}

// BulkPromoteInput — پارامترهای تبدیل گروهی
type BulkPromoteInput struct {
	FiscalYearID uuid.UUID
	Target       domain.JournalStatus // مقصد: temp یا final
	FromNumber   *int                 // از شماره سند (اختیاری)
	ToNumber     *int                 // تا شماره سند (اختیاری)
	FromDate     *time.Time           // از تاریخ (اختیاری)
	ToDate       *time.Time           // تا تاریخ (اختیاری)
	// EntryIDs — اسناد انتخاب‌شده؛ اگر داده شود جای بازه‌ها را می‌گیرد
	EntryIDs []uuid.UUID
}

// BulkPromoteResult — نتیجه
type BulkPromoteResult struct {
	Total     int                `json:"total"`     // کل اسناد در محدوده
	Promoted  int                `json:"promoted"`  // موفق
	Skipped   int                `json:"skipped"`   // رد (مثلاً قبلاً final)
	Failed    int                `json:"failed"`    // خطا
	Errors    []BulkPromoteError `json:"errors"`
}

type BulkPromoteError struct {
	DocumentNumber int    `json:"document_number"`
	Message        string `json:"message"`
}

// Execute — اسناد draft را در محدوده‌ی مشخص به مقصد می‌برد.
func (uc *BulkPromoteUseCase) Execute(
	ctx context.Context,
	tenantID, userID uuid.UUID,
	in BulkPromoteInput,
) (*BulkPromoteResult, error) {
	if in.Target != domain.StatusTemp && in.Target != domain.StatusFinal {
		return nil, apperror.New("INVALID_TARGET",
			"مقصد باید «موقت» یا «نهایی» باشد", 400)
	}

	result := &BulkPromoteResult{Errors: []BulkPromoteError{}}

	// وضعیت‌های مبدأ بسته به مقصد:
	//   مقصد «موقت»  → فقط پیش‌نویس‌ها (draft → temp)
	//   مقصد «نهایی» → هم پیش‌نویس‌ها (draft → temp → final) و هم موقت‌ها (temp → final)
	sourceStatuses := []domain.JournalStatus{domain.StatusDraft}
	if in.Target == domain.StatusFinal {
		sourceStatuses = []domain.JournalStatus{domain.StatusDraft, domain.StatusTemp}
	}

	// جمع‌آوری اسناد در وضعیت‌های مبدأ
	entries := []*domain.JournalEntry{}
	if len(in.EntryIDs) > 0 {
		// اسناد انتخاب‌شده در فهرست: فقط آن‌هایی که در سال مالی و وضعیت مبدأ مجازند
		allowed := map[domain.JournalStatus]bool{}
		for _, st := range sourceStatuses {
			allowed[st] = true
		}
		for _, id := range in.EntryIDs {
			e, err := uc.journals.GetByID(ctx, tenantID, id)
			if err != nil {
				result.Errors = append(result.Errors, BulkPromoteError{Message: "سند " + id.String()[:8] + " پیدا نشد"})
				continue
			}
			if e.FiscalYearID == in.FiscalYearID && allowed[e.Status] && e.DeletedAt == nil {
				entries = append(entries, e)
			}
		}
	}
	for i := range sourceStatuses {
		if len(in.EntryIDs) > 0 {
			break
		}
		st := sourceStatuses[i]
		filter := domain.JournalFilter{
			FiscalYearID: &in.FiscalYearID,
			Status:       &st,
			FromDate:     in.FromDate,
			ToDate:       in.ToDate,
		}
		page := 1
		perPage := 200
		for {
			batch, total, err := uc.journals.List(ctx, tenantID, filter, page, perPage)
			if err != nil {
				return nil, err
			}
			entries = append(entries, batch...)
			if int64(page*perPage) >= total || len(batch) == 0 {
				break
			}
			page++
			if page > 100 { // محافظ
				break
			}
		}
	}

	// فیلتر شماره سند (در حافظه، چون filter شماره ندارد)
	for _, e := range entries {
		if in.FromNumber != nil && e.DocumentNumber < *in.FromNumber {
			continue
		}
		if in.ToNumber != nil && e.DocumentNumber > *in.ToNumber {
			continue
		}
		result.Total++

		// اگر سند پیش‌نویس است، اول به موقت ببر
		if e.Status == domain.StatusDraft {
			if err := uc.promoteTemp.Execute(ctx, tenantID, e.ID, userID); err != nil {
				result.Failed++
				result.Errors = append(result.Errors, BulkPromoteError{
					DocumentNumber: e.DocumentNumber, Message: err.Error(),
				})
				continue
			}
		}
		// اگر مقصد نهایی است، از موقت به نهایی ببر
		if in.Target == domain.StatusFinal {
			if err := uc.postFinal.Execute(ctx, tenantID, e.ID, userID); err != nil {
				result.Failed++
				result.Errors = append(result.Errors, BulkPromoteError{
					DocumentNumber: e.DocumentNumber,
					Message:        "نهایی نشد: " + err.Error(),
				})
				continue
			}
		}
		result.Promoted++
	}

	return result, nil
}
