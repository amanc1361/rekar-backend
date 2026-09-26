package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ── Project DTOs ─────────────────────────────────────────────────

// ── Cost Center DTOs ─────────────────────────────────────────────

type CostCenterResponse struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	IsActive      bool       `json:"is_active"`
	ParentID      *uuid.UUID `json:"parent_id"`
	Level         int        `json:"level"`
	Path          string     `json:"path"`
	CenterType    string     `json:"center_type"`
	AnnualBudget  string     `json:"annual_budget"`
	ManagerUserID *uuid.UUID `json:"manager_user_id"`
	Address       string     `json:"address"`
	Notes         string     `json:"notes"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func ToCostCenterResponse(cc *domain.CostCenter) *CostCenterResponse {
	out := &CostCenterResponse{
		ID: cc.ID, Code: cc.Code, Name: cc.Name, Description: cc.Description,
		IsActive: cc.IsActive, ParentID: cc.ParentID, Level: cc.Level, Path: cc.Path,
		CreatedAt: cc.CreatedAt, UpdatedAt: cc.UpdatedAt,
	}
	if cc.Details != nil {
		d := cc.Details
		out.CenterType = string(d.CenterType)
		out.AnnualBudget = d.AnnualBudget.String()
		out.ManagerUserID = d.ManagerUserID
		out.Address = d.Address
		out.Notes = d.Notes
	} else {
		out.CenterType = "department"
		out.AnnualBudget = "0"
	}
	return out
}

type CreateCostCenterRequest struct {
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	ParentID      *uuid.UUID `json:"parent_id"`
	CenterType    string     `json:"center_type"`
	AnnualBudget  string     `json:"annual_budget"`
	ManagerUserID *uuid.UUID `json:"manager_user_id"`
	Address       string     `json:"address"`
	Notes         string     `json:"notes"`
}

func (r *CreateCostCenterRequest) ToDomain(tenantID uuid.UUID) *domain.CreateCostCenterInput {
	in := &domain.CreateCostCenterInput{
		TenantID: tenantID, Code: r.Code, Name: r.Name, Description: r.Description,
		ParentID:      r.ParentID,
		CenterType:    domain.CostCenterType(r.CenterType),
		ManagerUserID: r.ManagerUserID, Address: r.Address, Notes: r.Notes,
	}
	if r.AnnualBudget != "" {
		b, err := decimal.NewFromString(r.AnnualBudget)
		if err == nil {
			in.AnnualBudget = b
		}
	}
	return in
}

type UpdateCostCenterRequest struct {
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	ParentID      *uuid.UUID `json:"parent_id"`
	CenterType    string     `json:"center_type"`
	AnnualBudget  string     `json:"annual_budget"`
	ManagerUserID *uuid.UUID `json:"manager_user_id"`
	Address       string     `json:"address"`
	Notes         string     `json:"notes"`
	IsActive      bool       `json:"is_active"`
}

func (r *UpdateCostCenterRequest) ToDomain() *domain.UpdateCostCenterInput {
	in := &domain.UpdateCostCenterInput{
		Name: r.Name, Description: r.Description, ParentID: r.ParentID,
		CenterType:    domain.CostCenterType(r.CenterType),
		ManagerUserID: r.ManagerUserID, Address: r.Address, Notes: r.Notes,
		IsActive: r.IsActive,
	}
	if r.AnnualBudget != "" {
		b, err := decimal.NewFromString(r.AnnualBudget)
		if err == nil {
			in.AnnualBudget = b
		}
	}
	return in
}
