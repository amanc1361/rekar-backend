package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════
// Agent
// ════════════════════════════════════════════════════════════════

type AgentResponse struct {
	ID                     uuid.UUID  `json:"id"`
	UserID                 *uuid.UUID `json:"user_id"`
	Code                   string     `json:"code"`
	FullName               string     `json:"full_name"`
	NationalCode           string     `json:"national_code"`
	Phone                  string     `json:"phone"`
	Email                  string     `json:"email"`
	Address                string     `json:"address"`
	AgentType              string     `json:"agent_type"`
	Territory              string     `json:"territory"`
	CanIssueInvoices       bool       `json:"can_issue_invoices"`
	VisitAllowancePerDay   *string    `json:"visit_allowance_per_day"`
	DefaultCommissionType  string     `json:"default_commission_type"`
	DefaultCommissionRate  *string    `json:"default_commission_rate"`
	DefaultFixedPerInvoice *string    `json:"default_fixed_per_invoice"`
	DefaultCommissionBase  string     `json:"default_commission_base"`
	MarketerValidityMonths *int       `json:"marketer_validity_months"`
	Status                 string     `json:"status"`
	HireDate               *string    `json:"hire_date"`
	Notes                  string     `json:"notes"`
	CreatedAt              time.Time  `json:"created_at"`
}

func ToAgentResponse(a *domain.SalesAgent) *AgentResponse {
	r := &AgentResponse{
		ID:                     a.ID,
		UserID:                 a.UserID,
		Code:                   a.Code,
		FullName:               a.FullName,
		NationalCode:           a.NationalCode,
		Phone:                  a.Phone,
		Email:                  a.Email,
		Address:                a.Address,
		AgentType:              string(a.AgentType),
		Territory:              a.Territory,
		CanIssueInvoices:       a.CanIssueInvoices,
		DefaultCommissionType:  string(a.DefaultCommissionType),
		DefaultCommissionBase:  string(a.DefaultCommissionBase),
		MarketerValidityMonths: a.MarketerValidityMonths,
		Status:                 string(a.Status),
		Notes:                  a.Notes,
		CreatedAt:              a.CreatedAt,
	}
	if a.VisitAllowancePerDay != nil {
		s := a.VisitAllowancePerDay.String()
		r.VisitAllowancePerDay = &s
	}
	if a.DefaultCommissionRate != nil {
		s := a.DefaultCommissionRate.String()
		r.DefaultCommissionRate = &s
	}
	if a.DefaultFixedPerInvoice != nil {
		s := a.DefaultFixedPerInvoice.String()
		r.DefaultFixedPerInvoice = &s
	}
	if a.HireDate != nil {
		s := a.HireDate.Format("2006-01-02")
		r.HireDate = &s
	}
	return r
}

type CreateAgentRequest struct {
	UserID                 *uuid.UUID `json:"user_id"`
	Code                   string     `json:"code"`
	FullName               string     `json:"full_name"`
	NationalCode           string     `json:"national_code"`
	Phone                  string     `json:"phone"`
	Email                  string     `json:"email"`
	Address                string     `json:"address"`
	AgentType              string     `json:"agent_type"`
	Territory              string     `json:"territory"`
	CanIssueInvoices       bool       `json:"can_issue_invoices"`
	VisitAllowancePerDay   *string    `json:"visit_allowance_per_day"`
	DefaultCommissionType  string     `json:"default_commission_type"`
	DefaultCommissionRate  *string    `json:"default_commission_rate"`
	DefaultFixedPerInvoice *string    `json:"default_fixed_per_invoice"`
	DefaultCommissionBase  string     `json:"default_commission_base"`
	MarketerValidityMonths *int       `json:"marketer_validity_months"`
	Status                 string     `json:"status"`
	HireDate               string     `json:"hire_date"`
	Notes                  string     `json:"notes"`
}

func parseDecPtr(s *string) *decimal.Decimal {
	if s == nil || *s == "" {
		return nil
	}
	v, err := decimal.NewFromString(*s)
	if err != nil {
		return nil
	}
	return &v
}

func (r *CreateAgentRequest) ToDomain(tenantID, userID uuid.UUID) *domain.CreateAgentInput {
	in := &domain.CreateAgentInput{
		TenantID:               tenantID,
		UserID:                 r.UserID,
		Code:                   r.Code,
		FullName:               r.FullName,
		NationalCode:           r.NationalCode,
		Phone:                  r.Phone,
		Email:                  r.Email,
		Address:                r.Address,
		AgentType:              domain.AgentType(r.AgentType),
		Territory:              r.Territory,
		CanIssueInvoices:       r.CanIssueInvoices,
		VisitAllowancePerDay:   parseDecPtr(r.VisitAllowancePerDay),
		DefaultCommissionType:  domain.CommissionType(r.DefaultCommissionType),
		DefaultCommissionRate:  parseDecPtr(r.DefaultCommissionRate),
		DefaultFixedPerInvoice: parseDecPtr(r.DefaultFixedPerInvoice),
		DefaultCommissionBase:  domain.CommissionBase(r.DefaultCommissionBase),
		MarketerValidityMonths: r.MarketerValidityMonths,
		Status:                 domain.AgentStatus(r.Status),
		Notes:                  r.Notes,
		CreatedBy:              userID,
	}
	if r.HireDate != "" {
		if t, err := time.Parse("2006-01-02", r.HireDate); err == nil {
			in.HireDate = &t
		}
	}
	return in
}

type UpdateAgentRequest struct {
	UserID                 *uuid.UUID `json:"user_id"`
	FullName               string     `json:"full_name"`
	NationalCode           string     `json:"national_code"`
	Phone                  string     `json:"phone"`
	Email                  string     `json:"email"`
	Address                string     `json:"address"`
	Territory              string     `json:"territory"`
	CanIssueInvoices       bool       `json:"can_issue_invoices"`
	VisitAllowancePerDay   *string    `json:"visit_allowance_per_day"`
	DefaultCommissionType  string     `json:"default_commission_type"`
	DefaultCommissionRate  *string    `json:"default_commission_rate"`
	DefaultFixedPerInvoice *string    `json:"default_fixed_per_invoice"`
	DefaultCommissionBase  string     `json:"default_commission_base"`
	MarketerValidityMonths *int       `json:"marketer_validity_months"`
	Status                 string     `json:"status"`
	HireDate               string     `json:"hire_date"`
	Notes                  string     `json:"notes"`
}

func (r *UpdateAgentRequest) ToDomain() *domain.UpdateAgentInput {
	in := &domain.UpdateAgentInput{
		UserID:                 r.UserID,
		FullName:               r.FullName,
		NationalCode:           r.NationalCode,
		Phone:                  r.Phone,
		Email:                  r.Email,
		Address:                r.Address,
		Territory:              r.Territory,
		CanIssueInvoices:       r.CanIssueInvoices,
		VisitAllowancePerDay:   parseDecPtr(r.VisitAllowancePerDay),
		DefaultCommissionType:  domain.CommissionType(r.DefaultCommissionType),
		DefaultCommissionRate:  parseDecPtr(r.DefaultCommissionRate),
		DefaultFixedPerInvoice: parseDecPtr(r.DefaultFixedPerInvoice),
		DefaultCommissionBase:  domain.CommissionBase(r.DefaultCommissionBase),
		MarketerValidityMonths: r.MarketerValidityMonths,
		Status:                 domain.AgentStatus(r.Status),
		Notes:                  r.Notes,
	}
	if r.HireDate != "" {
		if t, err := time.Parse("2006-01-02", r.HireDate); err == nil {
			in.HireDate = &t
		}
	}
	return in
}

// ════════════════════════════════════════════════════════════════
// Commission Rule
// ════════════════════════════════════════════════════════════════

type RuleResponse struct {
	ID             uuid.UUID  `json:"id"`
	AgentID        uuid.UUID  `json:"agent_id"`
	Scope          string     `json:"scope"`
	ScopeID        *uuid.UUID `json:"scope_id"`
	CommissionType string     `json:"commission_type"`
	Rate           *string    `json:"rate"`
	FixedAmount    *string    `json:"fixed_amount"`
	Base           string     `json:"base"`
	Priority       int        `json:"priority"`
	IsActive       bool       `json:"is_active"`
	Notes          string     `json:"notes"`
	CreatedAt      time.Time  `json:"created_at"`
}

func ToRuleResponse(r *domain.CommissionRule) *RuleResponse {
	resp := &RuleResponse{
		ID:             r.ID,
		AgentID:        r.AgentID,
		Scope:          string(r.Scope),
		ScopeID:        r.ScopeID,
		CommissionType: string(r.CommissionType),
		Base:           string(r.Base),
		Priority:       r.Priority,
		IsActive:       r.IsActive,
		Notes:          r.Notes,
		CreatedAt:      r.CreatedAt,
	}
	if r.Rate != nil {
		s := r.Rate.String()
		resp.Rate = &s
	}
	if r.FixedAmount != nil {
		s := r.FixedAmount.String()
		resp.FixedAmount = &s
	}
	return resp
}

type UpsertRuleRequest struct {
	Scope          string     `json:"scope"`
	ScopeID        *uuid.UUID `json:"scope_id"`
	CommissionType string     `json:"commission_type"`
	Rate           *string    `json:"rate"`
	FixedAmount    *string    `json:"fixed_amount"`
	Base           string     `json:"base"`
	Priority       int        `json:"priority"`
	IsActive       bool       `json:"is_active"`
	Notes          string     `json:"notes"`
}

func (r *UpsertRuleRequest) ToDomain(tenantID, agentID uuid.UUID) *domain.UpsertRuleInput {
	return &domain.UpsertRuleInput{
		TenantID:       tenantID,
		AgentID:        agentID,
		Scope:          domain.RuleScope(r.Scope),
		ScopeID:        r.ScopeID,
		CommissionType: domain.CommissionType(r.CommissionType),
		Rate:           parseDecPtr(r.Rate),
		FixedAmount:    parseDecPtr(r.FixedAmount),
		Base:           domain.CommissionBase(r.Base),
		Priority:       r.Priority,
		IsActive:       r.IsActive,
		Notes:          r.Notes,
	}
}

// ════════════════════════════════════════════════════════════════
// Commission
// ════════════════════════════════════════════════════════════════

type CommissionResponse struct {
	ID                uuid.UUID  `json:"id"`
	AgentID           uuid.UUID  `json:"agent_id"`
	SalesDocumentID   uuid.UUID  `json:"sales_document_id"`
	AgentTypeSnapshot string     `json:"agent_type_snapshot"`
	AgentCodeSnapshot string     `json:"agent_code_snapshot"`
	AgentNameSnapshot string     `json:"agent_name_snapshot"`
	BaseAmount        string     `json:"base_amount"`
	SharePercent      string     `json:"share_percent"`
	CommissionType    string     `json:"commission_type"`
	Rate              *string    `json:"rate"`
	FixedAmount       *string    `json:"fixed_amount"`
	Base              string     `json:"base"` // Phase 3.2: gross/net/collected
	CalculatedAmount  string     `json:"calculated_amount"`
	Status            string     `json:"status"`
	ApprovedAt        *time.Time `json:"approved_at"`
	ApprovedBy        *uuid.UUID `json:"approved_by"`
	PaidAt            *time.Time `json:"paid_at"`
	PaidBy            *uuid.UUID `json:"paid_by"`
	PaymentJournalID  *uuid.UUID `json:"payment_journal_id"`
	Notes             string     `json:"notes"`
	CreatedAt         time.Time  `json:"created_at"`
}

func ToCommissionResponse(c *domain.Commission) *CommissionResponse {
	r := &CommissionResponse{
		ID:                c.ID,
		AgentID:           c.AgentID,
		SalesDocumentID:   c.SalesDocumentID,
		AgentTypeSnapshot: c.AgentTypeSnapshot,
		AgentCodeSnapshot: c.AgentCodeSnapshot,
		AgentNameSnapshot: c.AgentNameSnapshot,
		BaseAmount:        c.BaseAmount.String(),
		SharePercent:      c.SharePercent.String(),
		CommissionType:    string(c.CommissionType),
		Base:              string(c.Base),
		CalculatedAmount:  c.CalculatedAmount.String(),
		Status:            string(c.Status),
		ApprovedAt:        c.ApprovedAt,
		ApprovedBy:        c.ApprovedBy,
		PaidAt:            c.PaidAt,
		PaidBy:            c.PaidBy,
		PaymentJournalID:  c.PaymentJournalID,
		Notes:             c.Notes,
		CreatedAt:         c.CreatedAt,
	}
	if c.Rate != nil {
		s := c.Rate.String()
		r.Rate = &s
	}
	if c.FixedAmount != nil {
		s := c.FixedAmount.String()
		r.FixedAmount = &s
	}
	return r
}

// ════════════════════════════════════════════════════════════════
// Attribution
// ════════════════════════════════════════════════════════════════

type AttributionResponse struct {
	ID              uuid.UUID `json:"id"`
	MarketerAgentID uuid.UUID `json:"marketer_agent_id"`
	MarketerName    string    `json:"marketer_name"`
	CustomerID      uuid.UUID `json:"customer_id"`
	CustomerName    string    `json:"customer_name"`
	AttributedAt    string    `json:"attributed_at"`
	ValidUntil      string    `json:"valid_until"`
	Status          string    `json:"status"`
	Notes           string    `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
}

func ToAttributionResponse(a *domain.MarketerAttribution) *AttributionResponse {
	return &AttributionResponse{
		ID:              a.ID,
		MarketerAgentID: a.MarketerAgentID,
		MarketerName:    a.MarketerName,
		CustomerID:      a.CustomerID,
		CustomerName:    a.CustomerName,
		AttributedAt:    a.AttributedAt.Format("2006-01-02"),
		ValidUntil:      a.ValidUntil.Format("2006-01-02"),
		Status:          string(a.Status),
		Notes:           a.Notes,
		CreatedAt:       a.CreatedAt,
	}
}

type CreateAttributionRequest struct {
	MarketerAgentID uuid.UUID `json:"marketer_agent_id"`
	CustomerID      uuid.UUID `json:"customer_id"`
	AttributedAt    string    `json:"attributed_at"`
	Notes           string    `json:"notes"`
}

func (r *CreateAttributionRequest) ToDomain(tenantID, userID uuid.UUID) *domain.CreateAttributionInput {
	in := &domain.CreateAttributionInput{
		TenantID:        tenantID,
		MarketerAgentID: r.MarketerAgentID,
		CustomerID:      r.CustomerID,
		Notes:           r.Notes,
		CreatedBy:       userID,
	}
	if r.AttributedAt != "" {
		if t, err := time.Parse("2006-01-02", r.AttributedAt); err == nil {
			in.AttributedAt = t
		}
	}
	return in
}

// ════════════════════════════════════════════════════════════════
// Visit
// ════════════════════════════════════════════════════════════════

type VisitResponse struct {
	ID                uuid.UUID  `json:"id"`
	AgentID           uuid.UUID  `json:"agent_id"`
	AgentName         string     `json:"agent_name"`
	CustomerID        uuid.UUID  `json:"customer_id"`
	CustomerName      string     `json:"customer_name"`
	VisitDate         string     `json:"visit_date"`
	VisitTime         *string    `json:"visit_time"`
	DurationMinutes   *int       `json:"duration_minutes"`
	Outcome           string     `json:"outcome"`
	RelatedSalesDocID *uuid.UUID `json:"related_sales_doc_id"`
	Notes             string     `json:"notes"`
	LocationAddress   string     `json:"location_address"`
	CreatedAt         time.Time  `json:"created_at"`

	// Phase 4.3: GPS
	Latitude           *string    `json:"latitude"` // decimal as string
	Longitude          *string    `json:"longitude"`
	AccuracyMeters     *int       `json:"accuracy_meters"`
	LocationRecordedAt *time.Time `json:"location_recorded_at"`
}

func ToVisitResponse(v *domain.VisitLog) *VisitResponse {
	r := &VisitResponse{
		ID:                 v.ID,
		AgentID:            v.AgentID,
		AgentName:          v.AgentName,
		CustomerID:         v.CustomerID,
		CustomerName:       v.CustomerName,
		VisitDate:          v.VisitDate.Format("2006-01-02"),
		DurationMinutes:    v.DurationMinutes,
		Outcome:            string(v.Outcome),
		RelatedSalesDocID:  v.RelatedSalesDocID,
		Notes:              v.Notes,
		LocationAddress:    v.LocationAddress,
		CreatedAt:          v.CreatedAt,
		AccuracyMeters:     v.AccuracyMeters,
		LocationRecordedAt: v.LocationRecordedAt,
	}
	if v.VisitTime != nil {
		s := v.VisitTime.Format("15:04")
		r.VisitTime = &s
	}
	if v.Latitude != nil {
		s := v.Latitude.String()
		r.Latitude = &s
	}
	if v.Longitude != nil {
		s := v.Longitude.String()
		r.Longitude = &s
	}
	return r
}

type CreateVisitRequest struct {
	AgentID           uuid.UUID  `json:"agent_id"`
	CustomerID        uuid.UUID  `json:"customer_id"`
	VisitDate         string     `json:"visit_date"`
	VisitTime         string     `json:"visit_time"`
	DurationMinutes   *int       `json:"duration_minutes"`
	Outcome           string     `json:"outcome"`
	RelatedSalesDocID *uuid.UUID `json:"related_sales_doc_id"`
	Notes             string     `json:"notes"`
	LocationAddress   string     `json:"location_address"`

	// Phase 4.3: GPS (optional)
	Latitude       string `json:"latitude"` // decimal as string
	Longitude      string `json:"longitude"`
	AccuracyMeters *int   `json:"accuracy_meters"`
}

func (r *CreateVisitRequest) ToDomain(tenantID, userID uuid.UUID) *domain.CreateVisitInput {
	in := &domain.CreateVisitInput{
		TenantID:          tenantID,
		AgentID:           r.AgentID,
		CustomerID:        r.CustomerID,
		DurationMinutes:   r.DurationMinutes,
		Outcome:           domain.VisitOutcome(r.Outcome),
		RelatedSalesDocID: r.RelatedSalesDocID,
		Notes:             r.Notes,
		LocationAddress:   r.LocationAddress,
		CreatedBy:         userID,
		AccuracyMeters:    r.AccuracyMeters,
	}
	if r.VisitDate != "" {
		if t, err := time.Parse("2006-01-02", r.VisitDate); err == nil {
			in.VisitDate = t
		}
	}
	if r.VisitTime != "" {
		if t, err := time.Parse("15:04", r.VisitTime); err == nil {
			in.VisitTime = &t
		}
	}
	if r.Latitude != "" {
		if d, err := decimal.NewFromString(r.Latitude); err == nil {
			in.Latitude = &d
		}
	}
	if r.Longitude != "" {
		if d, err := decimal.NewFromString(r.Longitude); err == nil {
			in.Longitude = &d
		}
	}
	if in.Latitude != nil && in.Longitude != nil {
		now := time.Now()
		in.LocationRecordedAt = &now
	}
	return in
}
