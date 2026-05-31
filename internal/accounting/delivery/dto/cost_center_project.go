package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/shopspring/decimal"
)

// ── Project DTOs ─────────────────────────────────────────────────

type ProjectResponse struct {
	ID              uuid.UUID  `json:"id"`
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	IsActive        bool       `json:"is_active"`
	ParentID        *uuid.UUID `json:"parent_id"`
	Level           int        `json:"level"`
	Path            string     `json:"path"`
	// Project specifics
	StartDate       *string    `json:"start_date,omitempty"`
	EndDate         *string    `json:"end_date,omitempty"`
	ActualEndDate   *string    `json:"actual_end_date,omitempty"`
	Status          string     `json:"status"`
	BudgetAmount    string     `json:"budget_amount"`
	ContractAmount  string     `json:"contract_amount"`
	ManagerUserID   *uuid.UUID `json:"manager_user_id"`
	CustomerSubID   *uuid.UUID `json:"customer_sub_id"`
	ProgressPercent int        `json:"progress_percent"`
	Notes           string     `json:"notes"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func ToProjectResponse(p *domain.Project) *ProjectResponse {
	out := &ProjectResponse{
		ID: p.ID, Code: p.Code, Name: p.Name, Description: p.Description,
		IsActive: p.IsActive, ParentID: p.ParentID, Level: p.Level, Path: p.Path,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	if p.Details != nil {
		d := p.Details
		out.Status = string(d.Status)
		out.BudgetAmount = d.BudgetAmount.String()
		out.ContractAmount = d.ContractAmount.String()
		out.ManagerUserID = d.ManagerUserID
		out.CustomerSubID = d.CustomerSubID
		out.ProgressPercent = d.ProgressPercent
		out.Notes = d.Notes
		if d.StartDate != nil {
			s := d.StartDate.Format("2006-01-02")
			out.StartDate = &s
		}
		if d.EndDate != nil {
			s := d.EndDate.Format("2006-01-02")
			out.EndDate = &s
		}
		if d.ActualEndDate != nil {
			s := d.ActualEndDate.Format("2006-01-02")
			out.ActualEndDate = &s
		}
	} else {
		out.Status = "planning"
		out.BudgetAmount = "0"
		out.ContractAmount = "0"
	}
	return out
}

type CreateProjectRequest struct {
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	ParentID        *uuid.UUID `json:"parent_id"`
	StartDate       *string    `json:"start_date,omitempty"`
	EndDate         *string    `json:"end_date,omitempty"`
	Status          string     `json:"status"`
	BudgetAmount    string     `json:"budget_amount"`
	ContractAmount  string     `json:"contract_amount"`
	ManagerUserID   *uuid.UUID `json:"manager_user_id"`
	CustomerSubID   *uuid.UUID `json:"customer_sub_id"`
	Notes           string     `json:"notes"`
}

func (r *CreateProjectRequest) ToDomain(tenantID uuid.UUID) (*domain.CreateProjectInput, error) {
	in := &domain.CreateProjectInput{
		TenantID:      tenantID,
		Code:          r.Code,
		Name:          r.Name,
		Description:   r.Description,
		ParentID:      r.ParentID,
		Status:        domain.ProjectStatus(r.Status),
		ManagerUserID: r.ManagerUserID,
		CustomerSubID: r.CustomerSubID,
		Notes:         r.Notes,
	}
	if r.BudgetAmount != "" {
		b, err := decimal.NewFromString(r.BudgetAmount)
		if err == nil {
			in.BudgetAmount = b
		}
	}
	if r.ContractAmount != "" {
		c, err := decimal.NewFromString(r.ContractAmount)
		if err == nil {
			in.ContractAmount = c
		}
	}
	if r.StartDate != nil && *r.StartDate != "" {
		t, err := time.Parse("2006-01-02", *r.StartDate)
		if err == nil {
			in.StartDate = &t
		}
	}
	if r.EndDate != nil && *r.EndDate != "" {
		t, err := time.Parse("2006-01-02", *r.EndDate)
		if err == nil {
			in.EndDate = &t
		}
	}
	return in, nil
}

type UpdateProjectRequest struct {
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	ParentID         *uuid.UUID `json:"parent_id"`
	StartDate        *string    `json:"start_date,omitempty"`
	EndDate          *string    `json:"end_date,omitempty"`
	ActualEndDate    *string    `json:"actual_end_date,omitempty"`
	Status           string     `json:"status"`
	BudgetAmount     string     `json:"budget_amount"`
	ContractAmount   string     `json:"contract_amount"`
	ManagerUserID    *uuid.UUID `json:"manager_user_id"`
	CustomerSubID    *uuid.UUID `json:"customer_sub_id"`
	ProgressPercent  int        `json:"progress_percent"`
	Notes            string     `json:"notes"`
	IsActive         bool       `json:"is_active"`
}

func (r *UpdateProjectRequest) ToDomain() *domain.UpdateProjectInput {
	in := &domain.UpdateProjectInput{
		Name: r.Name, Description: r.Description, ParentID: r.ParentID,
		Status: domain.ProjectStatus(r.Status),
		ManagerUserID: r.ManagerUserID, CustomerSubID: r.CustomerSubID,
		ProgressPercent: r.ProgressPercent, Notes: r.Notes, IsActive: r.IsActive,
	}
	if r.BudgetAmount != "" {
		b, err := decimal.NewFromString(r.BudgetAmount)
		if err == nil {
			in.BudgetAmount = b
		}
	}
	if r.ContractAmount != "" {
		c, err := decimal.NewFromString(r.ContractAmount)
		if err == nil {
			in.ContractAmount = c
		}
	}
	if r.StartDate != nil && *r.StartDate != "" {
		t, err := time.Parse("2006-01-02", *r.StartDate)
		if err == nil { in.StartDate = &t }
	}
	if r.EndDate != nil && *r.EndDate != "" {
		t, err := time.Parse("2006-01-02", *r.EndDate)
		if err == nil { in.EndDate = &t }
	}
	if r.ActualEndDate != nil && *r.ActualEndDate != "" {
		t, err := time.Parse("2006-01-02", *r.ActualEndDate)
		if err == nil { in.ActualEndDate = &t }
	}
	return in
}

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
		ParentID: r.ParentID,
		CenterType: domain.CostCenterType(r.CenterType),
		ManagerUserID: r.ManagerUserID, Address: r.Address, Notes: r.Notes,
	}
	if r.AnnualBudget != "" {
		b, err := decimal.NewFromString(r.AnnualBudget)
		if err == nil { in.AnnualBudget = b }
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
		CenterType: domain.CostCenterType(r.CenterType),
		ManagerUserID: r.ManagerUserID, Address: r.Address, Notes: r.Notes,
		IsActive: r.IsActive,
	}
	if r.AnnualBudget != "" {
		b, err := decimal.NewFromString(r.AnnualBudget)
		if err == nil { in.AnnualBudget = b }
	}
	return in
}
