package purchase

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/upload"
	"github.com/saas-accounting/backend/pkg/storage"
)

// MaxAttachmentBytes — حداکثر حجم پیوست فاکتور خرید
const MaxAttachmentBytes = 200 << 10

type Handler struct {
	m     *Manager
	files storage.Storage
}

func NewHandler(m *Manager, files storage.Storage) *Handler { return &Handler{m: m, files: files} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		read, create := middleware.RequirePermission("store:purchase:read"), middleware.RequirePermission("store:purchase:create")
		update, del := middleware.RequirePermission("store:purchase:update"), middleware.RequirePermission("store:purchase:delete")
		r.With(read).Get("/store/purchase-invoices", h.list)
		r.With(read).Get("/store/purchase-invoices/meta", h.meta)
		r.With(read).Get("/store/purchase-invoices/goods", h.goods)
		r.With(read).Get("/store/purchase-invoices/party-info/{partyId}", h.partyInfo)
		r.With(read).Get("/store/purchase-invoices/{id}", h.get)
		r.With(create).Post("/store/purchase-invoices", h.create)
		r.With(update).Put("/store/purchase-invoices/{id}", h.update)
		r.With(del).Delete("/store/purchase-invoices/{id}", h.delete)
		r.With(read).Get("/store/purchase-invoices/{id}/attachment", h.downloadAttachment)
		r.With(update).Post("/store/purchase-invoices/{id}/attachment", h.uploadAttachment)
		r.With(update).Delete("/store/purchase-invoices/{id}/attachment", h.deleteAttachment)
	})
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	v, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return v, nil
}

func decode(r *http.Request) (*Input, error) {
	in := &Input{}
	if err := json.NewDecoder(r.Body).Decode(in); err != nil {
		return nil, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return in, nil
}

// list GET — پروتکل مشترک فهرست + q (جست‌وجو) و party_id
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q, err := listquery.Parse(r.URL.Query(), ListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	var party *uuid.UUID
	if v, err := uuid.Parse(r.URL.Query().Get("party_id")); err == nil {
		party = &v
	}
	list, total, err := h.m.List(r.Context(), contextkey.TenantID(r.Context()), q, r.URL.Query().Get("q"), party)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

// meta GET — شماره‌ی پیشنهادی فاکتور بعدی و نرخ پیش‌فرض ارزش افزوده (پیش‌نمایش فرم)
func (h *Handler) meta(w http.ResponseWriter, r *http.Request) {
	tn := contextkey.TenantID(r.Context())
	n, err := h.m.NextNumber(r.Context(), tn)
	if err != nil {
		response.Error(w, err)
		return
	}
	rate, err := h.m.DefaultVATRate(r.Context(), tn)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"next_number": n, "default_vat_rate": rate, "max_attachment_bytes": MaxAttachmentBytes})
}

func (h *Handler) goods(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.m.SearchGoods(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("q"), limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) partyInfo(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "partyId")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.m.PartyInfo(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, p)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.m.Get(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.m.Create(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, v)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.m.Update(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	key, err := h.m.Delete(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if key != "" && h.files != nil {
		_ = h.files.Delete(r.Context(), key) // پس از commit؛ شکستش فاکتور را برنمی‌گرداند
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// uploadAttachment — یک فایل، حداکثر ۲۰۰ کیلوبایت، اعتبارسنجی مشترک پیوست‌ها؛ جایگزین فایل قبلی
func (h *Handler) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.files == nil {
		response.Error(w, apperror.New("STORAGE_UNAVAILABLE", "سرویس ذخیره‌ی فایل در دسترس نیست", 503))
		return
	}
	tooLarge := apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از ۲۰۰ کیلوبایت است", 413)
	r.Body = http.MaxBytesReader(w, r.Body, MaxAttachmentBytes+64<<10)
	if err := r.ParseMultipartForm(MaxAttachmentBytes + 64<<10); err != nil {
		response.Error(w, tooLarge)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل ارسال نشده", 400))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxAttachmentBytes+1))
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل ناخواناست", 400))
		return
	}
	if len(data) > MaxAttachmentBytes {
		response.Error(w, tooLarge)
		return
	}
	contentType, err := upload.Validate(header.Filename, data)
	if err != nil {
		response.Error(w, err)
		return
	}
	tn := contextkey.TenantID(r.Context())
	if _, err := h.m.Get(r.Context(), tn, id); err != nil {
		response.Error(w, err)
		return
	}
	key, err := h.files.Save(r.Context(), fmt.Sprintf("purchase-invoices/%s/%s", tn, id), header.Filename, contentType, bytes.NewReader(data))
	if err != nil {
		response.Error(w, apperror.New("UPLOAD_FAILED", "ذخیره‌ی فایل ناموفق بود", 500))
		return
	}
	old, err := h.m.SetAttachment(r.Context(), tn, id, key, filepath.Base(header.Filename), contentType, len(data))
	if err != nil {
		_ = h.files.Delete(r.Context(), key)
		response.Error(w, err)
		return
	}
	if old != "" {
		_ = h.files.Delete(r.Context(), old)
	}
	response.OK(w, map[string]any{"attachment_name": filepath.Base(header.Filename), "attachment_size": len(data)})
}

func (h *Handler) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	key, name, contentType, err := h.m.AttachmentKey(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if key == "" || h.files == nil {
		response.Error(w, apperror.New("NO_ATTACHMENT", "این فاکتور پیوست ندارد", 404))
		return
	}
	rc, err := h.files.Open(r.Context(), key)
	if err != nil {
		response.Error(w, apperror.New("ATTACHMENT_UNAVAILABLE", "فایل پیوست در دسترس نیست", 404))
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(name)))
	_, _ = io.Copy(w, rc)
}

func (h *Handler) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	old, err := h.m.SetAttachment(r.Context(), contextkey.TenantID(r.Context()), id, "", "", "", 0)
	if err != nil {
		response.Error(w, err)
		return
	}
	if old != "" && h.files != nil {
		_ = h.files.Delete(r.Context(), old)
	}
	response.OK(w, map[string]bool{"deleted": true})
}
