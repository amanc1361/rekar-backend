package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/agents/delivery/dto"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/agents/usecase/agent"
	"github.com/saas-accounting/backend/internal/agents/usecase/attribution"
	"github.com/saas-accounting/backend/internal/agents/usecase/commission"
	"github.com/saas-accounting/backend/internal/agents/usecase/visit"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	agentUC       *agent.UseCase
	commissionUC  *commission.UseCase
	attributionUC *attribution.UseCase
	visitUC       *visit.UseCase
}

func NewHandler(
	a *agent.UseCase, c *commission.UseCase,
	att *attribution.UseCase, v *visit.UseCase,
) *Handler {
	return &Handler{
		agentUC: a, commissionUC: c, attributionUC: att, visitUC: v,
	}
}

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

// ════════════════════════════════════════════════════════════════
// AGENTS
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListAgents(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	filters := domain.AgentFilters{
		Search:     q.Get("q"),
		OnlyActive: q.Get("only_active") == "true",
	}
	if t := q.Get("type"); t != "" {
		at := domain.AgentType(t)
		filters.AgentType = &at
	}

	list, err := h.agentUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.AgentResponse, 0, len(list))
	for _, a := range list {
		result = append(result, dto.ToAgentResponse(a))
	}
	response.OK(w, result)
}

func (h *Handler) GetAgent(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	a, err := h.agentUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAgentResponse(a))
}

func (h *Handler) CreateAgent(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.CreateAgentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.agentUC.Create(r.Context(), req.ToDomain(tenantID, userID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToAgentResponse(a))
}

func (h *Handler) UpdateAgent(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.UpdateAgentRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.agentUC.Update(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAgentResponse(a))
}

func (h *Handler) DeleteAgent(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.agentUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ════════════════════════════════════════════════════════════════
// COMMISSION RULES
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListRules(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	rules, err := h.agentUC.ListRulesByAgent(r.Context(), tenantID, agentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.RuleResponse, 0, len(rules))
	for _, ru := range rules {
		result = append(result, dto.ToRuleResponse(ru))
	}
	response.OK(w, result)
}

func (h *Handler) UpsertRule(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.UpsertRuleRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	rule, err := h.agentUC.UpsertRule(r.Context(), req.ToDomain(tenantID, agentID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToRuleResponse(rule))
}

func (h *Handler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.agentUC.DeleteRule(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ════════════════════════════════════════════════════════════════
// COMMISSIONS
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListCommissions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	filters := domain.CommissionFilters{
		Search:   q.Get("q"),
		FromDate: parseTime(q.Get("from_date")),
		ToDate:   parseTime(q.Get("to_date")),
	}
	if s := q.Get("status"); s != "" {
		cs := domain.CommissionStatus(s)
		filters.Status = &cs
	}
	if b := q.Get("base"); b != "" {
		cb := domain.CommissionBase(b)
		filters.Base = &cb
	}
	if a := q.Get("agent_id"); a != "" {
		if aid, err := uuid.Parse(a); err == nil {
			filters.AgentID = &aid
		}
	}

	list, err := h.commissionUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.CommissionResponse, 0, len(list))
	for _, c := range list {
		result = append(result, dto.ToCommissionResponse(c))
	}
	response.OK(w, result)
}

func (h *Handler) GetCommission(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	c, err := h.commissionUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCommissionResponse(c))
}

func (h *Handler) ListCommissionsByDoc(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	docID, err := uuid.Parse(chi.URLParam(r, "docId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	list, err := h.commissionUC.ListByDoc(r.Context(), tenantID, docID)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.CommissionResponse, 0, len(list))
	for _, c := range list {
		result = append(result, dto.ToCommissionResponse(c))
	}
	response.OK(w, result)
}

func (h *Handler) ApproveCommission(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.commissionUC.Approve(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	c, _ := h.commissionUC.Get(r.Context(), tenantID, id)
	response.OK(w, dto.ToCommissionResponse(c))
}

func (h *Handler) CancelCommission(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.commissionUC.Cancel(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	c, _ := h.commissionUC.Get(r.Context(), tenantID, id)
	response.OK(w, dto.ToCommissionResponse(c))
}

type MarkPaidRequest struct {
	PaymentJournalID *uuid.UUID `json:"payment_journal_id"`
	// Phase 3.1: اگر cash_account_id داده شود، journal entry پرداخت ساخته می‌شود
	CashAccountID *uuid.UUID `json:"cash_account_id"`
}

func (h *Handler) MarkCommissionPaid(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req MarkPaidRequest
	_ = decode(r, &req)

	// Phase 3.1: اگر cash_account_id داده شود، از مسیر journal-aware استفاده می‌کنیم
	if req.CashAccountID != nil {
		if err := h.commissionUC.MarkPaidWithCashAccount(
			r.Context(), tenantID, id, userID, req.CashAccountID,
		); err != nil {
			response.Error(w, err)
			return
		}
	} else {
		// fallback: status update بدون journal
		if err := h.commissionUC.MarkPaid(r.Context(), tenantID, id, userID, req.PaymentJournalID); err != nil {
			response.Error(w, err)
			return
		}
	}
	c, _ := h.commissionUC.Get(r.Context(), tenantID, id)
	response.OK(w, dto.ToCommissionResponse(c))
}

// ════════════════════════════════════════════════════════════════
// ATTRIBUTIONS
// ════════════════════════════════════════════════════════════════

func (h *Handler) CreateAttribution(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.CreateAttributionRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.attributionUC.Create(r.Context(), req.ToDomain(tenantID, userID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToAttributionResponse(a))
}

func (h *Handler) GetAttribution(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	a, err := h.attributionUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAttributionResponse(a))
}

func (h *Handler) RevokeAttribution(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.attributionUC.Revoke(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ListAttributions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	var marketerID, customerID *uuid.UUID
	if m := q.Get("marketer_id"); m != "" {
		if id, err := uuid.Parse(m); err == nil {
			marketerID = &id
		}
	}
	if c := q.Get("customer_id"); c != "" {
		if id, err := uuid.Parse(c); err == nil {
			customerID = &id
		}
	}

	list, err := h.attributionUC.List(r.Context(), tenantID, marketerID, customerID)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.AttributionResponse, 0, len(list))
	for _, a := range list {
		result = append(result, dto.ToAttributionResponse(a))
	}
	response.OK(w, result)
}

// ════════════════════════════════════════════════════════════════
// VISITS
// ════════════════════════════════════════════════════════════════

func (h *Handler) CreateVisit(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req dto.CreateVisitRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.visitUC.Create(r.Context(), req.ToDomain(tenantID, userID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToVisitResponse(v))
}

func (h *Handler) GetVisit(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	v, err := h.visitUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToVisitResponse(v))
}

func (h *Handler) DeleteVisit(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.visitUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ListVisits(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	filters := domain.VisitFilters{
		FromDate: parseTime(q.Get("from_date")),
		ToDate:   parseTime(q.Get("to_date")),
	}
	if a := q.Get("agent_id"); a != "" {
		if id, err := uuid.Parse(a); err == nil {
			filters.AgentID = &id
		}
	}
	if c := q.Get("customer_id"); c != "" {
		if id, err := uuid.Parse(c); err == nil {
			filters.CustomerID = &id
		}
	}
	if o := q.Get("outcome"); o != "" {
		vo := domain.VisitOutcome(o)
		filters.Outcome = &vo
	}

	list, err := h.visitUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.VisitResponse, 0, len(list))
	for _, v := range list {
		result = append(result, dto.ToVisitResponse(v))
	}
	response.OK(w, result)
}

func (h *Handler) GetVisitStats(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	q := r.URL.Query()
	from := parseTime(q.Get("from_date"))
	to := parseTime(q.Get("to_date"))
	if from == nil || to == nil {
		// default: this month
		now := time.Now()
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		last := first.AddDate(0, 1, -1)
		from = &first
		to = &last
	}
	stats, err := h.visitUC.GetAgentStats(r.Context(), tenantID, agentID, *from, *to)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, stats)
}
