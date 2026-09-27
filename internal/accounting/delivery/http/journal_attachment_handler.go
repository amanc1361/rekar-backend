package http

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/storage"
)

// ── پیوست سند حسابداری ────────────────────────────────────────────
//
// چند فایل برای هر سند، مجموع حداکثر ۵۰۰ کیلوبایت. افزودن و حذف فقط وقتی
// سند پیش‌نویس یا موقت است؛ سند قطعی فقط مشاهده و دانلود می‌شود.
//
// دانلود از همین endpoint احرازشده انجام می‌شود (مجوز خواندن سند) و هیچ
// لینک عمومی ساخته نمی‌شود — پیوست حسابداری نباید با داشتن لینک برای هر
// کسی باز شود.

// SetJournalAttachments — تزریق ذخیره‌ساز و repository پیوست (nil-safe)
func (h *Handler) SetJournalAttachments(st storage.Storage, repo domain.JournalAttachmentRepository, journals domain.JournalRepository) {
	h.attStorage, h.attachments, h.journalRepo = st, repo, journals
}

// پسوند مجاز → نوع محتوای ذخیره‌شده، و پیشوند مورد انتظار در بررسی محتوا.
// نوع ذخیره‌شده از پسوند می‌آید نه از سربرگ کلاینت (که قابل جعل است).
var journalAttachmentTypes = map[string]struct {
	contentType string
	sniff       []string // خالی = بدون بررسی محتوا
}{
	".pdf":  {"application/pdf", []string{"application/pdf"}},
	".jpg":  {"image/jpeg", []string{"image/jpeg"}},
	".jpeg": {"image/jpeg", []string{"image/jpeg"}},
	".png":  {"image/png", []string{"image/png"}},
	".webp": {"image/webp", []string{"image/webp"}},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", []string{"application/zip"}},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", []string{"application/zip"}},
	".xls":  {"application/vnd.ms-excel", []string{"application/octet-stream"}},
	".doc":  {"application/msword", []string{"application/octet-stream"}},
}

type journalAttachmentDTO struct {
	ID          uuid.UUID `json:"id"`
	FileName    string    `json:"file_name"`
	ContentType string    `json:"content_type"`
	SizeBytes   int       `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

type journalAttachmentsResp struct {
	Items      []journalAttachmentDTO `json:"items"`
	TotalBytes int                    `json:"total_bytes"`
	MaxBytes   int                    `json:"max_bytes"`
	// Editable — سند پیش‌نویس یا موقت است و پیوست قابل افزودن/حذف است
	Editable bool `json:"editable"`
}

func (h *Handler) attachmentsReady(w http.ResponseWriter) bool {
	if h.attachments == nil || h.attStorage == nil || h.journalRepo == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503))
		return false
	}
	return true
}

// entryFor — سند متعلق به همین شرکت
func (h *Handler) entryFor(r *http.Request) (*domain.JournalEntry, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return nil, apperror.ErrInvalidID
	}
	return h.journalRepo.GetByID(r.Context(), contextkey.TenantID(r.Context()), id)
}

// ListJournalAttachments GET /accounting/journal/{id}/attachments
func (h *Handler) ListJournalAttachments(w http.ResponseWriter, r *http.Request) {
	if !h.attachmentsReady(w) {
		return
	}
	entry, err := h.entryFor(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, err := h.attachments.ListByEntry(r.Context(), entry.TenantID, entry.ID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := journalAttachmentsResp{Items: []journalAttachmentDTO{}, MaxBytes: domain.MaxJournalAttachmentsBytes, Editable: entry.IsEditable()}
	for _, a := range list {
		out.Items = append(out.Items, journalAttachmentDTO{a.ID, a.FileName, a.ContentType, a.SizeBytes, a.CreatedAt})
		out.TotalBytes += a.SizeBytes
	}
	response.OK(w, out)
}

// UploadJournalAttachment POST /accounting/journal/{id}/attachments (multipart: file)
func (h *Handler) UploadJournalAttachment(w http.ResponseWriter, r *http.Request) {
	if !h.attachmentsReady(w) {
		return
	}
	entry, err := h.entryFor(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !entry.IsEditable() {
		response.Error(w, apperror.New("ENTRY_NOT_EDITABLE", "پیوست سند قطعی قابل تغییر نیست", 400))
		return
	}

	// کل بدنه‌ی درخواست محدود است؛ فایل بزرگ پیش از خواندن رد می‌شود
	r.Body = http.MaxBytesReader(w, r.Body, domain.MaxJournalAttachmentsBytes+64<<10)
	if err := r.ParseMultipartForm(domain.MaxJournalAttachmentsBytes + 64<<10); err != nil {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از ۵۰۰ کیلوبایت است", 413))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل ارسال نشده", 400))
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	kind, ok := journalAttachmentTypes[ext]
	if !ok {
		response.Error(w, apperror.New("INVALID_FILE_TYPE", "نوع فایل مجاز نیست (PDF، تصویر، Excel یا Word)", 400))
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, domain.MaxJournalAttachmentsBytes+1))
	if err != nil || len(data) == 0 {
		response.Error(w, apperror.New("NO_FILE", "فایل خالی یا ناخواناست", 400))
		return
	}
	if len(data) > domain.MaxJournalAttachmentsBytes {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از ۵۰۰ کیلوبایت است", 413))
		return
	}
	// محتوا باید با پسوند بخواند — فایل اجرایی تغییرنام‌داده به .pdf رد می‌شود
	sniffed := http.DetectContentType(data)
	match := false
	for _, p := range kind.sniff {
		if strings.HasPrefix(sniffed, p) {
			match = true
			break
		}
	}
	if !match {
		response.Error(w, apperror.New("INVALID_FILE_CONTENT", "محتوای فایل با نوع آن ("+ext+") نمی‌خواند", 400))
		return
	}

	used, err := h.attachments.TotalSize(r.Context(), entry.TenantID, entry.ID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if used+len(data) > domain.MaxJournalAttachmentsBytes {
		response.Error(w, apperror.New("ATTACHMENTS_LIMIT",
			fmt.Sprintf("مجموع پیوست‌های سند از ۵۰۰ کیلوبایت بیشتر می‌شود (فضای باقی‌مانده: %d کیلوبایت)",
				(domain.MaxJournalAttachmentsBytes-used)/1024), 413))
		return
	}

	prefix := fmt.Sprintf("journal-attachments/%s/%s", entry.TenantID, entry.ID)
	key, err := h.attStorage.Save(r.Context(), prefix, header.Filename, kind.contentType, bytes.NewReader(data))
	if err != nil {
		response.Error(w, apperror.New("UPLOAD_FAILED", "ذخیره‌ی فایل ناموفق بود", 500))
		return
	}
	uid := contextkey.UserID(r.Context())
	a, err := h.attachments.Create(r.Context(), &domain.JournalAttachment{
		TenantID: entry.TenantID, EntryID: entry.ID, FileName: filepath.Base(header.Filename),
		ContentType: kind.contentType, SizeBytes: len(data), StorageKey: key, UploadedBy: &uid,
	})
	if err != nil {
		_ = h.attStorage.Delete(r.Context(), key)
		response.Error(w, err)
		return
	}
	response.Created(w, journalAttachmentDTO{a.ID, a.FileName, a.ContentType, a.SizeBytes, a.CreatedAt})
}

// attachmentOf — پیوست متعلق به همین سند و شرکت
func (h *Handler) attachmentOf(r *http.Request, entry *domain.JournalEntry) (*domain.JournalAttachment, error) {
	attID, err := uuid.Parse(chi.URLParam(r, "attId"))
	if err != nil {
		return nil, apperror.ErrInvalidID
	}
	a, err := h.attachments.GetByID(r.Context(), entry.TenantID, attID)
	if err != nil {
		return nil, err
	}
	if a.EntryID != entry.ID {
		return nil, apperror.ErrNotFound
	}
	return a, nil
}

// DownloadJournalAttachment GET /accounting/journal/{id}/attachments/{attId}
func (h *Handler) DownloadJournalAttachment(w http.ResponseWriter, r *http.Request) {
	if !h.attachmentsReady(w) {
		return
	}
	entry, err := h.entryFor(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.attachmentOf(r, entry)
	if err != nil {
		response.Error(w, err)
		return
	}
	rc, err := h.attStorage.Open(r.Context(), a.StorageKey)
	if err != nil {
		response.Error(w, apperror.New("FILE_UNAVAILABLE", "فایل در دسترس نیست", 404))
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Length", fmt.Sprint(a.SizeBytes))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": a.FileName})+
		"; filename*=UTF-8''"+url.PathEscape(a.FileName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = io.Copy(w, rc)
}

// DeleteJournalAttachment DELETE /accounting/journal/{id}/attachments/{attId}
func (h *Handler) DeleteJournalAttachment(w http.ResponseWriter, r *http.Request) {
	if !h.attachmentsReady(w) {
		return
	}
	entry, err := h.entryFor(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !entry.IsEditable() {
		response.Error(w, apperror.New("ENTRY_NOT_EDITABLE", "پیوست سند قطعی قابل تغییر نیست", 400))
		return
	}
	a, err := h.attachmentOf(r, entry)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.attachments.Delete(r.Context(), entry.TenantID, a.ID); err != nil {
		response.Error(w, err)
		return
	}
	_ = h.attStorage.Delete(r.Context(), a.StorageKey)
	response.OK(w, map[string]bool{"deleted": true})
}
