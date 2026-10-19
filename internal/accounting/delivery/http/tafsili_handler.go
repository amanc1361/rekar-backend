package http

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ── سرفصل تفصیلی ──────────────────────────────────────────────────

// SetTafsilis — تزریق repository تفصیلی
func (h *Handler) SetTafsilis(r domain.TafsiliRepository) { h.tafsilis = r }

type tafsiliTypeDTO struct {
	ID   int16  `json:"id"`
	Name string `json:"name"`
}

type tafsiliDTO struct {
	ID       uuid.UUID  `json:"id"`
	TypeID   int16      `json:"type_id"`
	TypeName string     `json:"type_name"`
	MoenID   *uuid.UUID `json:"moen_id"`
	MoenCode string     `json:"moen_code"`
	MoenName string     `json:"moen_name"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	// Rsv — ساخته‌ی برنامه؛ فرانت پیش از ویرایش/حذف هشدار می‌دهد
	Rsv       bool      `json:"rsv"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

func toTafsiliDTO(t *domain.Tafsili) tafsiliDTO {
	return tafsiliDTO{
		ID: t.ID, TypeID: t.TypeID, TypeName: t.TypeName,
		MoenID: t.MoenID, MoenCode: t.MoenCode, MoenName: t.MoenName,
		Code: t.Code, Name: t.Name, Rsv: t.Rsv, IsActive: t.IsActive, CreatedAt: t.CreatedAt,
	}
}

func toTafsiliDTOs(list []*domain.Tafsili) []tafsiliDTO {
	out := make([]tafsiliDTO, 0, len(list))
	for _, t := range list {
		out = append(out, toTafsiliDTO(t))
	}
	return out
}

func (h *Handler) tafsiliReady(w http.ResponseWriter) bool {
	if h.tafsilis == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "تفصیلی در دسترس نیست", 503))
		return false
	}
	return true
}

// ListTafsiliTypes GET /accounting/tafsili-types
func (h *Handler) ListTafsiliTypes(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	types, err := h.tafsilis.ListTypes(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]tafsiliTypeDTO, 0, len(types))
	for _, t := range types {
		out = append(out, tafsiliTypeDTO{ID: t.ID, Name: t.Name})
	}
	response.OK(w, out)
}

// ListTafsilis GET /accounting/tafsilis?tafsili_type=&moen_id=&q=&active_only=
func (h *Handler) ListTafsilis(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	q := r.URL.Query()
	f := domain.TafsiliFilter{Search: q.Get("q"), ActiveOnly: q.Get("active_only") == "true"}
	typ, err := parseTafsiliType(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	f.TypeID = typ
	if raw := q.Get("moen_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		f.MoenID = &id
	}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil {
		f.Limit = n
	}
	list, err := h.tafsilis.List(r.Context(), contextkey.TenantID(r.Context()), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTafsiliDTOs(list))
}

// AccessibleTafsilis GET /accounting/tafsilis/accessible?moen_id=&q=
// تفصیلی‌هایی که روی این معین قابل ثبت‌اند — برای انتخابگر ردیف سند
func (h *Handler) AccessibleTafsilis(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	moenID, err := uuid.Parse(r.URL.Query().Get("moen_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_MOEN", "معین نامعتبر است", 400))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.tafsilis.ListAccessibleForMoen(r.Context(), contextkey.TenantID(r.Context()),
		moenID, r.URL.Query().Get("q"), limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTafsiliDTOs(list))
}

type createTafsiliReq struct {
	TypeID int16   `json:"type_id"`
	MoenID *string `json:"moen_id"`
	Code   string  `json:"code"` // خالی = کد بعدی خودکار
	Name   string  `json:"name"`
}

// CreateTafsili POST /accounting/tafsilis
func (h *Handler) CreateTafsili(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	var req createTafsiliReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.Error(w, apperror.New("NAME_REQUIRED", "شرح تفصیلی الزامی است", 400))
		return
	}
	in := &domain.CreateTafsiliInput{
		TenantID: contextkey.TenantID(r.Context()),
		TypeID:   req.TypeID, Code: req.Code, Name: req.Name,
		Rsv: false, // ساخته‌ی کاربر
	}
	if req.MoenID != nil && *req.MoenID != "" {
		id, err := uuid.Parse(*req.MoenID)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		in.MoenID = &id
	}
	t, err := h.tafsilis.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, toTafsiliDTO(t))
}

type updateTafsiliReq struct {
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

// UpdateTafsili PUT /accounting/tafsilis/{id}
// کد و نوع و معین قابل تغییر نیستند: سندهای ثبت‌شده به آن‌ها بسته‌اند.
func (h *Handler) UpdateTafsili(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var req updateTafsiliReq
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		response.Error(w, apperror.New("NAME_REQUIRED", "شرح تفصیلی الزامی است", 400))
		return
	}
	t, err := h.tafsilis.Update(r.Context(), contextkey.TenantID(r.Context()), id, req.Name, req.IsActive)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTafsiliDTO(t))
}

// DeleteTafsili DELETE /accounting/tafsilis/{id}
func (h *Handler) DeleteTafsili(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.tafsilis.Delete(r.Context(), contextkey.TenantID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// GetMoenTafsiliTypes GET /accounting/accounts/{id}/tafsili-types
func (h *Handler) GetMoenTafsiliTypes(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	types, err := h.tafsilis.MoenTypes(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"type_ids": types})
}

// SetMoenTafsiliTypes PUT /accounting/accounts/{id}/tafsili-types
func (h *Handler) SetMoenTafsiliTypes(w http.ResponseWriter, r *http.Request) {
	if !h.tafsiliReady(w) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var req struct {
		TypeIDs []int16 `json:"type_ids"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.tafsilis.SetMoenTypes(r.Context(), contextkey.TenantID(r.Context()), id, req.TypeIDs); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"type_ids": req.TypeIDs})
}
