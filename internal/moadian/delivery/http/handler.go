package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/moadian/delivery/dto"
	"github.com/saas-accounting/backend/internal/moadian/domain"
	"github.com/saas-accounting/backend/internal/moadian/usecase"
	"errors"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	config     *usecase.ConfigUseCase
	submission *usecase.SubmissionUseCase
}

func NewHandler(c *usecase.ConfigUseCase, s *usecase.SubmissionUseCase) *Handler {
	return &Handler{config: c, submission: s}
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// GET /moadian/config
func (h *Handler) GetConfig(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	cfg, err := h.config.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConfigToResponse(cfg))
}

// PUT /moadian/config
func (h *Handler) SaveConfig(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.SaveConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	env := domain.Environment(req.Environment)
	if env != domain.EnvProduction {
		env = domain.EnvSandbox
	}

	cfg := &domain.Config{
		TenantID:      tenantID,
		EconomicCode:  req.EconomicCode,
		TaxpayerID:    req.TaxpayerID,
		MemoryID:      req.MemoryID,
		ClientID:      req.ClientID,
		PrivateKeyPEM: req.PrivateKeyPEM,
		Environment:   env,
		BaseURL:       req.BaseURL,
		IsActive:      req.IsActive,
	}
	if err := h.config.Save(r.Context(), cfg); err != nil {
		response.Error(w, err)
		return
	}
	updated, err := h.config.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ConfigToResponse(updated))
}

// POST /moadian/sales-documents/{id}/submit
func (h *Handler) SubmitSalesDoc(w http.ResponseWriter, r *http.Request) {
	salesDocID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	sub, err := h.submission.SubmitSalesDocument(r.Context(), tenantID, salesDocID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.SubmissionToResponse(sub))
}

// GET /moadian/submissions
func (h *Handler) ListSubmissions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	var status *domain.SubmissionStatus
	if v := q.Get("status"); v != "" {
		s := domain.SubmissionStatus(v)
		status = &s
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage < 1 {
		perPage = 50
	}

	list, total, err := h.submission.List(r.Context(), tenantID, status, page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SubmissionResponse, 0, len(list))
	for _, s := range list {
		out = append(out, dto.SubmissionToResponse(s))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": page, "per_page": perPage,
	})
}

// GET /moadian/submissions/{id}
func (h *Handler) GetSubmission(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.submission.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.SubmissionToResponse(s))
}

// GET /moadian/sales-documents/{id}/submission
func (h *Handler) GetSubmissionBySalesDoc(w http.ResponseWriter, r *http.Request) {
	salesDocID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.submission.GetBySalesDocument(r.Context(), salesDocID, tenantID)
	if err != nil {
		if errors.Is(err, apperror.ErrNotFound) {
			response.OK(w, nil)
			return
		}
		response.Error(w, err)
		return
	}
	response.OK(w, dto.SubmissionToResponse(s))
}

// POST /moadian/submissions/{id}/inquire
func (h *Handler) InquireSubmission(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.submission.InquireStatus(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.SubmissionToResponse(s))
}
