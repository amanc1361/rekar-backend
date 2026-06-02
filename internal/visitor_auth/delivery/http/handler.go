package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/visitor_auth/delivery/dto"
	"github.com/saas-accounting/backend/internal/visitor_auth/domain"
	"github.com/saas-accounting/backend/internal/visitor_auth/usecase/credential"
	"github.com/saas-accounting/backend/internal/visitor_auth/usecase/session"
)

type Handler struct {
	credentialUC *credential.UseCase
	sessionUC    *session.UseCase
}

func NewHandler(c *credential.UseCase, s *session.UseCase) *Handler {
	return &Handler{credentialUC: c, sessionUC: s}
}

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// AUTH (no auth middleware needed)
// ════════════════════════════════════════════════════════════════

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.Username == "" || req.Password == "" {
		response.Error(w, apperror.New("MISSING_CREDENTIALS",
			"نام کاربری و رمز عبور الزامی است", 400))
		return
	}
	deviceInfo := r.UserAgent()
	ipAddress := getClientIP(r)

	result, err := h.sessionUC.Login(r.Context(), req.Username, req.Password, deviceInfo, ipAddress)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, &dto.LoginResponse{
		Token:     result.Token,
		ExpiresAt: result.ExpiresAt,
		Agent: dto.AgentInfo{
			ID:        result.AgentID,
			Name:      result.AgentName,
			Code:      result.AgentCode,
			AgentType: result.AgentType,
			TenantID:  result.TenantID,
		},
	})
}

// ════════════════════════════════════════════════════════════════
// AUTHED ROUTES (require visitor middleware)
// ════════════════════════════════════════════════════════════════

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	agentID := contextkey.VisitorAgentID(r.Context())
	tenantID := contextkey.TenantID(r.Context())
	cred, err := h.credentialUC.GetByAgent(r.Context(), tenantID, agentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if cred == nil {
		response.Error(w, apperror.New("CREDENTIAL_NOT_FOUND", "اعتبار یافت نشد", 404))
		return
	}
	response.OK(w, dto.ToCredentialResponse(cred))
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	jti := contextkey.SessionJTI(r.Context())
	if jti == "" {
		response.Error(w, apperror.New("MISSING_SESSION", "جلسه فعال یافت نشد", 401))
		return
	}
	if err := h.sessionUC.Logout(r.Context(), jti); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) MySessions(w http.ResponseWriter, r *http.Request) {
	agentID := contextkey.VisitorAgentID(r.Context())
	tenantID := contextkey.TenantID(r.Context())
	list, err := h.sessionUC.ListSessions(r.Context(), tenantID, agentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.SessionResponse, 0, len(list))
	for _, s := range list {
		result = append(result, dto.ToSessionResponse(s))
	}
	response.OK(w, result)
}

// ════════════════════════════════════════════════════════════════
// CREDENTIAL MANAGEMENT (admin routes, require user auth)
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListCredentials(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	list, err := h.credentialUC.List(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.CredentialResponse, 0, len(list))
	for _, c := range list {
		result = append(result, dto.ToCredentialResponse(c))
	}
	response.OK(w, result)
}

func (h *Handler) GetCredentialByAgent(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	cred, err := h.credentialUC.GetByAgent(r.Context(), tenantID, agentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if cred == nil {
		response.OK(w, nil)
		return
	}
	response.OK(w, dto.ToCredentialResponse(cred))
}

func (h *Handler) CreateCredential(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.CreateCredentialRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	created, err := h.credentialUC.Create(r.Context(), &domain.CreateCredentialInput{
		TenantID:  tenantID,
		AgentID:   agentID,
		Username:  req.Username,
		Password:  req.Password,
		IsActive:  req.IsActive,
		CreatedBy: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToCredentialResponse(created))
}

func (h *Handler) UpdateCredential(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req dto.UpdateCredentialRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	updated, err := h.credentialUC.Update(r.Context(), &domain.UpdateCredentialInput{
		TenantID: tenantID,
		AgentID:  agentID,
		Username: req.Username,
		Password: req.Password,
		IsActive: req.IsActive,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCredentialResponse(updated))
}

func (h *Handler) DeleteCredential(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.credentialUC.Delete(r.Context(), tenantID, agentID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) RevokeAgentSessions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.sessionUC.RevokeAllForAgent(r.Context(), tenantID, agentID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

func (h *Handler) ListAgentSessions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	agentID, err := uuid.Parse(chi.URLParam(r, "agentId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	list, err := h.sessionUC.ListSessions(r.Context(), tenantID, agentID)
	if err != nil {
		response.Error(w, err)
		return
	}
	result := make([]*dto.SessionResponse, 0, len(list))
	for _, s := range list {
		result = append(result, dto.ToSessionResponse(s))
	}
	response.OK(w, result)
}

// ─ helpers ────────────────────────────────────────────────────────

func getClientIP(r *http.Request) string {
	// X-Forwarded-For اولویت دارد (نگه‌داری فقط آدرس اول)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		for i, c := range xff {
			if c == ',' {
				return xff[:i]
			}
		}
		return xff
	}
	if xreal := r.Header.Get("X-Real-IP"); xreal != "" {
		return xreal
	}
	return r.RemoteAddr
}
