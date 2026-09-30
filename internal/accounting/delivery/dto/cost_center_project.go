package dto

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// ── Project DTOs ─────────────────────────────────────────────────

// ── Cost Center DTOs ─────────────────────────────────────────────

type CostCenterResponse struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"` // کد تفصیلی مرکز
	Name        string    `json:"name"`
	CenterType  string    `json:"center_type"`
	DetailID    uuid.UUID `json:"accounting_detail_id"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
	InUse       bool      `json:"in_use"`
}

func ToCostCenterResponse(c *domain.CostCenter) *CostCenterResponse {
	return &CostCenterResponse{ID: c.ID, Code: c.DetailCode, Name: c.Name, CenterType: string(c.CenterType),
		DetailID: c.AccountingDetailID, Description: c.Description, IsActive: c.IsActive, InUse: c.InUse}
}

// CostCenterRequest — ساخت و ویرایش
type CostCenterRequest struct {
	Name        string `json:"name"`
	CenterType  string `json:"center_type"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active"`
}

func (r *CostCenterRequest) ToDomain() *domain.CostCenterInput {
	active := true
	if r.IsActive != nil {
		active = *r.IsActive
	}
	return &domain.CostCenterInput{Name: r.Name, CenterType: domain.CostCenterType(r.CenterType), Description: r.Description, IsActive: active}
}
