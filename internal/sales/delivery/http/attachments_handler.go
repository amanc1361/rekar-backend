package http

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/upload"
	"github.com/saas-accounting/backend/pkg/storage"
)

// SetAttachments — تزریق storage + repository پیوست‌ها
func (h *Handler) SetAttachments(st storage.Storage, repo domain.SalesLineAttachmentRepository) {
	h.storage = st
	h.attachments = repo
}

var allowedAttachmentTypes = map[string]bool{
	"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true,
	"application/pdf":           true,
	"application/postscript":    true, // .ai / .eps
	"image/vnd.adobe.photoshop": true, // .psd
	"application/x-photoshop":   true,
	"application/octet-stream":  true, // .cdr / .ai که مرورگر تشخیص نمی‌دهد
	"application/zip":           true,
}

const maxAttachmentBytes = 50 << 20 // ۵۰ مگابایت — فایل طرح بنر می‌تواند بزرگ باشد

type attachmentResp struct {
	ID       string `json:"id"`
	LineID   string `json:"line_id"`
	FileName string `json:"file_name"`
	// FileURL و DownloadURL هر دو مسیر endpoint دانلود احرازشده‌اند؛
	// URL عمومی فایل دیگر ساخته نمی‌شود (پوشه‌ی پیوست خصوصی است).
	FileURL     string `json:"file_url"`
	DownloadURL string `json:"download_url"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Note        string `json:"note"`
	CreatedAt   string `json:"created_at"`
}

// attachmentDownloadURL — مسیر دانلود احرازشده‌ی پیوست (از ریشه‌ی دامنه،
// شامل /api/v1)؛ هدر احراز + تنانت می‌خواهد و روی /static/uploads نیست.
func attachmentDownloadURL(docID, attID uuid.UUID) string {
	return fmt.Sprintf("/api/v1/sales/documents/%s/attachments/%s/download", docID, attID)
}

func toAttachmentResp(docID uuid.UUID, a *domain.SalesLineAttachment) attachmentResp {
	dl := attachmentDownloadURL(docID, a.ID)
	return attachmentResp{
		ID: a.ID.String(), LineID: a.LineID.String(), FileName: a.FileName, FileURL: dl, DownloadURL: dl,
		ContentType: a.ContentType, SizeBytes: a.SizeBytes, Note: a.Note, CreatedAt: a.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

// GET /sales/documents/{id}/attachments
func (h *Handler) ListAttachments(w http.ResponseWriter, r *http.Request) {
	if h.attachments == nil {
		response.OK(w, []attachmentResp{})
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	list, err := h.attachments.ListByDocument(r.Context(), tenantID, docID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]attachmentResp, 0, len(list))
	for _, a := range list {
		out = append(out, toAttachmentResp(docID, a))
	}
	response.OK(w, out)
}

// POST /sales/documents/{id}/lines/{lineId}/attachments  (multipart: file, note)
func (h *Handler) UploadLineAttachment(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil || h.attachments == nil {
		response.Error(w, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	lineID, err := uuid.Parse(chi.URLParam(r, "lineId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	// اعتبارسنجی: خط متعلق به همین سند و مستأجر است
	doc, err := h.documents.Get(r.Context(), tenantID, docID)
	if err != nil {
		response.Error(w, err)
		return
	}
	found := false
	for _, l := range doc.Lines {
		if l.ID == lineID {
			found = true
			break
		}
	}
	if !found {
		response.Error(w, apperror.New("LINE_NOT_FOUND", "ردیف در این سند یافت نشد", 404))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از حد مجاز است (حداکثر ۵۰ مگابایت)", 413))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل ارسال نشده", 400))
		return
	}
	defer file.Close()
	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	if !allowedAttachmentTypes[ct] && !strings.HasPrefix(ct, "image/") {
		response.Error(w, apperror.New("INVALID_FILE_TYPE", "نوع فایل مجاز نیست (تصویر، PDF، AI، PSD، ZIP)", 400))
		return
	}
	prefix := fmt.Sprintf("sales-attachments/%s/%s", tenantID.String(), docID.String())
	key, err := h.storage.Save(r.Context(), prefix, header.Filename, ct, file)
	if err != nil {
		response.Error(w, apperror.New("UPLOAD_FAILED", "خطا در ذخیره فایل: "+err.Error(), 500))
		return
	}
	a, err := h.attachments.Create(r.Context(), &domain.SalesLineAttachment{
		TenantID: tenantID, LineID: lineID, FileName: header.Filename, FileURL: h.storage.URL(key),
		StorageKey: key, ContentType: ct, SizeBytes: header.Size, Note: strings.TrimSpace(r.FormValue("note")),
	})
	if err != nil {
		_ = h.storage.Delete(r.Context(), key)
		response.Error(w, err)
		return
	}
	response.OK(w, toAttachmentResp(docID, a))
}

// GET /sales/documents/{id}/attachments/{attId}/download
//
// استریم مستقیم در پاسخ احرازشده (مجوز sales:invoice:read در روت؛ پیوست
// فقط اگر مال همین شرکت و ردیفی از همین سند باشد). کلید storage هم باید
// زیر پوشه‌ی همین شرکت و همین سند باشد.
func (h *Handler) DownloadAttachment(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil || h.attachments == nil {
		response.Error(w, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	attID, err := uuid.Parse(chi.URLParam(r, "attId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	a, err := h.attachments.GetByDocument(r.Context(), tenantID, docID, attID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !upload.KeyBelongsTo(a.StorageKey, "sales-attachments", tenantID.String(), docID.String()) {
		response.Error(w, apperror.New("FILE_GONE", "فایل پیوست یافت نشد", 404))
		return
	}
	rc, err := h.storage.Open(r.Context(), a.StorageKey)
	if err != nil {
		response.Error(w, apperror.New("FILE_GONE", "فایل پیوست یافت نشد", 404))
		return
	}
	upload.ServeDownload(w, rc, a.FileName, a.ContentType, a.SizeBytes)
}

// DELETE /sales/attachments/{attId}
//
// اول شیء storage حذف می‌شود، بعد ردیف؛ اگر حذف فایل نشد ردیف می‌ماند تا
// تلاش دوباره ممکن باشد و پیوست «حذف‌شده» روی storage زنده نماند.
func (h *Handler) DeleteLineAttachment(w http.ResponseWriter, r *http.Request) {
	if h.attachments == nil {
		response.Error(w, apperror.ErrNotFound)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "attId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	a, err := h.attachments.GetByID(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.storage != nil && a.StorageKey != "" {
		if err := h.storage.Delete(r.Context(), a.StorageKey); err != nil {
			response.Error(w, apperror.New("ATTACHMENT_DELETE_FAILED", "حذف فایل پیوست ناموفق بود", 500))
			return
		}
	}
	if _, err := h.attachments.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}
