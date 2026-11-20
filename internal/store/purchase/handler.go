package purchase

import (
	"encoding/json"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/storage"
)

// MaxAttachmentBytes — حداکثر حجم اصل فاکتور خرید
const MaxAttachmentBytes = 10 << 20

func (*Manager) AttachmentLimit() int64 { return MaxAttachmentBytes }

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
		read, create := middleware.RequirePermission("store:purchase:read"), middleware.RequirePermission("store:purchase:create")
		update, del := middleware.RequirePermission("store:purchase:update"), middleware.RequirePermission("store:purchase:delete")
		r.With(read).Get("/store/purchase-invoices", h.list)
		r.With(read).Get("/store/purchase-invoices/meta", h.meta)
		r.With(read).Get("/store/purchase-invoices/goods", h.goods)
		r.With(read).Post("/store/purchase-invoices/stock", h.stock)
		r.With(read).Get("/store/purchase-invoices/party-info/{partyId}", h.partyInfo)
		r.With(read).Get("/store/purchase-invoices/{id}", h.get)
		r.With(create).Post("/store/purchase-invoices", h.create)
		r.With(create, middleware.RequireModule("MOADIAN"), middleware.RequireFeature("tax.moadian"), middleware.RequirePermission("moadian:config:update")).Post("/store/purchase-invoices/with-tax-mappings", h.createWithTaxMappings)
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

func decode(r *http.Request, allowMappings bool) (*Input, error) {
	in := &Input{}
	if err := json.NewDecoder(r.Body).Decode(in); err != nil {
		return nil, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	if len(in.TaxMappings) > 0 && !allowMappings {
		return nil, apperror.New("TAX_MAPPING_DENIED", "ثبت شناسه به دسترسی تنظیمات مودیان نیاز دارد", 403)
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
	list, err := h.m.SearchGoods(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("q"), limit, optUUID(r, "warehouse_id"))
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
	h.createInvoice(w, r, false)
}

func (h *Handler) createWithTaxMappings(w http.ResponseWriter, r *http.Request) {
	h.createInvoice(w, r, true)
}

func (h *Handler) createInvoice(w http.ResponseWriter, r *http.Request, allowMappings bool) {
	in, err := decode(r, allowMappings)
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
	in, err := decode(r, false)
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

// uploadAttachment — یک فایل، حداکثر ۱۰ مگابایت، اعتبارسنجی مشترک پیوست‌ها؛ جایگزین فایل قبلی
func (h *Handler) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	invoicing.UploadAttachment(w, r, h.files, h.m, contextkey.TenantID(r.Context()), id, "purchase-invoices")
}

func (h *Handler) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	invoicing.DownloadAttachment(w, r, h.files, h.m, contextkey.TenantID(r.Context()), id)
}

func (h *Handler) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	invoicing.DeleteAttachment(w, r, h.files, h.m, contextkey.TenantID(r.Context()), id)
}

// optUUID — پارامتر اختیاری شناسه در query
func optUUID(r *http.Request, name string) *uuid.UUID {
	if v, err := uuid.Parse(r.URL.Query().Get(name)); err == nil {
		return &v
	}
	return nil
}

// stock POST — موجودی چند (کالا، انبار) در یک درخواست
func (h *Handler) stock(w http.ResponseWriter, r *http.Request) {
	var keys []invoicing.StockKey
	if err := json.NewDecoder(r.Body).Decode(&keys); err != nil || len(keys) > 500 {
		response.Error(w, apperror.New("INVALID_JSON", "فهرست کالا/انبار نامعتبر است (حداکثر ۵۰۰)", 400))
		return
	}
	l, err := h.m.StockLevels(r.Context(), contextkey.TenantID(r.Context()), keys)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, l)
}
