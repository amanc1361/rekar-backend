package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/fixedassets/delivery/dto"
	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/fixedassets/usecase"
	"github.com/saas-accounting/backend/internal/fixedassets/usecase/reports"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	category    *usecase.CategoryUseCase
	asset       *usecase.AssetUseCase
	depPeriod   *usecase.DepPeriodUseCase
	disposal    *usecase.DisposalUseCase
	maintenance *usecase.MaintenanceUseCase
	reports     *reports.UseCase
}

func NewHandler(
	category *usecase.CategoryUseCase,
	asset *usecase.AssetUseCase,
	depPeriod *usecase.DepPeriodUseCase,
	disposal *usecase.DisposalUseCase,
	maintenance *usecase.MaintenanceUseCase,
	reports *reports.UseCase,
) *Handler {
	return &Handler{
		category: category, asset: asset, depPeriod: depPeriod,
		disposal: disposal, maintenance: maintenance, reports: reports,
	}
}

func tenantFromCtx(r *http.Request) (uuid.UUID, error) {
	t := contextkey.TenantID(r.Context())
	if t == uuid.Nil {
		return uuid.Nil, apperror.New("NO_TENANT", "تنانت در درخواست یافت نشد", 400)
	}
	return t, nil
}

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_ID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ── Categories ───────────────────────────────────────────────────

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.CategoryListFilter{Search: q.Get("search")}
	if oa := q.Get("only_active"); oa == "true" || oa == "1" {
		filter.OnlyActive = true
	}
	items, err := h.category.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.CategoryResponse, 0, len(items))
	for _, c := range items {
		out = append(out, dto.ToCategoryResponse(c))
	}
	response.OK(w, out)
}

func (h *Handler) GetCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.category.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCategoryResponse(c))
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	c, err := h.category.Create(r.Context(), tenantID, domain.CreateCategoryInput{
		Code:                      req.Code,
		Name:                      req.Name,
		CostAccountCode:           req.CostAccountCode,
		AccumulatedDepAccountCode: req.AccumulatedDepAccountCode,
		DepExpenseAccountCode:     req.DepExpenseAccountCode,
		DefaultUsefulLifeYears:    req.DefaultUsefulLifeYears,
		DefaultDepMethod:          req.DefaultDepMethod,
		DefaultSalvagePercent:     req.DefaultSalvagePercent,
		IsActive:                  req.IsActive,
		Notes:                     req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToCategoryResponse(c))
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateCategoryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	c, err := h.category.Update(r.Context(), tenantID, id, domain.UpdateCategoryInput{
		Name:                      req.Name,
		CostAccountCode:           req.CostAccountCode,
		AccumulatedDepAccountCode: req.AccumulatedDepAccountCode,
		DepExpenseAccountCode:     req.DepExpenseAccountCode,
		DefaultUsefulLifeYears:    req.DefaultUsefulLifeYears,
		DefaultDepMethod:          req.DefaultDepMethod,
		DefaultSalvagePercent:     req.DefaultSalvagePercent,
		IsActive:                  req.IsActive,
		Notes:                     req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCategoryResponse(c))
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.category.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) SeedDefaultCategories(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	created, err := h.category.SeedDefaults(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]int{"created": created})
}

// ── Assets ───────────────────────────────────────────────────────

func (h *Handler) ListAssets(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.AssetListFilter{Search: q.Get("search")}
	if c := q.Get("category_id"); c != "" {
		if u, err := uuid.Parse(c); err == nil {
			filter.CategoryID = &u
		}
	}
	if s := q.Get("status"); s != "" {
		st := domain.AssetStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.asset.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.AssetResponse, 0, len(items))
	for _, a := range items {
		out = append(out, dto.ToAssetResponse(a))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetAsset(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.asset.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAssetResponse(a))
}

func (h *Handler) CreateAsset(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	a, err := h.asset.Create(r.Context(), tenantID, domain.CreateAssetInput{
		CategoryID:          req.CategoryID,
		AssetNo:             req.AssetNo,
		Name:                req.Name,
		Description:         req.Description,
		SerialNo:            req.SerialNo,
		PurchaseDate:        req.PurchaseDate,
		InServiceDate:       req.InServiceDate,
		AcquisitionCost:     req.AcquisitionCost,
		SalvageValue:        req.SalvageValue,
		DepreciationMethod:  req.DepreciationMethod,
		UsefulLifeMonths:    req.UsefulLifeMonths,
		DecliningRate:       req.DecliningRate,
		TotalUnits:          req.TotalUnits,
		Location:            req.Location,
		CustodianEmployeeID: req.CustodianEmployeeID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToAssetResponse(a))
}

func (h *Handler) UpdateAsset(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateAssetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	a, err := h.asset.Update(r.Context(), tenantID, id, domain.UpdateAssetInput{
		Name:                req.Name,
		Description:         req.Description,
		SerialNo:            req.SerialNo,
		Location:            req.Location,
		CustodianEmployeeID: req.CustodianEmployeeID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToAssetResponse(a))
}

func (h *Handler) ChangeAssetStatus(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ChangeStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	if err := h.asset.ChangeStatus(r.Context(), tenantID, id, req.Status); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": string(req.Status)})
}

func (h *Handler) DeleteAsset(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.asset.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── Depreciation Periods ─────────────────────────────────────────

func (h *Handler) ListDepPeriods(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.DepPeriodListFilter{}
	if y := q.Get("year"); y != "" {
		yi, _ := strconv.Atoi(y)
		if yi > 0 {
			filter.YearJalali = &yi
		}
	}
	if s := q.Get("status"); s != "" {
		st := domain.DepreciationPeriodStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.depPeriod.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DepPeriodResponse, 0, len(items))
	for _, p := range items {
		out = append(out, dto.ToDepPeriodResponse(p))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetDepPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.depPeriod.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDepPeriodResponse(p))
}

func (h *Handler) CreateDepPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateDepPeriodRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	p, err := h.depPeriod.Create(r.Context(), tenantID, domain.CreateDepPeriodInput{
		YearJalali: req.YearJalali, MonthJalali: req.MonthJalali,
		EndDate: req.EndDate, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToDepPeriodResponse(p))
}

func (h *Handler) DeleteDepPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.depPeriod.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) BatchCalculate(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.depPeriod.BatchCalculate(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.BatchCalcResponse{
		PeriodID:   res.PeriodID.String(),
		Calculated: res.Calculated,
		Skipped:    res.Skipped,
		TotalDep:   res.TotalDep,
		Errors:     res.Errors,
	})
}

func (h *Handler) FinalizeDepPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	if err := h.depPeriod.Finalize(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "finalized"})
}

func (h *Handler) ReopenDepPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	if err := h.depPeriod.Reopen(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "calculated"})
}

func (h *Handler) ListDepLines(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.depPeriod.GetLines(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DepLineResponse, 0, len(items))
	for _, l := range items {
		out = append(out, dto.ToDepLineResponse(l))
	}
	response.OK(w, out)
}

func (h *Handler) ListAssetDepHistory(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	assetID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.depPeriod.GetAssetHistory(r.Context(), tenantID, assetID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DepLineResponse, 0, len(items))
	for _, l := range items {
		out = append(out, dto.ToDepLineResponse(l))
	}
	response.OK(w, out)
}

// AnnualSchedule — forecast استهلاک ۱۲ ماه آینده
func (h *Handler) AnnualSchedule(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	months, _ := strconv.Atoi(r.URL.Query().Get("months"))
	if months <= 0 {
		months = 12
	}
	items, err := h.depPeriod.AnnualSchedule(r.Context(), tenantID, months)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.AssetScheduleDTO, 0, len(items))
	for _, s := range items {
		fc := make([]dto.MonthlyForecastDTO, 0, len(s.Forecast))
		for _, f := range s.Forecast {
			fc = append(fc, dto.MonthlyForecastDTO{
				MonthOffset:    f.MonthOffset,
				DepAmount:      f.DepAmount,
				AccumulatedDep: f.AccumulatedDep,
				BookValue:      f.BookValue,
			})
		}
		out = append(out, dto.AssetScheduleDTO{
			AssetID:  s.AssetID.String(),
			AssetNo:  s.AssetNo,
			Forecast: fc,
		})
	}
	response.OK(w, out)
}

// ── Disposal ─────────────────────────────────────────────────────

func (h *Handler) ListDisposals(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.DisposalListFilter{}
	if a := q.Get("asset_id"); a != "" {
		if u, err := uuid.Parse(a); err == nil {
			filter.AssetID = &u
		}
	}
	if t := q.Get("type"); t != "" {
		dt := domain.DisposalType(t)
		filter.DisposalType = &dt
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.disposal.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DisposalResponse, 0, len(items))
	for _, d := range items {
		out = append(out, dto.ToDisposalResponse(d))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetDisposal(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.disposal.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDisposalResponse(d))
}

func (h *Handler) CreateDisposal(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateDisposalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	userID := contextkey.UserID(r.Context())
	d, err := h.disposal.Create(r.Context(), tenantID, domain.CreateDisposalInput{
		AssetID: req.AssetID, DisposalType: req.DisposalType,
		DisposalDate: req.DisposalDate, SaleAmount: req.SaleAmount,
		BuyerName: req.BuyerName, Reason: req.Reason,
	}, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToDisposalResponse(d))
}

func (h *Handler) ListAssetDisposals(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	assetID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.disposal.ListByAsset(r.Context(), tenantID, assetID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DisposalResponse, 0, len(items))
	for _, d := range items {
		out = append(out, dto.ToDisposalResponse(d))
	}
	response.OK(w, out)
}

// ── Maintenance ──────────────────────────────────────────────────

func (h *Handler) ListMaintenance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.MaintenanceListFilter{}
	if a := q.Get("asset_id"); a != "" {
		if u, err := uuid.Parse(a); err == nil {
			filter.AssetID = &u
		}
	}
	if t := q.Get("type"); t != "" {
		mt := domain.MaintenanceType(t)
		filter.MaintenanceType = &mt
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.maintenance.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.MaintenanceResponse, 0, len(items))
	for _, m := range items {
		out = append(out, dto.ToMaintenanceResponse(m))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetMaintenance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	m, err := h.maintenance.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToMaintenanceResponse(m))
}

func (h *Handler) CreateMaintenance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateMaintenanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	userID := contextkey.UserID(r.Context())
	m, err := h.maintenance.Create(r.Context(), tenantID, domain.CreateMaintenanceInput{
		AssetID: req.AssetID, MaintenanceType: req.MaintenanceType,
		MaintenanceDate: req.MaintenanceDate, Description: req.Description,
		Cost: req.Cost, Vendor: req.Vendor, Capitalize: req.Capitalize,
		PerformedBy: req.PerformedBy, Notes: req.Notes,
	}, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToMaintenanceResponse(m))
}

func (h *Handler) DeleteMaintenance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.maintenance.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) ListAssetMaintenance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	assetID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.maintenance.ListByAsset(r.Context(), tenantID, assetID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.MaintenanceResponse, 0, len(items))
	for _, m := range items {
		out = append(out, dto.ToMaintenanceResponse(m))
	}
	response.OK(w, out)
}

// ── Reports ──────────────────────────────────────────────────────

func (h *Handler) ReportAssetRegister(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	var categoryID *uuid.UUID
	if c := q.Get("category_id"); c != "" {
		if u, err := uuid.Parse(c); err == nil {
			categoryID = &u
		}
	}
	rows, err := h.reports.AssetRegister(r.Context(), tenantID, categoryID, q.Get("status"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

func (h *Handler) ReportAssetAging(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	buckets, err := h.reports.AssetAging(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, buckets)
}

func (h *Handler) ReportDisposalSummary(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	result, err := h.reports.DisposalSummary(r.Context(), tenantID,
		q.Get("start_date"), q.Get("end_date"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}
