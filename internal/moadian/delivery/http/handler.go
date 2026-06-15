package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"errors"
	"github.com/saas-accounting/backend/internal/moadian/delivery/dto"
	"github.com/saas-accounting/backend/internal/moadian/domain"
	"github.com/saas-accounting/backend/internal/moadian/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	config     *usecase.ConfigUseCase
	submission *usecase.SubmissionUseCase
	seasonal   *usecase.SeasonalReportUseCase
	vatReturn  *usecase.VATReturnUseCase
}

func NewHandler(c *usecase.ConfigUseCase, s *usecase.SubmissionUseCase, sr *usecase.SeasonalReportUseCase, vr *usecase.VATReturnUseCase) *Handler {
	return &Handler{config: c, submission: s, seasonal: sr, vatReturn: vr}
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
		TenantID:        tenantID,
		EconomicCode:    req.EconomicCode,
		TaxpayerID:      req.TaxpayerID,
		MemoryID:        req.MemoryID,
		ClientID:        req.ClientID,
		PrivateKeyPEM:   req.PrivateKeyPEM,
		OrgPublicKeyPEM: req.OrgPublicKeyPEM,
		OrgKeyID:        req.OrgKeyID,
		Environment:     env,
		BaseURL:         req.BaseURL,
		IsActive:        req.IsActive,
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

// GET /moadian/seasonal-report?year=1404&quarter=2
// گزارش فصلی خرید و فروش (ماده ۱۶۹ مکرر)
func (h *Handler) SeasonalReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 1300 || year > 1500 {
		response.Error(w, apperror.New("INVALID_YEAR", "سال شمسی نامعتبر است", 400))
		return
	}
	quarter, err := strconv.Atoi(r.URL.Query().Get("quarter"))
	if err != nil || quarter < 1 || quarter > 4 {
		response.Error(w, apperror.New("INVALID_QUARTER", "فصل باید بین ۱ تا ۴ باشد", 400))
		return
	}

	report, err := h.seasonal.Generate(r.Context(), tenantID, year, quarter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}

// GET /moadian/vat-return?year=1404&quarter=2
// اظهارنامه فصلی مالیات بر ارزش افزوده
func (h *Handler) VATReturn(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil || year < 1300 || year > 1500 {
		response.Error(w, apperror.New("INVALID_YEAR", "سال شمسی نامعتبر است", 400))
		return
	}
	quarter, err := strconv.Atoi(r.URL.Query().Get("quarter"))
	if err != nil || quarter < 1 || quarter > 4 {
		response.Error(w, apperror.New("INVALID_QUARTER", "فصل باید بین ۱ تا ۴ باشد", 400))
		return
	}

	report, err := h.vatReturn.Generate(r.Context(), tenantID, year, quarter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, report)
}
