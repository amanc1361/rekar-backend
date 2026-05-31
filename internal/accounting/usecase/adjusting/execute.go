// Package adjusting — Execute Adjusting Entry
//
// منطق Execute:
//   1. تعدیل را در وضعیت pending پیدا می‌کند
//   2. یک سند journal با Source=auto می‌سازد (draft)
//   3. سند را به temp و سپس final ارتقا می‌دهد
//   4. وضعیت تعدیل را به executed تغییر می‌دهد و adjustment_entry_id را ذخیره می‌کند
//
// برای تعدیلات تقسیمی (schedules)، هر مرحله جداگانه executed می‌شود
// با ساخت سند جداگانه.

package adjusting

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ExecuteUseCase struct {
	adjRepo     domain.AdjustingEntryRepository
	createDraft *journal.CreateDraftUseCase
	postFinal   *journal.PostFinalUseCase
	promoteTemp *journal.PromoteToTempUseCase
}

func NewExecuteUseCase(
	adj domain.AdjustingEntryRepository,
	createDraft *journal.CreateDraftUseCase,
	promoteTemp *journal.PromoteToTempUseCase,
	postFinal *journal.PostFinalUseCase,
) *ExecuteUseCase {
	return &ExecuteUseCase{
		adjRepo:     adj,
		createDraft: createDraft,
		postFinal:   postFinal,
		promoteTemp: promoteTemp,
	}
}

// Execute اجرای یک تعدیل و ساخت سند نهایی
func (uc *ExecuteUseCase) Execute(
	ctx context.Context,
	tenantID, adjID, userID uuid.UUID,
) (*domain.JournalEntry, error) {
	// 1) دریافت تعدیل
	adj, err := uc.adjRepo.GetByID(ctx, tenantID, adjID)
	if err != nil {
		return nil, err
	}
	if adj.Status != domain.AdjStatusPending {
		return nil, apperror.New("NOT_PENDING",
			fmt.Sprintf("تعدیل در وضعیت %s است (انتظار: pending)", adj.Status), 409)
	}

	// 2) ساخت سند draft
	description := fmt.Sprintf("تعدیل پایان دوره — %s: %s",
		domain.AdjustmentTypeLabel(adj.AdjustmentType), adj.Title)

	in := &domain.CreateJournalInput{
		TenantID:     tenantID,
		FiscalYearID: adj.FiscalYearID,
		EntryDate:    adj.AdjustmentDate,
		Description:  description,
		Source:       domain.SourceAuto,
		SourceRef:    &adj.ID,
		Lines: []domain.CreateLineInput{
			{
				AccountID:   adj.DebitAccountID,
				Description: adj.Title,
				Debit:       adj.TotalAmount,
			},
			{
				AccountID:   adj.CreditAccountID,
				Description: adj.Title,
				Credit:      adj.TotalAmount,
			},
		},
	}

	entry, err := uc.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, fmt.Errorf("create adjustment journal: %w", err)
	}

	// 3) ارتقا به temp سپس final
	if err := uc.promoteTemp.Execute(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, fmt.Errorf("promote to temp: %w", err)
	}
	if err := uc.postFinal.Execute(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, fmt.Errorf("post final: %w", err)
	}

	// 4) به‌روزرسانی وضعیت تعدیل
	if err := uc.adjRepo.SetExecuted(ctx, tenantID, adjID, entry.ID); err != nil {
		return nil, err
	}

	return entry, nil
}
