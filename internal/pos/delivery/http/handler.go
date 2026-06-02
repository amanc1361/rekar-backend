package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pos/delivery/dto"
	"github.com/saas-accounting/backend/internal/pos/domain"
	"github.com/saas-accounting/backend/internal/pos/usecase/device"
	"github.com/saas-accounting/backend/internal/pos/usecase/settlement"
	"github.com/saas-accounting/backend/internal/pos/usecase/transaction"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	repo     domain.Repository
	deviceUC *device.UseCase
	txUC     *transaction.UseCase
	settleUC *settlement.UseCase
}

func NewHandler(
	repo domain.Repository,
	deviceUC *device.UseCase,
	txUC *transaction.UseCase,
	settleUC *settlement.UseCase,
) *Handler {
	return &Handler{
		repo: repo, deviceUC: deviceUC, txUC: txUC, settleUC: settleUC,
	}
}

// ── Helpers ─────────────────────────────────────────────────────

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.New("INVALID_JSON", "JSON نامعتبر: "+err.Error(), 400)
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	s := chi.URLParam(r, name)
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_ID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ════════════════════════════════════════════════════════════════
// Devices
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListDevices(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	onlyActive := r.URL.Query().Get("only_active") == "true"
	items, err := h.deviceUC.List(r.Context(), tenantID, onlyActive)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.DeviceResponse, len(items))
	for i, d := range items {
		out[i] = dto.ToDeviceResponse(d)
	}
	response.OK(w, out)
}

func (h *Handler) GetDevice(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	d, err := h.deviceUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDeviceResponse(d))
}

func (h *Handler) CreateDevice(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateDeviceRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	d, err := h.deviceUC.Create(r.Context(), req.ToDomain(tenantID, userID))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDeviceResponse(d))
}

func (h *Handler) UpdateDevice(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateDeviceRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	d, err := h.deviceUC.Update(r.Context(), tenantID, id, req.ToDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDeviceResponse(d))
}

func (h *Handler) DeleteDevice(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.deviceUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

// ════════════════════════════════════════════════════════════════
// Transactions
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	filters := domain.TransactionListFilters{
		OnlyPending: q.Get("only_pending") == "true",
		Search:      q.Get("search"),
	}
	if s := q.Get("device_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			filters.DeviceID = &id
		}
	}
	if s := q.Get("status"); s != "" {
		st := domain.TransactionStatus(s)
		filters.Status = &st
	}
	if s := q.Get("from"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filters.FromDate = &t
		}
	}
	if s := q.Get("to"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filters.ToDate = &t
		}
	}
	if s := q.Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			filters.Limit = n
		}
	}
	if s := q.Get("offset"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			filters.Offset = n
		}
	}

	items, total, err := h.txUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.TransactionResponse, len(items))
	for i, t := range items {
		out[i] = dto.ToTransactionResponse(t)
	}
	response.OK(w, map[string]any{"items": out, "total": total})
}

func (h *Handler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	t, err := h.txUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTransactionResponse(t))
}

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateTransactionRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	t, err := h.txUC.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTransactionResponse(t))
}

func (h *Handler) UpdateTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateTransactionRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	in, err := req.ToDomain()
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر", 400))
		return
	}
	t, err := h.txUC.Update(r.Context(), tenantID, id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTransactionResponse(t))
}

func (h *Handler) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.txUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

func (h *Handler) ReverseTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ReverseTransactionRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	eventDate, _ := time.Parse("2006-01-02", req.EventDate)
	if eventDate.IsZero() {
		eventDate = time.Now()
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	t, _, err := h.txUC.Reverse(r.Context(), domain.ReverseTransactionInput{
		TenantID: tenantID, TransactionID: id,
		Reason: req.Reason, EventDate: eventDate, UserID: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTransactionResponse(t))
}

func (h *Handler) ImportTransactions(w http.ResponseWriter, r *http.Request) {
	// نوع form: multipart با device_id + file
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		response.Error(w, apperror.New("INVALID_FORM", "فرم نامعتبر", 400))
		return
	}
	deviceIDStr := r.FormValue("device_id")
	deviceID, err := uuid.Parse(deviceIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DEVICE", "شناسه دستگاه نامعتبر", 400))
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("MISSING_FILE", "فایل ارسال نشده", 400))
		return
	}
	defer file.Close()

	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	result, err := h.txUC.ImportCSV(r.Context(), tenantID, deviceID, userID, file)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToCSVImportResponse(result))
}

// ════════════════════════════════════════════════════════════════
// Settlements
// ════════════════════════════════════════════════════════════════

func (h *Handler) ListSettlements(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	filters := domain.SettlementListFilters{}
	if s := q.Get("device_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			filters.DeviceID = &id
		}
	}
	if s := q.Get("bank_account_id"); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			filters.BankAccountID = &id
		}
	}
	if s := q.Get("from"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filters.FromDate = &t
		}
	}
	if s := q.Get("to"); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			filters.ToDate = &t
		}
	}
	if s := q.Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			filters.Limit = n
		}
	}

	items, total, err := h.settleUC.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SettlementResponse, len(items))
	for i, s := range items {
		out[i] = dto.ToSettlementResponse(s)
	}
	response.OK(w, map[string]any{"items": out, "total": total})
}

func (h *Handler) GetSettlement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.settleUC.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettlementResponse(s))
}

func (h *Handler) CreateSettlement(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateSettlementRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	s, _, err := h.settleUC.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettlementResponse(s))
}

func (h *Handler) DeleteSettlement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.settleUC.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

func (h *Handler) ListSettlementItems(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.settleUC.ListItems(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.SettlementItemResponse, len(items))
	for i, it := range items {
		out[i] = dto.ToSettlementItemResponse(it)
	}
	response.OK(w, out)
}

// ════════════════════════════════════════════════════════════════
// Settings + Stats
// ════════════════════════════════════════════════════════════════

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.repo.GetSettings(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPOSSettingsResponse(s))
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdateSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.repo.UpdateSettings(r.Context(), tenantID, &domain.POSSettings{
		ReceivableAccountID: req.ReceivableAccountID,
		FeeAccountID:        req.FeeAccountID,
		RevenueAccountID:    req.RevenueAccountID,
	}); err != nil {
		response.Error(w, err)
		return
	}
	updated, _ := h.repo.GetSettings(r.Context(), tenantID)
	response.OK(w, dto.ToPOSSettingsResponse(updated))
}

func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.repo.GetStats(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToStatsResponse(s))
}

func (h *Handler) GetDailySummary(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	from, _ := time.Parse("2006-01-02", q.Get("from"))
	to, _ := time.Parse("2006-01-02", q.Get("to"))
	if from.IsZero() {
		from = time.Now().AddDate(0, -1, 0)
	}
	if to.IsZero() {
		to = time.Now()
	}
	items, err := h.repo.GetDailySummary(r.Context(), tenantID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.DailySummaryResponse, len(items))
	for i, s := range items {
		out[i] = dto.ToDailySummaryResponse(s)
	}
	response.OK(w, out)
}
