package docshare

import (
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"encoding/json"
	"github.com/saas-accounting/backend/internal/shared/pdfrender"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — مدیریت لینک (عضو با مجوز خواندن همان نوع سند) و صفحه‌ی عمومی (بدون ورود)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"))
		r.Get("/document-shares", h.active)
		r.Post("/document-shares", h.create)
		r.Delete("/document-shares/{id}", h.revoke)
	})
	r.Get("/public/document-shares/{token}", h.public)
	r.Get("/public/document-shares/{token}/pdf", h.pdf)
}

// canRead — مجوز خواندن نوع سند (مالک همه را دارد)
func canRead(r *http.Request, docType string) error {
	return canWith(r, ReadPerm, docType)
}

// canManage — ساخت/ابطال لینک عمومی: مجوز ویرایش همان نوع سند
// (خواندن به‌تنهایی کافی نیست). سازنده‌ی لینک هم می‌تواند لینک
// خودش را باطل کند (ابطال افشا را کم می‌کند).
func canManage(r *http.Request, docType string, createdBy *uuid.UUID) error {
	if createdBy != nil && *createdBy == contextkey.UserID(r.Context()) {
		if ManagePerm[docType] == "" {
			return apperror.New("INVALID_DOC_TYPE", "نوع سند نامعتبر است", 400)
		}
		return nil
	}
	return canWith(r, ManagePerm, docType)
}

func canWith(r *http.Request, perms map[string]string, docType string) error {
	perm := perms[docType]
	if perm == "" {
		return apperror.New("INVALID_DOC_TYPE", "نوع سند نامعتبر است", 400)
	}
	if contextkey.IsOwner(r.Context()) || contextkey.HasPermission(r.Context(), perm) {
		return nil
	}
	return apperror.ErrForbidden
}

type docRef struct {
	DocType string    `json:"doc_type"`
	DocID   uuid.UUID `json:"doc_id"`
}

func (h *Handler) active(w http.ResponseWriter, r *http.Request) {
	ref := docRef{DocType: r.URL.Query().Get("doc_type")}
	id, err := uuid.Parse(r.URL.Query().Get("doc_id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	ref.DocID = id
	if err := canRead(r, ref.DocType); err != nil {
		response.Error(w, err)
		return
	}
	sh, err := h.svc.Active(r.Context(), contextkey.TenantID(r.Context()), ref.DocType, ref.DocID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, sh)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var ref docRef
	if err := json.NewDecoder(r.Body).Decode(&ref); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	if err := canManage(r, ref.DocType, nil); err != nil {
		response.Error(w, err)
		return
	}
	sh, err := h.svc.Create(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), ref.DocType, ref.DocID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, sh)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	docType, createdBy, err := h.svc.Lookup(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := canManage(r, docType, createdBy); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.svc.Revoke(r.Context(), contextkey.TenantID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) public(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Resolve(r.Context(), chi.URLParam(r, "token"), r.URL.Query().Get("view") != "0")
	if err != nil {
		response.Error(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	response.OK(w, out)
}

// ── PDF سمت سرور: Chrome صفحه‌ی حالت PDF فرانت را باز می‌کند (همان قالب و صفحه‌بندی چاپ) ──

var (
	pdfMu   sync.Mutex
	pdfLast = map[string]time.Time{}
)

// throttled — هر لینک حداکثر یک PDF در هر ۵ ثانیه (endpoint عمومی است و ساخت PDF سنگین)
func throttled(token string) bool {
	pdfMu.Lock()
	defer pdfMu.Unlock()
	now := time.Now()
	if t, ok := pdfLast[token]; ok && now.Sub(t) < 5*time.Second {
		return true
	}
	if len(pdfLast) > 5000 {
		pdfLast = map[string]time.Time{}
	}
	pdfLast[token] = now
	return false
}

func (h *Handler) pdf(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if !h.svc.Valid(r.Context(), token) {
		response.Error(w, apperror.New("NOT_FOUND", "این لینک معتبر نیست یا باطل شده است", 404))
		return
	}
	renderer := pdfrender.Get()
	front := os.Getenv("FRONTEND_INTERNAL_URL")
	if renderer == nil || front == "" {
		response.Error(w, apperror.New("PDF_UNAVAILABLE", "تولید PDF روی سرور فعال نیست؛ از دکمه‌ی «چاپ / ذخیره PDF» استفاده کنید", 503))
		return
	}
	if throttled(token) {
		response.Error(w, apperror.New("TOO_MANY_REQUESTS", "چند ثانیه‌ی دیگر دوباره تلاش کنید", 429))
		return
	}
	target := strings.TrimRight(front, "/") + "/s/" + url.PathEscape(token) + "?pdf=1"
	if err := renderer.RenderPageToPDF(r.Context(), target, "html.ps-printing .ps-page", w, "rekar-document.pdf"); err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
	}
}
