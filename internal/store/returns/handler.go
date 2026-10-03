package returns

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/pkg/storage"
)

// Handler — API برگشت (خرید یا فروش؛ دسترسی‌ها همان دسترسی‌های فاکتور اصلی)
type Handler struct {
	m     *Manager
	files storage.Storage
	base  string
	perm  string
}

func NewHandler(m *Manager, files storage.Storage) *Handler {
	return &Handler{m: m, files: files, base: "/store/" + string(m.kind) + "-returns", perm: "store:" + string(m.kind) + ":"}
}

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		// دسترسی شرکت (پنل مدیریت): ماژول فروشگاه و زیرمجموعه‌ی sal.invoices
		r.Use(middleware.RequireModule("SAL"), middleware.RequireFeature("sal.invoices"))
		read, create := middleware.RequirePermission(h.perm+"read"), middleware.RequirePermission(h.perm+"create")
		update, del := middleware.RequirePermission(h.perm+"update"), middleware.RequirePermission(h.perm+"delete")
		b := h.base
		r.With(read).Get(b, h.list)
		r.With(read).Get(b+"/meta", h.meta)
		r.With(read).Get(b+"/returnable/{invoiceId}", h.returnable)
		r.With(read).Get(b+"/{id}", h.get)
		r.With(create).Post(b, h.create)
		r.With(update).Put(b+"/{id}", h.update)
		r.With(del).Delete(b+"/{id}", h.delete)
		r.With(read).Get(b+"/{id}/attachment", h.attachment(invoicing.DownloadAttachment))
		r.With(update).Delete(b+"/{id}/attachment", h.attachment(invoicing.DeleteAttachment))
		r.With(update).Post(b+"/{id}/attachment", func(w http.ResponseWriter, r *http.Request) {
			rid, err := param(r, "id")
			if err != nil {
				response.Error(w, err)
				return
			}
			invoicing.UploadAttachment(w, r, h.files, h.m, contextkey.TenantID(r.Context()), rid, string(h.m.kind)+"-returns")
		})
	})
}

func param(r *http.Request, name string) (uuid.UUID, error) {
	v, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return v, nil
}

func optUUID(r *http.Request, name string) *uuid.UUID {
	if v, err := uuid.Parse(r.URL.Query().Get(name)); err == nil {
		return &v
	}
	return nil
}

func (h *Handler) attachment(fn func(http.ResponseWriter, *http.Request, storage.Storage, invoicing.AttachmentStore, uuid.UUID, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rid, err := param(r, "id")
		if err != nil {
			response.Error(w, err)
			return
		}
		fn(w, r, h.files, h.m, contextkey.TenantID(r.Context()), rid)
	}
}

func decode(r *http.Request) (*Input, error) {
	in := &Input{}
	if err := json.NewDecoder(r.Body).Decode(in); err != nil {
		return nil, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return in, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q, err := listquery.Parse(r.URL.Query(), ListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.m.List(r.Context(), contextkey.TenantID(r.Context()), q, r.URL.Query().Get("q"), optUUID(r, "original_invoice_id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

func (h *Handler) meta(w http.ResponseWriter, r *http.Request) {
	n, err := h.m.NextNumber(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"next_number": n, "max_attachment_bytes": invoicing.MaxAttachmentBytes})
}

func (h *Handler) returnable(w http.ResponseWriter, r *http.Request) {
	inv, err := param(r, "invoiceId")
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.m.Returnable(r.Context(), contextkey.TenantID(r.Context()), inv, optUUID(r, "exclude"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	rid, err := param(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.m.Get(r.Context(), contextkey.TenantID(r.Context()), rid)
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
	rid, err := param(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	in, err := decode(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.m.Update(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), rid, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	rid, err := param(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	key, err := h.m.Delete(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), rid)
	if err != nil {
		response.Error(w, err)
		return
	}
	if key != "" && h.files != nil {
		_ = h.files.Delete(r.Context(), key)
	}
	response.OK(w, map[string]bool{"deleted": true})
}
