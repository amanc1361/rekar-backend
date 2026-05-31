// Package adjusting — Reverse Adjusting Entry
//
// منطق Reverse:
//   1. تعدیل را در وضعیت executed پیدا می‌کند
//   2. یک سند journal معکوس می‌سازد (debit/credit جابجا)
//   3. تاریخ سند معکوس = reverse_date (معمولاً ابتدای دوره بعد)
//   4. وضعیت تعدیل را به reversed تغییر می‌دهد
//
// این برای تعدیلات با auto_reverse=true استفاده می‌شود
// (مثلاً هزینه معوق که باید در ابتدای دوره بعد معکوس شود)

package adjusting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ReverseUseCase struct {
	adjRepo     domain.AdjustingEntryRepository
	fiscalYears domain.FiscalYearRepository
	createDraft *journal.CreateDraftUseCase
	postFinal   *journal.PostFinalUseCase
	promoteTemp *journal.PromoteToTempUseCase
}

func NewReverseUseCase(
	adj domain.AdjustingEntryRepository,
	fy domain.FiscalYearRepository,
	createDraft *journal.CreateDraftUseCase,
	promoteTemp *journal.PromoteToTempUseCase,
	postFinal *journal.PostFinalUseCase,
) *ReverseUseCase {
	return &ReverseUseCase{
		adjRepo: adj, fiscalYears: fy,
		createDraft: createDraft,
		postFinal:   postFinal,
		promoteTemp: promoteTemp,
	}
}

func (uc *ReverseUseCase) Execute(
	ctx context.Context,
	tenantID, adjID, userID uuid.UUID,
	reverseDate *time.Time, // اختیاری — اگر nil، از خود تعدیل می‌خواند
) (*domain.JournalEntry, error) {
	// 1) دریافت تعدیل
	adj, err := uc.adjRepo.GetByID(ctx, tenantID, adjID)
	if err != nil {
		return nil, err
	}
	if adj.Status != domain.AdjStatusExecuted {
		return nil, apperror.New("NOT_EXECUTED",
			"تعدیل ابتدا باید executed باشد", 409)
	}

	// 2) تاریخ معکوس
	var rDate time.Time
	if reverseDate != nil {
		rDate = *reverseDate
	} else if adj.ReverseDate != nil {
		rDate = *adj.ReverseDate
	} else {
		return nil, apperror.New("NO_REVERSE_DATE",
			"تاریخ معکوس مشخص نیست", 400)
	}

	// 3) پیدا کردن FY مناسب برای reverse_date
	// چون ممکن است reverse_date در سال مالی بعد باشد
	allFys, err := uc.fiscalYears.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var fy *domain.FiscalYear
	for _, f := range allFys {
		// reverse_date باید بین start_date و end_date باشد (شامل دو طرف)
		if !rDate.Before(f.StartDate) && !rDate.After(f.EndDate) {
			fy = f
			break
		}
	}
	if fy == nil {
		return nil, apperror.New("FY_NOT_FOUND_FOR_REVERSE",
			fmt.Sprintf("سال مالی برای تاریخ %s یافت نشد", rDate.Format("2006-01-02")), 400)
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return nil, apperror.New("FY_CLOSED",
			"سند معکوس در سال مالی بسته/بایگانی قابل ثبت نیست", 400)
	}

	// 4) ساخت سند معکوس (debit↔credit)
	description := fmt.Sprintf("معکوس تعدیل — %s: %s",
		domain.AdjustmentTypeLabel(adj.AdjustmentType), adj.Title)

	in := &domain.CreateJournalInput{
		TenantID:     tenantID,
		FiscalYearID: fy.ID,
		EntryDate:    rDate,
		Description:  description,
		Source:       domain.SourceReversal,
		SourceRef:    &adj.ID,
		Lines: []domain.CreateLineInput{
			{
				AccountID:   adj.CreditAccountID, // قبلاً credit بود، حالا debit
				Description: adj.Title,
				Debit:       adj.TotalAmount,
			},
			{
				AccountID:   adj.DebitAccountID, // قبلاً debit بود، حالا credit
				Description: adj.Title,
				Credit:      adj.TotalAmount,
			},
		},
	}

	entry, err := uc.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, fmt.Errorf("create reversal journal: %w", err)
	}

	if err := uc.promoteTemp.Execute(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, fmt.Errorf("promote to temp: %w", err)
	}
	if err := uc.postFinal.Execute(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, fmt.Errorf("post final: %w", err)
	}

	if err := uc.adjRepo.SetReversed(ctx, tenantID, adjID, entry.ID); err != nil {
		return nil, err
	}

	return entry, nil
}
