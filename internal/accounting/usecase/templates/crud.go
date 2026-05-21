package templates

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// CRUDUseCase همه عملیات CRUD برای قالب‌های سند
type CRUDUseCase struct {
	templates domain.TemplateRepository
	audit     domain.AuditLogRepository
}

func NewCRUDUseCase(templates domain.TemplateRepository, audit domain.AuditLogRepository) *CRUDUseCase {
	return &CRUDUseCase{templates: templates, audit: audit}
}

// Create
func (uc *CRUDUseCase) Create(
	ctx context.Context,
	in *domain.CreateTemplateInput,
	userID uuid.UUID,
) (*domain.EntryTemplate, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "template name is required", 400)
	}
	if len(in.TemplateData) < 2 {
		return nil, apperror.New("INVALID_TEMPLATE",
			"template must have at least 2 lines", 400)
	}

	// validate: همه side ها باید 'debit' یا 'credit' باشند
	for idx, line := range in.TemplateData {
		if line.Side != "debit" && line.Side != "credit" {
			return nil, apperror.New("INVALID_TEMPLATE_LINE",
				lineErr(idx, "side must be 'debit' or 'credit'"), 400)
		}
		if strings.TrimSpace(line.AccountCode) == "" {
			return nil, apperror.New("INVALID_TEMPLATE_LINE",
				lineErr(idx, "account_code is required"), 400)
		}
		if strings.TrimSpace(line.AmountExpr) == "" {
			return nil, apperror.New("INVALID_TEMPLATE_LINE",
				lineErr(idx, "amount_expr is required"), 400)
		}
	}

	created, err := uc.templates.Create(ctx, in, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "entry_template",
		EntityID:   created.ID,
		Action:     "create",
		UserID:     userID,
		After:      map[string]any{"name": created.Name},
	})

	return created, nil
}

// List
func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.EntryTemplate, error) {
	return uc.templates.List(ctx, tenantID, activeOnly)
}

// Get
func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.EntryTemplate, error) {
	return uc.templates.GetByID(ctx, tenantID, id)
}

// Update
func (uc *CRUDUseCase) Update(
	ctx context.Context,
	tenantID, id uuid.UUID,
	in *domain.CreateTemplateInput,
	userID uuid.UUID,
) (*domain.EntryTemplate, error) {
	in.TenantID = tenantID
	updated, err := uc.templates.Update(ctx, tenantID, id, in)
	if err != nil {
		return nil, err
	}
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "entry_template",
		EntityID:   id,
		Action:     "update",
		UserID:     userID,
	})
	return updated, nil
}

// Delete
func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	if err := uc.templates.Delete(ctx, tenantID, id); err != nil {
		return err
	}
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "entry_template",
		EntityID:   id,
		Action:     "delete",
		UserID:     userID,
	})
	return nil
}

// silence unused import
var _ = decimal.Zero

func lineErr(idx int, msg string) string {
	return "line " + intToStr(idx+1) + ": " + msg
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		digits = append([]byte{'-'}, digits...)
	}
	return string(digits)
}
