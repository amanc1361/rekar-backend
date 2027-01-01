package http

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/backup/delivery/dto"
	"github.com/saas-accounting/backend/internal/backup/domain"
	"github.com/saas-accounting/backend/internal/backup/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	backup   *usecase.BackupUseCase
	schedule *usecase.ScheduleUseCase
}

func NewHandler(b *usecase.BackupUseCase, s *usecase.ScheduleUseCase) *Handler {
	return &Handler{backup: b, schedule: s}
}

func uuidParam(r *http.Request, k string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, k))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_UUID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

// GET /backup
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(q.Get("per_page"))
	if perPage < 1 {
		perPage = 20
	}

	list, total, err := h.backup.List(r.Context(), tenantID, page, perPage)
	if err != nil {
		response.Error(w, err)
		return
	}

	out := make([]*dto.BackupResponse, 0, len(list))
	for _, b := range list {
		out = append(out, dto.BackupToResponse(b))
	}
	response.OK(w, map[string]any{
		"data": out, "total": total, "page": page, "per_page": perPage,
	})
}

// POST /backup  — تهیه backup جدید
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.CreateBackupRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	format := domain.Format(req.Format)
	if format != domain.FormatJSON && format != domain.FormatSQL {
		format = domain.FormatJSON
	}

	b, err := h.backup.Create(r.Context(), tenantID, format, userID, false, req.EmailTo)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.BackupToResponse(b))
}

// GET /backup/{id}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	b, err := h.backup.Get(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.BackupToResponse(b))
}

// GET /backup/{id}/download  — دانلود فایل zip
//
// استریم مستقیم در همین پاسخ احرازشده (مجوز backup:download + بررسی
// مالکیت شرکت در usecase)؛ هیچ ریدایرکتی به URL عمومی ساخته نمی‌شود تا
// آدرس دانلود بعداً بدون ورود کار نکند.
func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	body, filename, size, err := h.backup.OpenDownload(r.Context(), id, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(filename)+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	_, _ = io.Copy(w, body)
}

// POST /backup/{id}/email
func (h *Handler) SendEmail(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	var req dto.SendEmailRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if req.EmailTo == "" {
		response.Error(w, apperror.New("EMAIL_REQUIRED", "آدرس ایمیل الزامی است", 400))
		return
	}

	if err := h.backup.SendEmail(r.Context(), id, tenantID, req.EmailTo); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// POST /backup/{id}/restore
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	var req dto.RestoreRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	result, err := h.backup.Restore(r.Context(), id, tenantID, req.NewTenantName, userID)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.RestoreResponse{
		NewTenantID:   result.NewTenantID,
		NewTenantName: result.NewTenantName,
		TableCounts:   result.TableCounts,
		DurationSec:   result.Duration,
	})
}

// DELETE /backup/{id}
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())

	if err := h.backup.Delete(r.Context(), id, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── Schedule ─────────────────────────────────────────

// GET /backup/schedule
func (h *Handler) GetSchedule(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.schedule.Get(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ScheduleToResponse(s))
}

// PUT /backup/schedule
func (h *Handler) SaveSchedule(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var req dto.SaveScheduleRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	freq := domain.Frequency(req.Frequency)
	if freq != domain.FreqDaily && freq != domain.FreqWeekly && freq != domain.FreqMonthly {
		freq = domain.FreqWeekly
	}
	format := domain.Format(req.Format)
	if format != domain.FormatJSON && format != domain.FormatSQL {
		format = domain.FormatJSON
	}

	s := &domain.Schedule{
		TenantID:       tenantID,
		IsActive:       req.IsActive,
		Frequency:      freq,
		Format:         format,
		RetentionCount: req.RetentionCount,
		EmailTo:        req.EmailTo,
		RunHour:        req.RunHour,
	}
	if err := h.schedule.Save(r.Context(), s); err != nil {
		response.Error(w, err)
		return
	}
	saved, _ := h.schedule.Get(r.Context(), tenantID)
	response.OK(w, dto.ScheduleToResponse(saved))
}
