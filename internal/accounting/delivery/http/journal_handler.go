package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
	"github.com/shopspring/decimal"
)

// CreateJournal POST /accounting/journal
func (h *Handler) CreateJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateJournalRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in, err := buildJournalInput(&req, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	created, err := h.createDraft.Execute(r.Context(), in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.settleStatus(r.Context(), tenantID, userID, created)
	response.Created(w, dto.ToJournalResponse(created))
}

// UpdateJournal PUT /accounting/journal/:id
func (h *Handler) UpdateJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.CreateJournalRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	in, err := buildJournalInput(&req, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	updated, err := h.updateDraft.Execute(r.Context(), tenantID, id, in, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.settleStatus(r.Context(), tenantID, userID, updated)
	response.OK(w, dto.ToJournalResponse(updated))
}

// DeleteJournal DELETE /accounting/journal/:id (فقط draft)
func (h *Handler) DeleteJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.deleteDraft.Execute(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// PromoteJournalToTemp POST /accounting/journal/:id/promote-temp
func (h *Handler) PromoteJournalToTemp(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.promoteTemp.Execute(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"message": "promoted to temp"})
}

// PostJournalFinal POST /accounting/journal/:id/post-final
func (h *Handler) PostJournalFinal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.postFinal.Execute(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"message": "posted as final"})
}

// DowngradeJournalToDraft POST /accounting/journal/:id/downgrade-draft
func (h *Handler) DowngradeJournalToDraft(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := h.downgradeDraft.Execute(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"message": "downgraded to draft"})
}

// VoidJournal POST /accounting/journal/:id/void
func (h *Handler) VoidJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var req dto.VoidJournalRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if err := h.voidEntry.Execute(r.Context(), tenantID, id, userID, req.Reason); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"message": "entry voided"})
}

// GetJournal GET /accounting/journal/:id
func (h *Handler) GetJournal(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	entry, err := h.getJournal.Execute(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToJournalResponse(entry))
}

// ListJournals GET /accounting/journal
func (h *Handler) ListJournals(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage <= 0 {
		perPage = 25
	}

	filter := domain.JournalFilter{SearchQuery: q.Get("q")}
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			filter.FiscalYearID = &id
		}
	}
	if v := q.Get("status"); v != "" {
		s := domain.JournalStatus(v)
		filter.Status = &s
	}
	if v := q.Get("source"); v != "" {
		s := domain.JournalSource(v)
		filter.Source = &s
	}
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			filter.FromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			filter.ToDate = &t
		}
	}
	if v := q.Get("account_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			filter.AccountID = &id
		}
	}
	filter.SortBy = q.Get("sort_by")
	filter.SortDir = q.Get("sort_dir")

	entries, total, err := h.listJournal.Execute(r.Context(), tenantID, filter, page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]*dto.JournalEntryResponse, 0, len(entries))
	for _, e := range entries {
		out = append(out, dto.ToJournalResponse(e))
	}
	response.OKWithMeta(w, out, response.NewMeta(page, perPage, total))
}

// buildJournalInput تبدیل DTO به domain input + parse تاریخ‌ها و decimal ها
func buildJournalInput(req *dto.CreateJournalRequest, tenantID uuid.UUID) (*domain.CreateJournalInput, error) {
	fyID, err := uuid.Parse(req.FiscalYearID)
	if err != nil {
		return nil, apperror.New("INVALID_FISCAL_YEAR_ID", "شناسه‌ی سال مالی نامعتبر است", 400)
	}
	entryDate, err := time.Parse("2006-01-02", req.EntryDate)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "فرمت تاریخ سند نامعتبر است (YYYY-MM-DD)", 400)
	}

	var sourceRef *uuid.UUID
	if req.SourceRef != nil && *req.SourceRef != "" {
		sid, err := uuid.Parse(*req.SourceRef)
		if err != nil {
			return nil, apperror.New("INVALID_SOURCE_REF", "مرجع منبع نامعتبر است", 400)
		}
		sourceRef = &sid
	}

	source := domain.JournalSource(req.Source)
	if source == "" {
		source = domain.SourceManual
	}

	in := &domain.CreateJournalInput{
		TenantID: tenantID, FiscalYearID: fyID,
		EntryDate: entryDate, Description: req.Description,
		ReferenceNumber: req.ReferenceNumber,
		Source:          source, SourceRef: sourceRef,
		Lines: make([]domain.CreateLineInput, 0, len(req.Lines)),
	}

	for idx, line := range req.Lines {
		debit, err := parseDecimal(line.Debit)
		if err != nil {
			return nil, apperror.New("INVALID_DEBIT",
				lineErrMsg(idx, "invalid debit value"), 400)
		}
		credit, err := parseDecimal(line.Credit)
		if err != nil {
			return nil, apperror.New("INVALID_CREDIT",
				lineErrMsg(idx, "invalid credit value"), 400)
		}
		fcAmount, _ := parseDecimal(line.FCAmount)
		exRate, _ := parseDecimal(line.ExchangeRate)

		accID, err := uuid.Parse(line.AccountID)
		if err != nil {
			return nil, apperror.New("INVALID_ACCOUNT_ID",
				lineErrMsg(idx, "invalid account_id"), 400)
		}

		tafIDs := make([]uuid.UUID, 0, len(line.TafsiliIDs))
		for _, raw := range line.TafsiliIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				return nil, apperror.New("INVALID_TAFSILI_ID",
					lineErrMsg(idx, "invalid tafsili_id"), 400)
			}
			tafIDs = append(tafIDs, id)
		}

		in.Lines = append(in.Lines, domain.CreateLineInput{
			AccountID: accID, Description: line.Description,
			Debit: debit, Credit: credit,
			CurrencyCode: line.CurrencyCode,
			FCAmount:     fcAmount, ExchangeRate: exRate,
			TafsiliIDs: tafIDs,
		})
	}

	return in, nil
}

func parseDecimal(s string) (decimal.Decimal, error) {
	if s == "" {
		return decimal.Zero, nil
	}
	return decimal.NewFromString(s)
}

func lineErrMsg(idx int, msg string) string {
	return "line " + strconv.Itoa(idx+1) + ": " + msg
}

// BulkPromoteRequest — درخواست تبدیل گروهی وضعیت اسناد
type BulkPromoteRequest struct {
	FiscalYearID string  `json:"fiscal_year_id"`
	Target       string  `json:"target"`      // "temp" یا "final"
	FromNumber   *int    `json:"from_number"` // از شماره سند (اختیاری)
	ToNumber     *int    `json:"to_number"`   // تا شماره سند (اختیاری)
	FromDate     *string `json:"from_date"`   // از تاریخ میلادی YYYY-MM-DD (اختیاری)
	ToDate       *string `json:"to_date"`     // تا تاریخ میلادی (اختیاری)
	// EntryIDs — اسناد انتخاب‌شده در فهرست؛ اگر داده شود، بازه‌ها نادیده گرفته می‌شوند
	EntryIDs []string `json:"entry_ids"`
}

// BulkPromoteJournals POST /accounting/journal/bulk-promote
// تبدیل گروهی اسناد پیش‌نویس به موقت یا نهایی بر اساس بازه‌ی شماره/تاریخ
func (h *Handler) BulkPromoteJournals(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req BulkPromoteRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	fyID, err := uuid.Parse(req.FiscalYearID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}

	in := journal.BulkPromoteInput{
		FiscalYearID: fyID,
		Target:       domain.JournalStatus(req.Target),
		FromNumber:   req.FromNumber,
		ToNumber:     req.ToNumber,
	}
	ids, err := parseUUIDs(req.EntryIDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	in.EntryIDs = ids
	if req.FromDate != nil && *req.FromDate != "" {
		if t, err := time.Parse("2006-01-02", *req.FromDate); err == nil {
			in.FromDate = &t
		}
	}
	if req.ToDate != nil && *req.ToDate != "" {
		if t, err := time.Parse("2006-01-02", *req.ToDate); err == nil {
			in.ToDate = &t
		}
	}

	result, err := h.bulkPromote.Execute(r.Context(), tenantID, userID, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

// settleStatus — قاعده‌ی مالک محصول برای سند دستی: پس از ذخیره، سند تراز
// «موقت» می‌شود و سند ناتراز «پیش‌نویس». سند موقتی که با ویرایش ناتراز
// شود به پیش‌نویس برمی‌گردد. شکست تغییر وضعیت ذخیره را برنمی‌گرداند: سند
// ذخیره شده و با وضعیت واقعی‌اش در پاسخ می‌آید.
func (h *Handler) settleStatus(ctx context.Context, tenantID, userID uuid.UUID, e *domain.JournalEntry) {
	if e.Source != domain.SourceManual && e.Source != domain.SourceCopy {
		return
	}
	switch {
	case e.Status == domain.StatusDraft && e.IsBalanced() && e.TotalDebit.IsPositive():
		if h.promoteTemp.Execute(ctx, tenantID, e.ID, userID) == nil {
			e.Status = domain.StatusTemp
		}
	case e.Status == domain.StatusTemp && !e.IsBalanced():
		if h.downgradeDraft.Execute(ctx, tenantID, e.ID, userID) == nil {
			e.Status = domain.StatusDraft
		}
	}
}

// parseUUIDs — فهرست شناسه‌ها از درخواست؛ حداکثر ۵۰۰ مورد در هر عملیات گروهی
func parseUUIDs(raw []string) ([]uuid.UUID, error) {
	if len(raw) > 500 {
		return nil, apperror.New("TOO_MANY_ENTRIES", "حداکثر ۵۰۰ سند در هر عملیات گروهی", 400)
	}
	out := make([]uuid.UUID, 0, len(raw))
	for _, v := range raw {
		id, err := uuid.Parse(v)
		if err != nil {
			return nil, apperror.ErrInvalidID
		}
		out = append(out, id)
	}
	return out, nil
}

type bulkDeleteRequest struct {
	EntryIDs []string `json:"entry_ids"`
	Reason   string   `json:"reason"`
}

type bulkDeleteError struct {
	EntryID uuid.UUID `json:"entry_id"`
	Message string    `json:"message"`
}

// BulkDeleteJournals POST /accounting/journal/bulk-delete
// حذف نرم گروهی؛ هر سند جدا — سند دائم و سند سیستمی رد و در خطاها گزارش می‌شوند
func (h *Handler) BulkDeleteJournals(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	var req bulkDeleteRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	ids, err := parseUUIDs(req.EntryIDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(ids) == 0 {
		response.Error(w, apperror.New("NO_ENTRIES", "سندی انتخاب نشده", 400))
		return
	}
	deleted := 0
	errs := []bulkDeleteError{}
	for _, id := range ids {
		err := h.softDelete.Execute(r.Context(), journal.SoftDeleteInput{
			TenantID: tenantID, EntryID: id, UserID: userID, Reason: req.Reason,
		})
		if err != nil {
			var ae *apperror.AppError
			msg := "حذف ناموفق بود"
			if errors.As(err, &ae) {
				msg = ae.Message
			}
			errs = append(errs, bulkDeleteError{EntryID: id, Message: msg})
			continue
		}
		deleted++
	}
	response.OK(w, map[string]any{"deleted": deleted, "errors": errs})
}
