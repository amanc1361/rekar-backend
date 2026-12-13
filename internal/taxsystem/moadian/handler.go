package moadian

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// Handler — API «سامانه مالیاتی ← سامانه مودیان مالیاتی» (صف، ارسال گروهی، استعلام، تنظیمات)
type Handler struct {
	q *Queue
	s *Settings
}

func NewHandler(q *Queue, s *Settings) *Handler { return &Handler{q: q, s: s} }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("MOADIAN"))
		queue, config := middleware.RequireFeature("tax.moadian"), middleware.RequireFeature("tax.settings")
		read, send := middleware.RequirePermission("moadian:submit:read"), middleware.RequirePermission("moadian:submit:create")
		cfgRead, cfgWrite := middleware.RequirePermission("moadian:config:read"), middleware.RequirePermission("moadian:config:update")
		const b = "/tax/moadian"
		r.With(read, queue).Get(b+"/submissions", h.list)
		r.With(read, queue).Get(b+"/submissions/{id}", h.get)
		r.With(send, queue).Post(b+"/submissions/send", h.send)
		r.With(send, queue).Post(b+"/submissions/{id}/void", h.voidInvoice)
		r.With(read, queue).Post(b+"/submissions/inquire", h.inquire)
		r.With(read, queue).Post(b+"/submissions/workbench-status", h.workbenchStatus)
		r.With(send, queue).Post(b+"/submissions/{id}/payments", h.payment)
		r.With(read, queue).Get(b+"/submissions/{id}/payments", h.payments)
		r.With(read, queue).Get(b+"/reports/summary", h.report)
		r.With(read, queue).Get(b+"/invoice-catalog", h.invoiceCatalog)
		r.With(read, queue).Get(b+"/official-inquiries", h.officialInquiries)
		r.With(read, queue).Get(b+"/taxpayer", h.taxpayer)
		r.With(read, queue).Get(b+"/catalog/search", h.catalogSearch)
		r.With(read, queue).Get(b+"/official-units", h.officialUnits)
		r.With(read, queue).Get(b+"/item-codes", h.itemCodes)
		r.With(cfgWrite, queue).Put(b+"/item-codes", h.setItemCode)
		r.With(cfgWrite, queue).Delete(b+"/item-codes/{itemType}/{itemId}", h.deleteItemCode)
		r.With(cfgWrite, queue).Put(b+"/item-codes/bulk", h.setItemCodesBulk)
		r.With(read, queue).Get(b+"/unit-codes", h.unitCodes)
		r.With(cfgWrite, queue).Put(b+"/unit-codes", h.setUnitCode)
		r.With(cfgWrite, queue).Put(b+"/line-codes", h.setLineCodes)
		r.With(cfgRead, config).Get(b+"/settings", h.getSettings)
		r.With(cfgRead, config).Get(b+"/settings/audit", h.settingsAudit)
		r.With(cfgWrite, config).Put(b+"/settings", h.saveSettings)
		r.With(cfgWrite, config).Post(b+"/settings/key-material", h.generateKeyMaterial)
		r.With(cfgWrite, config).Post(b+"/settings/key-material/download", h.downloadKeyMaterial)
		r.With(cfgRead, config).Post(b+"/settings/test", h.test)
	})
}

// RegisterPlatformRoutes exposes management of the global official tax catalog
// only inside the platform-admin router. The caller registers these routes behind
// PlatformAdminHandler.AdminMW; tenant users must never be able to replace this
// shared dataset.
func (h *Handler) RegisterPlatformRoutes(r chi.Router) {
	const b = "/platform-admin/tax-catalog"
	r.Get(b+"/status", h.catalogStatus)
	r.Post(b+"/import", func(w http.ResponseWriter, r *http.Request) { h.catalogImport(w, r, true) })
	r.Post(b+"/supplement", func(w http.ResponseWriter, r *http.Request) { h.catalogImport(w, r, false) })
}

func (h *Handler) catalogSearch(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	var at int
	if raw := r.URL.Query().Get("at"); raw != "" {
		parsed, err := parseJalaliInt(raw, true)
		if err != nil {
			response.Error(w, bad("TAX_CATALOG_DATE_INVALID", err.Error()))
			return
		}
		at = *parsed
	}
	out, err := NewOfficialCatalog(h.q.db).Search(r.Context(), r.URL.Query().Get("q"), at, limit, offset)
	if err != nil {
		response.Error(w, err)
		return
	}
	if r.URL.Query().Get("paged") != "true" {
		response.OK(w, out.Items)
		return
	}
	response.OK(w, out)
}

func (h *Handler) catalogStatus(w http.ResponseWriter, r *http.Request) {
	out, err := NewOfficialCatalog(h.q.db).Status(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) officialUnits(w http.ResponseWriter, r *http.Request) {
	out, err := NewOfficialCatalog(h.q.db).Units(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) catalogImport(w http.ResponseWriter, r *http.Request, fullSnapshot bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxOfficialCatalogZIP+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		response.Error(w, bad("TAX_CATALOG_UPLOAD_INVALID", "فایل ZIP با فیلد file ارسال نشده است"))
		return
	}
	var tmp *os.File
	var sourceName string
	for {
		part, nextErr := mr.NextPart()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			response.Error(w, bad("TAX_CATALOG_UPLOAD_INVALID", "خواندن فایل بارگذاری‌شده ناموفق بود"))
			return
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		tmp, err = os.CreateTemp("", "rekar-tax-catalog-*.zip")
		if err == nil {
			sourceName = part.FileName()
			_, err = io.Copy(tmp, part)
		}
		part.Close()
		if tmp != nil {
			tmp.Close()
		}
		break
	}
	if tmp == nil || err != nil {
		if tmp != nil {
			os.Remove(tmp.Name())
		}
		response.Error(w, bad("TAX_CATALOG_UPLOAD_INVALID", "ذخیره موقت فایل ZIP ناموفق بود"))
		return
	}
	defer os.Remove(tmp.Name())
	out, err := NewOfficialCatalog(h.q.db).importZIP(r.Context(), tmp.Name(), sourceName, fullSnapshot)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) invoiceCatalog(w http.ResponseWriter, r *http.Request) {
	response.OK(w, h.q.InvoiceCatalog())
}

func (h *Handler) officialInquiries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	filter := InquiryFilter{UIDs: q["uid"], Start: parseDateParam(q.Get("from"), false), End: parseDateParam(q.Get("to"), true), Page: page, Size: size, Status: strings.ToUpper(q.Get("status"))}
	out, err := h.q.SearchInquiries(r.Context(), contextkey.TenantID(r.Context()), filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func parseDateParam(value string, end bool) time.Time {
	if value == "" {
		return time.Time{}
	}
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	}
	t, err := time.ParseInLocation("2006-01-02", value, loc)
	if err != nil {
		return time.Time{}
	}
	if end {
		return t.Add(24*time.Hour - time.Nanosecond)
	}
	return t
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	out, err := h.q.Report(r.Context(), contextkey.TenantID(r.Context()), parseDateParam(r.URL.Query().Get("from"), false), parseDateParam(r.URL.Query().Get("to"), true))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) taxpayer(w http.ResponseWriter, r *http.Request) {
	economicCode := strings.TrimSpace(r.URL.Query().Get("economic_code"))
	if economicCode == "" {
		response.Error(w, apperror.New("TAX_ECONOMIC_CODE_REQUIRED", "کد اقتصادی برای استعلام الزامی است", 400))
		return
	}
	out, err := h.q.Taxpayer(r.Context(), contextkey.TenantID(r.Context()), economicCode)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) workbenchStatus(w http.ResponseWriter, r *http.Request) {
	var in idsReq
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.q.RefreshInvoiceStatuses(r.Context(), contextkey.TenantID(r.Context()), in.IDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) payment(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Amount, Method, PaymentDate, TerminalNumber, ReferenceNumber string
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	amount, err := decimal.NewFromString(in.Amount)
	if err != nil {
		response.Error(w, apperror.New("TAX_PAYMENT_INVALID", "مبلغ پرداخت معتبر نیست", 400))
		return
	}
	date, err := time.Parse(time.RFC3339, in.PaymentDate)
	if err != nil {
		response.Error(w, apperror.New("TAX_PAYMENT_DATE_INVALID", "تاریخ پرداخت باید معتبر باشد", 400))
		return
	}
	out, err := h.q.Pay(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, &PaymentInput{
		Amount: amount, Method: in.Method, Date: date, TerminalNumber: in.TerminalNumber, ReferenceNumber: in.ReferenceNumber})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) payments(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.q.Payments(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) settingsAudit(w http.ResponseWriter, r *http.Request) {
	v, err := h.s.Audit(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	lq, err := listquery.Parse(r.URL.Query(), ListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.q.List(r.Context(), contextkey.TenantID(r.Context()), lq, r.URL.Query().Get("include_withdrawn") == "true")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: lq.Page, PerPage: lq.PageSize, Total: total, TotalPages: lq.TotalPages(total)})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	s, err := h.q.Get(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) voidInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, bad("INVALID_ID", "شناسه نامعتبر است"))
		return
	}
	tenant := contextkey.TenantID(r.Context())
	child, err := h.q.createVoid(r.Context(), tenant, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.q.SendSelectedWithRule(r.Context(), tenant, contextkey.UserID(r.Context()), []uuid.UUID{child}, "ordinary")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

type idsReq struct {
	IDs      []uuid.UUID `json:"ids"`
	SendRule string      `json:"send_rule"`
}

func (h *Handler) send(w http.ResponseWriter, r *http.Request) {
	var in idsReq
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if in.SendRule == "" {
		in.SendRule = "ordinary"
	}
	res, err := h.q.SendSelectedWithRule(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in.IDs, in.SendRule)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) inquire(w http.ResponseWriter, r *http.Request) {
	var in idsReq
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.q.Inquire(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in.IDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) itemCodes(w http.ResponseWriter, r *http.Request) {
	m, err := h.q.ItemCodes(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) setItemCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemType string    `json:"item_type"`
		ItemID   uuid.UUID `json:"item_id"`
		Code     string    `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.q.SetItemCode(r.Context(), contextkey.TenantID(r.Context()), in.ItemType, in.ItemID, in.Code); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}

func (h *Handler) deleteItemCode(w http.ResponseWriter, r *http.Request) {
	itemID, err := uuid.Parse(chi.URLParam(r, "itemId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if err := h.q.DeleteItemCode(r.Context(), contextkey.TenantID(r.Context()), chi.URLParam(r, "itemType"), itemID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) setItemCodesBulk(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemType string      `json:"item_type"`
		ItemIDs  []uuid.UUID `json:"item_ids"`
		ItemCode string      `json:"item_code"`
		UnitName string      `json:"unit_name"`
		UnitCode string      `json:"unit_code"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.q.SetLineCodesBulk(r.Context(), contextkey.TenantID(r.Context()), in.ItemType, in.ItemIDs, in.ItemCode, in.UnitName, in.UnitCode); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]int{"saved": len(in.ItemIDs)})
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	v, err := h.s.Get(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.s.Save(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) generateKeyMaterial(w http.ResponseWriter, r *http.Request) {
	var in KeyMaterialInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	v, err := h.s.GenerateAndOptionallySave(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	response.OK(w, v)
}

func (h *Handler) downloadKeyMaterial(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	material, err := h.s.SavedKeyMaterial(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, material)
}

func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	response.OK(w, h.s.Test(r.Context(), contextkey.TenantID(r.Context())))
}

func (h *Handler) unitCodes(w http.ResponseWriter, r *http.Request) {
	m, err := h.q.UnitCodes(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, m)
}

func (h *Handler) setUnitCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UnitName string `json:"unit_name"`
		Code     string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.q.SetUnitCode(r.Context(), contextkey.TenantID(r.Context()), in.UnitName, in.Code); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}

func (h *Handler) setLineCodes(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemType string    `json:"item_type"`
		ItemID   uuid.UUID `json:"item_id"`
		ItemCode string    `json:"item_code"`
		UnitName string    `json:"unit_name"`
		UnitCode string    `json:"unit_code"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.q.SetLineCodes(r.Context(), contextkey.TenantID(r.Context()), in.ItemType, in.ItemID, in.ItemCode, in.UnitName, in.UnitCode); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}
