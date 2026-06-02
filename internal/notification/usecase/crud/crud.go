// Package crud — CRUD برای notifications و alert_rules
package crud

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/notification/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo domain.Repository
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

// ── Notifications ───────────────────────────────────────────────

// CreateUserNotification — یک اعلان شخصی برای کاربر مشخص
func (uc *UseCase) CreateUserNotification(
	ctx context.Context, in *domain.CreateNotificationInput,
) (*domain.Notification, error) {
	if in.UserID == nil {
		return nil, apperror.New("MISSING_USER", "user_id الزامی است", 400)
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, apperror.New("MISSING_TITLE", "عنوان اعلان الزامی است", 400)
	}
	return uc.repo.Create(ctx, in)
}

// CreateTenantNotification — اعلان tenant-wide
func (uc *UseCase) CreateTenantNotification(
	ctx context.Context, in *domain.CreateNotificationInput,
) (*domain.Notification, error) {
	in.UserID = nil
	if strings.TrimSpace(in.Title) == "" {
		return nil, apperror.New("MISSING_TITLE", "عنوان اعلان الزامی است", 400)
	}
	return uc.repo.Create(ctx, in)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.NotificationListFilters,
) ([]*domain.Notification, error) {
	return uc.repo.List(ctx, tenantID, filters)
}

func (uc *UseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Notification, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *UseCase) CountUnread(
	ctx context.Context, tenantID, userID uuid.UUID,
) (int, error) {
	return uc.repo.CountUnread(ctx, tenantID, userID)
}

func (uc *UseCase) MarkRead(ctx context.Context, notificationID, userID uuid.UUID) error {
	return uc.repo.MarkRead(ctx, notificationID, userID)
}

func (uc *UseCase) MarkAllRead(ctx context.Context, tenantID, userID uuid.UUID) error {
	return uc.repo.MarkAllRead(ctx, tenantID, userID)
}

// ── Alert Rules ─────────────────────────────────────────────────

func (uc *UseCase) CreateRule(
	ctx context.Context, in *domain.CreateAlertRuleInput,
) (*domain.AlertRule, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("MISSING_NAME", "نام قانون الزامی است", 400)
	}
	// validate rule_type → params
	if err := validateRuleParams(in.RuleType, in.Params); err != nil {
		return nil, err
	}
	if in.Schedule == "" {
		in.Schedule = domain.ScheduleDaily
	}
	return uc.repo.CreateRule(ctx, in)
}

func (uc *UseCase) UpdateRule(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAlertRuleInput,
) (*domain.AlertRule, error) {
	// validate
	rule, err := uc.repo.GetRule(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if err := validateRuleParams(rule.RuleType, in.Params); err != nil {
		return nil, err
	}
	return uc.repo.UpdateRule(ctx, tenantID, id, in)
}

func (uc *UseCase) DeleteRule(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteRule(ctx, tenantID, id)
}

func (uc *UseCase) ListRules(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.AlertRule, error) {
	return uc.repo.ListRules(ctx, tenantID)
}

func (uc *UseCase) GetRule(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.AlertRule, error) {
	return uc.repo.GetRule(ctx, tenantID, id)
}

// ── Helpers ─────────────────────────────────────────────────────

func validateRuleParams(ruleType domain.RuleType, params json.RawMessage) error {
	if len(params) == 0 || string(params) == "{}" || string(params) == "null" {
		// some rules require params, some don't
		switch ruleType {
		case domain.RuleChequeDueSoon, domain.RuleBudgetOverrun, domain.RuleOpenEntriesAged:
			return apperror.New("MISSING_PARAMS",
				"این نوع قانون نیازمند پارامتر است", 400)
		}
		return nil
	}

	switch ruleType {
	case domain.RuleChequeDueSoon:
		var p domain.ChequeDueSoonParams
		if err := json.Unmarshal(params, &p); err != nil {
			return apperror.New("INVALID_PARAMS", "params نامعتبر: "+err.Error(), 400)
		}
		if p.DaysAhead < 1 || p.DaysAhead > 90 {
			return apperror.New("INVALID_PARAMS", "days_ahead باید بین ۱ تا ۹۰ باشد", 400)
		}
	case domain.RuleBudgetOverrun:
		var p domain.BudgetOverrunParams
		if err := json.Unmarshal(params, &p); err != nil {
			return apperror.New("INVALID_PARAMS", "params نامعتبر", 400)
		}
		if p.ThresholdPct < 50 || p.ThresholdPct > 200 {
			return apperror.New("INVALID_PARAMS", "threshold_pct باید بین ۵۰ تا ۲۰۰ باشد", 400)
		}
	case domain.RuleOpenEntriesAged:
		var p domain.OpenEntriesAgedParams
		if err := json.Unmarshal(params, &p); err != nil {
			return apperror.New("INVALID_PARAMS", "params نامعتبر", 400)
		}
		if p.AgedDays < 1 || p.AgedDays > 365 {
			return apperror.New("INVALID_PARAMS", "aged_days باید بین ۱ تا ۳۶۵ باشد", 400)
		}
	}
	return nil
}

// CalcNextRun — زمان اجرای بعدی per schedule
func CalcNextRun(schedule domain.Schedule, now time.Time) *time.Time {
	switch schedule {
	case domain.ScheduleDaily:
		// فردا همین ساعت
		next := now.Add(24 * time.Hour)
		return &next
	case domain.ScheduleWeekly:
		next := now.Add(7 * 24 * time.Hour)
		return &next
	case domain.ScheduleOnEvent:
		return nil // event-driven, not scheduled
	default:
		return nil
	}
}
