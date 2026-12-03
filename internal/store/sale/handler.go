package sale

import (
	"encoding/json"
	"net/http"
	"strconv"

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

type Handler struct {
	m     *Manager
	files storage.Storage
}

func NewHandler(m *Manager, files storage.Storage) *Handler { return &Handler{m: m, files: files} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		// دسترسی شرکت (پنل مدیریت): ماژول فروشگاه و زیرمجموعه‌ی sal.invoices
		r.Use(middleware.RequireModule("SAL"), middleware.RequireFeature("sal.invoices"))
		read, create := middleware.RequirePermission("store:sale:read"), middleware.RequirePermission("store:sale:create")
		update, del := middleware.RequirePermission("store:sale:update"), middleware.RequirePermission("store:sale:delete")
		const b = "/store/sale-invoices"
		r.With(read).Get(b, h.list)
		r.With(read).Get(b+"/meta", h.meta)
		r.With(read).Get(b+"/goods", h.goods)
		r.With(read).Get(b+"/barcode/{code}", h.barcode)
		r.With(read).Post(b+"/stock", h.stock)
		r.With(read).Get(b+"/party-info/{partyId}", h.partyInfo)
		r.With(read).Get(b+"/{id}", h.get)
		r.With(create).Post(b, h.create)
		r.With(update).Put(b+"/{id}", h.update)
		r.With(del).Delete(b+"/{id}", h.delete)
		r.With(read).Get(b+"/{id}/attachment", h.attachment(invoicing.DownloadAttachment))
		r.With(update).Delete(b+"/{id}/attachment", h.attachment(invoicing.DeleteAttachment))
		r.With(update).Post(b+"/{id}/attachment", func(w http.ResponseWriter, r *http.Request) {
			id, err := param(r, "id")
			if err != nil {
				response.Error(w, err)
				return
			}
			invoicing.UploadAttachment(w, r, h.files, h.m, contextkey.TenantID(r.Context()), id, "sale-invoices")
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

func (h *Handler) attachment(fn func(http.ResponseWriter, *http.Request, storage.Storage, invoicing.AttachmentStore, uuid.UUID, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := param(r, "id")
		if err != nil {
			response.Error(w, err)
			return
		}
		fn(w, r, h.files, h.m, contextkey.TenantID(r.Context()), id)
	}
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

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

func (h *Handler) meta(w http.ResponseWriter, r *http.Request) {
	m, err := h.m.Meta(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	m["max_attachment_bytes"] = invoicing.MaxAttachmentBytes
	response.OK(w, m)
}

func (h *Handler) goods(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	g, err := h.m.SearchGoods(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("q"), limit, optUUID(r, "warehouse_id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, g)
}

// barcode GET — تطابق دقیق برای اسکنر؛ یافت نشد = data null (هشدار غیرمسدودکننده در فرم)
func (h *Handler) barcode(w http.ResponseWriter, r *http.Request) {
	g, err := h.m.FindByBarcode(r.Context(), contextkey.TenantID(r.Context()), chi.URLParam(r, "code"), optUUID(r, "warehouse_id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, g)
}

// stock POST — موجودی چند (کالا، انبار) در یک درخواست
func (h *Handler) stock(w http.ResponseWriter, r *http.Request) {
	var keys []invoicing.StockKey
	if err := decode(r, &keys); err != nil {
		response.Error(w, err)
		return
	}
	if len(keys) > 500 {
		response.Error(w, apperror.New("TOO_MANY", "حداکثر ۵۰۰ ردیف", 400))
		return
	}
	l, err := h.m.StockLevels(r.Context(), contextkey.TenantID(r.Context()), keys)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, l)
}

func (h *Handler) partyInfo(w http.ResponseWriter, r *http.Request) {
	id, err := param(r, "partyId")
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
	id, err := param(r, "id")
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
	in := &Input{}
	if err := decode(r, in); err != nil {
		response.Error(w, err)
		return
	}
	if in.SourceProformaID != nil && !middleware.Allowed(r.Context(), "store:proforma:convert") {
		response.Error(w, apperror.New("PERMISSION_DENIED", "شما اجازه‌ی تبدیل پیش‌فاکتور به فاکتور فروش را ندارید", 403))
		return
	}
	// Invoice entry calculates VAT from item settings; cash registers and shop
	// orders retain their separate policies when calling the manager directly.
	in.VATEnabled = true
	v, err := h.m.Create(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, v)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := param(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	in := &Input{}
	if err := decode(r, in); err != nil {
		response.Error(w, err)
		return
	}
	in.VATEnabled = true
	v, err := h.m.Update(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := param(r, "id")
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
		_ = h.files.Delete(r.Context(), key)
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// optUUID — پارامتر اختیاری شناسه در query
func optUUID(r *http.Request, name string) *uuid.UUID {
	if v, err := uuid.Parse(r.URL.Query().Get(name)); err == nil {
		return &v
	}
	return nil
}
