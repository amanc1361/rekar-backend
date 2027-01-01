package fixedassets

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/upload"
	"github.com/saas-accounting/backend/pkg/storage"
)

// Handler — API دارایی ثابت (همه زیر محافظ ماژول FA؛ هر مسیر مجوز خودش)
type Handler struct {
	svc     *Service
	storage storage.Storage
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// SetStorage — زیرساخت ذخیره‌سازی مشترک پروژه برای پیوست‌ها
func (h *Handler) SetStorage(st storage.Storage) { h.storage = st }

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("FA"))
		perm := func(code string) func(http.Handler) http.Handler { return middleware.RequirePermission(code) }

		r.With(perm("fa:category:read")).Get("/fixed-assets/categories", h.listCategories)
		r.With(perm("fa:category:read")).Get("/fixed-assets/categories/{id}", h.getCategory)
		r.With(perm("fa:category:create")).Post("/fixed-assets/categories", h.createCategory)
		r.With(perm("fa:category:create")).Post("/fixed-assets/categories/defaults", h.seedCategories)
		r.With(perm("fa:category:update")).Put("/fixed-assets/categories/{id}", h.updateCategory)
		r.With(perm("fa:category:delete")).Delete("/fixed-assets/categories/{id}", h.deleteCategory)

		r.With(perm("fa:asset:read")).Get("/fixed-assets/details", h.searchDetails)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/locations", h.listLocations)
		r.With(perm("fa:location:manage")).Post("/fixed-assets/locations", h.saveLocation)
		r.With(perm("fa:location:manage")).Put("/fixed-assets/locations/{id}", h.saveLocation)
		r.With(perm("fa:location:manage")).Delete("/fixed-assets/locations/{id}", h.deleteLocation)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/custodians", h.listCustodians)
		r.With(perm("fa:location:manage")).Post("/fixed-assets/custodians", h.saveCustodian)
		r.With(perm("fa:location:manage")).Put("/fixed-assets/custodians/{id}", h.saveCustodian)
		r.With(perm("fa:location:manage")).Delete("/fixed-assets/custodians/{id}", h.deleteCustodian)

		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets", h.listAssets)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets/{id}", h.getAsset)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets/{id}/history", h.history)
		r.With(perm("fa:asset:create")).Post("/fixed-assets/assets", h.createAsset)
		r.With(perm("fa:asset:update")).Put("/fixed-assets/assets/{id}", h.updateAsset)
		r.With(perm("fa:asset:delete")).Delete("/fixed-assets/assets/{id}", h.deleteAsset)

		// چرخه‌ی عمر
		r.With(perm("fa:asset:acquire")).Post("/fixed-assets/assets/{id}/acquire", h.acquire)
		r.With(perm("fa:asset:acquire")).Post("/fixed-assets/assets/{id}/opening", h.opening)
		r.With(perm("fa:asset:acquire")).Post("/fixed-assets/assets/{id}/add-cost", h.addCost)
		r.With(perm("fa:asset:acquire")).Post("/fixed-assets/assets/{id}/capitalize", h.capitalize)
		r.With(perm("fa:transfer:create")).Post("/fixed-assets/assets/{id}/transfer", h.transfer)
		r.With(perm("fa:revaluation:manage")).Post("/fixed-assets/assets/{id}/revalue", h.revalue)
		r.With(perm("fa:impairment:manage")).Post("/fixed-assets/assets/{id}/impair", h.impair)
		r.With(perm("fa:sale:create")).Post("/fixed-assets/assets/{id}/sell", h.sell)
		r.With(perm("fa:disposal:create")).Post("/fixed-assets/assets/{id}/dispose", h.dispose)

		// پیوست‌ها
		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets/{id}/attachments", h.listAttachments)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/assets/{id}/attachments/{attID}/download", h.downloadAttachment)
		r.With(perm("fa:asset:update")).Post("/fixed-assets/assets/{id}/attachments", h.addAttachment)
		r.With(perm("fa:asset:update")).Delete("/fixed-assets/assets/{id}/attachments/{attID}", h.deleteAttachment)

		// استهلاک
		r.With(perm("fa:depreciation:read")).Get("/fixed-assets/depreciation/runs", h.listRuns)
		r.With(perm("fa:depreciation:read")).Get("/fixed-assets/depreciation/runs/{id}", h.getRun)
		r.With(perm("fa:depreciation:run")).Post("/fixed-assets/depreciation/preview", h.previewDepreciation)
		r.With(perm("fa:depreciation:finalize")).Post("/fixed-assets/depreciation/runs", h.postDepreciation)
		r.With(perm("fa:depreciation:finalize")).Post("/fixed-assets/depreciation/runs/{id}/cancel", h.cancelRun)

		// شمارش فیزیکی
		r.With(perm("fa:asset:read")).Get("/fixed-assets/counts", h.listCounts)
		r.With(perm("fa:asset:read")).Get("/fixed-assets/counts/{id}", h.getCount)
		r.With(perm("fa:count:manage")).Post("/fixed-assets/counts", h.createCount)
		r.With(perm("fa:count:manage")).Put("/fixed-assets/counts/{id}/lines/{lineID}", h.updateCountLine)
		r.With(perm("fa:count:manage")).Post("/fixed-assets/counts/{id}/close", h.closeCount)

		// گزارش‌ها
		r.With(perm("fa:report:read")).Get("/fixed-assets/reports", h.reportCatalog)
		r.With(perm("fa:report:read")).Get("/fixed-assets/reports/{name}", h.report)
	})
}

func pathID(r *http.Request) (uuid.UUID, error) {
	v, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return v, nil
}

func decodeInto(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

func tenant(r *http.Request) uuid.UUID { return contextkey.TenantID(r.Context()) }

// canSeeCosts — بها و ارزش دفتری فقط برای دارنده‌ی fa:cost:read (مالک همیشه)
func canSeeCosts(r *http.Request) bool { return middleware.Allowed(r.Context(), "fa:cost:read") }

func maskCosts(a *Asset) {
	a.Cost, a.AccumulatedDep, a.AccumulatedImpairment, a.RevaluationSurplus, a.NetBookValue = decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	a.SalvageValue = decimal.Zero
}

// ── گروه ──

func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCategories(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) getCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.GetCategory(r.Context(), tenant(r), id)
	respond(w, out, err)
}

func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var in CategoryInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.CreateCategory(r.Context(), tenant(r), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in CategoryInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.UpdateCategory(r.Context(), tenant(r), id, in)
	respond(w, out, err)
}

func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteCategory(r.Context(), tenant(r), id))
}

// ── محل و تحویل‌گیرنده ──

func (h *Handler) listLocations(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListLocations(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) saveLocation(w http.ResponseWriter, r *http.Request) {
	var in LocationInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	var idp *uuid.UUID
	if chi.URLParam(r, "id") != "" {
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		idp = &id
	}
	id, err := h.svc.SaveLocation(r.Context(), tenant(r), idp, in)
	respond(w, map[string]any{"id": id}, err)
}

func (h *Handler) deleteLocation(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteLocation(r.Context(), tenant(r), id))
}

func (h *Handler) listCustodians(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCustodians(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) saveCustodian(w http.ResponseWriter, r *http.Request) {
	var in CustodianInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	var idp *uuid.UUID
	if chi.URLParam(r, "id") != "" {
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		idp = &id
	}
	id, err := h.svc.SaveCustodian(r.Context(), tenant(r), idp, in)
	respond(w, map[string]any{"id": id}, err)
}

func (h *Handler) deleteCustodian(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteCustodian(r.Context(), tenant(r), id))
}

// ── دارایی ──

func optUUID(v string) *uuid.UUID {
	if id, err := uuid.Parse(v); err == nil {
		return &id
	}
	return nil
}

func (h *Handler) listAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 50
	}
	f := AssetFilter{Search: q.Get("q"), CategoryID: optUUID(q.Get("category_id")), LocationID: optUUID(q.Get("location_id")),
		CustodianID: optUUID(q.Get("custodian_id")), Status: q.Get("status"), Limit: per, Offset: (page - 1) * per}
	list, total, err := h.svc.ListAssets(r.Context(), tenant(r), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !canSeeCosts(r) {
		for _, a := range list {
			maskCosts(a)
		}
	}
	response.OKWithMeta(w, list, &response.Meta{Page: page, PerPage: per, Total: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

func (h *Handler) getAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.svc.GetAsset(r.Context(), tenant(r), id)
	if err == nil && !canSeeCosts(r) {
		maskCosts(a)
	}
	respond(w, a, err)
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.History(r.Context(), tenant(r), id)
	if err == nil && !canSeeCosts(r) {
		out.Events = []*Event{}
	}
	respond(w, out, err)
}

func (h *Handler) createAsset(w http.ResponseWriter, r *http.Request) {
	var in AssetInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.svc.CreateAsset(r.Context(), tenant(r), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, a)
}

func (h *Handler) updateAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in AssetInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.svc.UpdateAsset(r.Context(), tenant(r), id, in)
	respond(w, a, err)
}

func (h *Handler) deleteAsset(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.DeleteAsset(r.Context(), tenant(r), id))
}

func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func noContent(w http.ResponseWriter, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── چرخه‌ی عمر ──

func (h *Handler) op(w http.ResponseWriter, r *http.Request, in any, fn func(uuid.UUID, uuid.UUID, uuid.UUID) (*Asset, error)) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := decodeInto(r, in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := fn(tenant(r), contextkey.UserID(r.Context()), id)
	if err == nil && !canSeeCosts(r) {
		maskCosts(a)
	}
	respond(w, a, err)
}

func (h *Handler) acquire(w http.ResponseWriter, r *http.Request) {
	var in AcquireInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Acquire(r.Context(), t, u, id, in) })
}
func (h *Handler) opening(w http.ResponseWriter, r *http.Request) {
	var in OpeningInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Opening(r.Context(), t, u, id, in) })
}
func (h *Handler) addCost(w http.ResponseWriter, r *http.Request) {
	var in AddCostInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.AddCost(r.Context(), t, u, id, in) })
}
func (h *Handler) capitalize(w http.ResponseWriter, r *http.Request) {
	var in CapitalizeInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Capitalize(r.Context(), t, u, id, in) })
}
func (h *Handler) transfer(w http.ResponseWriter, r *http.Request) {
	var in TransferInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Transfer(r.Context(), t, u, id, in) })
}
func (h *Handler) revalue(w http.ResponseWriter, r *http.Request) {
	var in RevalueInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Revalue(r.Context(), t, u, id, in) })
}
func (h *Handler) impair(w http.ResponseWriter, r *http.Request) {
	var in ImpairInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Impair(r.Context(), t, u, id, in) })
}
func (h *Handler) sell(w http.ResponseWriter, r *http.Request) {
	var in DisposeInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Sell(r.Context(), t, u, id, in) })
}
func (h *Handler) dispose(w http.ResponseWriter, r *http.Request) {
	var in DisposeInput
	h.op(w, r, &in, func(t, u, id uuid.UUID) (*Asset, error) { return h.svc.Dispose(r.Context(), t, u, id, in) })
}

// ── پیوست‌ها ──

const maxAttachmentBytes = 2 << 20

var allowedAttachmentTypes = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true, "image/webp": true,
	"application/msword": true, "application/vnd.openxmlformats-officedocument.wordprocessingml.document": true}

func (h *Handler) listAttachments(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.ListAttachments(r.Context(), h.storage, tenant(r), id)
	respond(w, out, err)
}

func (h *Handler) addAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل حداکثر ۲ مگابایت است", 400))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("FILE_REQUIRED", "فایل ارسال نشده است", 400))
		return
	}
	defer file.Close()
	if header.Size > maxAttachmentBytes {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل حداکثر ۲ مگابایت است", 400))
		return
	}
	ct := header.Header.Get("Content-Type")
	if !allowedAttachmentTypes[ct] {
		response.Error(w, apperror.New("FILE_TYPE", "فقط PDF، تصویر یا Word مجاز است", 400))
		return
	}
	a, err := h.svc.AddAttachment(r.Context(), h.storage, tenant(r), contextkey.UserID(r.Context()), id, r.FormValue("kind"), header.Filename, ct, header.Size, file)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, a)
}

// downloadAttachment — GET /fixed-assets/assets/{id}/attachments/{attID}/download
// استریم احرازشده با مجوز fa:asset:read؛ URL عمومی ساخته نمی‌شود.
func (h *Handler) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	att, err := uuid.Parse(chi.URLParam(r, "attID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	rc, a, err := h.svc.OpenAttachment(r.Context(), h.storage, tenant(r), id, att)
	if err != nil {
		response.Error(w, err)
		return
	}
	upload.ServeDownload(w, rc, a.FileName, a.ContentType, a.SizeBytes)
}

func (h *Handler) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	att, err := uuid.Parse(chi.URLParam(r, "attID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	noContent(w, h.svc.DeleteAttachment(r.Context(), h.storage, tenant(r), id, att))
}

// ── استهلاک ──

type depreciationReq struct {
	From       time.Time   `json:"from"`
	To         time.Time   `json:"to"`
	CategoryID *uuid.UUID  `json:"category_id"`
	LocationID *uuid.UUID  `json:"location_id"`
	AssetIDs   []uuid.UUID `json:"asset_ids"`
	Notes      string      `json:"notes"`
}

func (req depreciationReq) filter() DepreciationFilter {
	return DepreciationFilter{CategoryID: req.CategoryID, LocationID: req.LocationID, AssetIDs: req.AssetIDs}
}

func (h *Handler) previewDepreciation(w http.ResponseWriter, r *http.Request) {
	var req depreciationReq
	if err := decodeInto(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.PreviewDepreciation(r.Context(), tenant(r), req.From, req.To, req.filter())
	respond(w, out, err)
}

func (h *Handler) postDepreciation(w http.ResponseWriter, r *http.Request) {
	var req depreciationReq
	if err := decodeInto(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.PostDepreciation(r.Context(), tenant(r), contextkey.UserID(r.Context()), req.From, req.To, req.filter(), req.Notes)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) listRuns(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListRuns(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) getRun(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	run, err := h.svc.GetRun(r.Context(), tenant(r), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	lines, err := h.svc.RunLines(r.Context(), tenant(r), id)
	respond(w, map[string]any{"run": run, "lines": lines}, err)
}

func (h *Handler) cancelRun(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.CancelRun(r.Context(), tenant(r), id))
}

// ── شمارش ──

func (h *Handler) listCounts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListCounts(r.Context(), tenant(r))
	respond(w, out, err)
}

func (h *Handler) getCount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.GetCount(r.Context(), tenant(r), id)
	respond(w, out, err)
}

func (h *Handler) createCount(w http.ResponseWriter, r *http.Request) {
	var in CountInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.CreateCount(r.Context(), tenant(r), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) updateCountLine(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	line, err := uuid.Parse(chi.URLParam(r, "lineID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in CountLineInput
	if err := decodeInto(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.UpdateCountLine(r.Context(), tenant(r), id, line, in))
}

func (h *Handler) closeCount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	noContent(w, h.svc.CloseCount(r.Context(), tenant(r), id))
}

// ── گزارش‌ها ──

func (h *Handler) reportCatalog(w http.ResponseWriter, r *http.Request) {
	response.OK(w, ReportCatalog)
}

func optDate(v string) *time.Time {
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return &t
	}
	return nil
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 1000 {
		per = 100
	}
	f := ReportFilter{From: optDate(q.Get("from")), To: optDate(q.Get("to")), AsOf: optDate(q.Get("as_of")),
		CategoryID: optUUID(q.Get("category_id")), LocationID: optUUID(q.Get("location_id")), CustodianID: optUUID(q.Get("custodian_id")),
		CostCenterID: optUUID(q.Get("cost_center_id")), AssetID: optUUID(q.Get("asset_id")), Status: q.Get("status"), Limit: per, Offset: (page - 1) * per}
	rep, err := h.svc.RunReport(r.Context(), tenant(r), chi.URLParam(r, "name"), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !canSeeCosts(r) { // مبالغ فقط با مجوز مشاهده‌ی بها
		money := map[string]bool{}
		for _, c := range rep.Columns {
			if c.Type == "money" {
				money[c.Key] = true
			}
		}
		for _, row := range rep.Rows {
			for k := range money {
				row[k] = nil
			}
		}
		rep.Totals = map[string]any{}
	}
	response.OKWithMeta(w, rep, &response.Meta{Page: page, PerPage: per, Total: rep.Total, TotalPages: int((rep.Total + int64(per) - 1) / int64(per))})
}

func (h *Handler) searchDetails(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	out, err := h.svc.SearchDetails(r.Context(), tenant(r), q.Get("kind"), q.Get("q"), limit)
	respond(w, out, err)
}

func (h *Handler) seedCategories(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.SeedDefaultCategories(r.Context(), tenant(r))
	respond(w, map[string]int{"created": n}, err)
}
