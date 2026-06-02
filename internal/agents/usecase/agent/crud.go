// Package agent — مدیریت sales agents
package agent

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	repo domain.Repository
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

func (uc *UseCase) Create(ctx context.Context, in *domain.CreateAgentInput) (*domain.SalesAgent, error) {
	if strings.TrimSpace(in.Code) == "" {
		return nil, apperror.New("MISSING_CODE", "کد agent الزامی است", 400)
	}
	if strings.TrimSpace(in.FullName) == "" {
		return nil, apperror.New("MISSING_NAME", "نام agent الزامی است", 400)
	}
	if in.AgentType == "" {
		return nil, apperror.New("MISSING_TYPE", "نوع agent الزامی است", 400)
	}
	// validation per نوع
	switch in.AgentType {
	case domain.AgentVisitor, domain.AgentSalesRep, domain.AgentMarketer:
		// ok
	default:
		return nil, apperror.New("INVALID_TYPE", "نوع agent نامعتبر", 400)
	}
	// can_issue_invoices فقط برای visitor معنا دارد (sales_rep پیش‌فرض می‌تواند)
	// marketer نمی‌تواند مستقیم فاکتور صادر کند
	if in.AgentType == domain.AgentMarketer {
		in.CanIssueInvoices = false
	}
	// validity_months فقط برای marketer
	if in.AgentType != domain.AgentMarketer {
		in.MarketerValidityMonths = nil
	}
	if in.Status == "" {
		in.Status = domain.AgentActive
	}
	in.Code = strings.TrimSpace(in.Code)
	in.FullName = strings.TrimSpace(in.FullName)
	return uc.repo.CreateAgent(ctx, in)
}

func (uc *UseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesAgent, error) {
	return uc.repo.GetAgent(ctx, tenantID, id)
}

func (uc *UseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAgentInput,
) (*domain.SalesAgent, error) {
	if strings.TrimSpace(in.FullName) == "" {
		return nil, apperror.New("MISSING_NAME", "نام agent الزامی است", 400)
	}
	in.FullName = strings.TrimSpace(in.FullName)
	return uc.repo.UpdateAgent(ctx, tenantID, id, in)
}

func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteAgent(ctx, tenantID, id)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.AgentFilters,
) ([]*domain.SalesAgent, error) {
	return uc.repo.ListAgents(ctx, tenantID, filters)
}

// ── Commission Rules ────────────────────────────────────────────

func (uc *UseCase) UpsertRule(
	ctx context.Context, in *domain.UpsertRuleInput,
) (*domain.CommissionRule, error) {
	// validation
	switch in.Scope {
	case domain.ScopeAll, domain.ScopeCategory, domain.ScopeProduct, domain.ScopeCustomer:
		// ok
	default:
		return nil, apperror.New("INVALID_SCOPE", "scope نامعتبر", 400)
	}
	if in.Scope != domain.ScopeAll && in.ScopeID == nil {
		return nil, apperror.New("MISSING_SCOPE_ID", "scope_id برای این نوع scope الزامی است", 400)
	}
	if in.Scope == domain.ScopeAll {
		in.ScopeID = nil
	}
	if in.Base == "" {
		in.Base = domain.BaseNet
	}
	return uc.repo.UpsertRule(ctx, in)
}

func (uc *UseCase) DeleteRule(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteRule(ctx, tenantID, id)
}

func (uc *UseCase) ListRulesByAgent(
	ctx context.Context, tenantID, agentID uuid.UUID,
) ([]*domain.CommissionRule, error) {
	return uc.repo.ListRulesByAgent(ctx, tenantID, agentID)
}
