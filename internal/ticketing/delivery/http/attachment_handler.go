package http

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/upload"
	"github.com/saas-accounting/backend/internal/ticketing/delivery/dto"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
	"github.com/saas-accounting/backend/pkg/storage"
)

// SetStorage فضای ذخیره‌سازی را تزریق می‌کند. اگر nil بماند، مسیرهای
// پیوست با ۵۰۳ پاسخ می‌دهند و بقیه‌ی ماژول سالم کار می‌کند.
func (h *Handler) SetStorage(st storage.Storage) { h.storage = st }

// attachmentDownloadURL — مسیر دانلود احرازشده‌ی پیوست (از ریشه‌ی دامنه،
// شامل /api/v1). پوشه‌ی ticket-attachments خصوصی است و روی /static/uploads
// سرو نمی‌شود؛ این تنها راه گرفتن فایل است و هدر احراز + تنانت می‌خواهد.
func attachmentDownloadURL(a *domain.Attachment) string {
	return fmt.Sprintf("/api/v1/support/tickets/%s/attachments/%s/download", a.TicketID, a.ID)
}

func toAttachmentResponse(a *domain.Attachment) dto.AttachmentResponse {
	dl := attachmentDownloadURL(a)
	return dto.AttachmentResponse{
		ID: a.ID, TicketID: a.TicketID, FileURL: dl, DownloadURL: dl, FileName: a.FileName,
		ContentType: a.ContentType, SizeBytes: a.SizeBytes, CreatedAt: a.CreatedAt,
	}
}

// attachmentKey — کلید شیء storage پیوست. ردیف‌های تازه کلید را جدا دارند؛
// قدیمی‌ها از file_url درمی‌آیند. در هر دو حال کلید باید زیر پوشه‌ی همین
// شرکت و همین تیکت باشد، وگرنه فایل باز/حذف نمی‌شود.
func (h *Handler) attachmentKey(a *domain.Attachment) (string, bool) {
	key := a.StorageKey
	if key == "" {
		k, ok := upload.KeyFromStoredURL(h.storage, a.FileURL, "ticket-attachments")
		if !ok {
			return "", false
		}
		key = k
	}
	if !upload.KeyBelongsTo(key, "ticket-attachments", a.TenantID.String(), a.TicketID.String()) {
		return "", false
	}
	return key, true
}

// نوع‌های مجاز پیوست تیکت — تصویر برای اسکرین‌شات، PDF/آفیس برای مستندات.
var allowedTicketFileTypes = map[string]bool{
	"application/pdf":          true,
	"application/zip":          true,
	"application/octet-stream": true,
	"text/plain":               true,
	"text/csv":                 true,
	"application/vnd.ms-excel": true,
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": true,
	"application/msword": true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
}

const maxTicketFileBytes = 20 << 20 // ۲۰ مگابایت

// UploadAttachment — POST /support/tickets/{id}/attachments (multipart: file)
func (h *Handler) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil {
		response.Error(w, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503))
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	ticketID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxTicketFileBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از حد مجاز است (حداکثر ۲۰ مگابایت)", 413))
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
	if !allowedTicketFileTypes[ct] && !strings.HasPrefix(ct, "image/") {
		response.Error(w, apperror.New("INVALID_FILE_TYPE", "نوع فایل مجاز نیست (تصویر، PDF، آفیس، ZIP)", 400))
		return
	}

	prefix := fmt.Sprintf("ticket-attachments/%s/%s", tenantID.String(), ticketID.String())
	key, err := h.storage.Save(r.Context(), prefix, header.Filename, ct, file)
	if err != nil {
		response.Error(w, apperror.New("UPLOAD_FAILED", "خطا در ذخیره فایل: "+err.Error(), 500))
		return
	}

	uploader := contextkey.UserID(r.Context())
	a := &domain.Attachment{
		TenantID: tenantID, TicketID: ticketID,
		FileURL: h.storage.URL(key), StorageKey: key, FileName: header.Filename,
		ContentType: ct, SizeBytes: header.Size, UploadedBy: &uploader,
	}
	if err := h.tickets.AddAttachment(r.Context(), a, actorFromCtx(r)); err != nil {
		// فایل را برگردان تا زباله در storage نماند
		_ = h.storage.Delete(r.Context(), key)
		response.Error(w, err)
		return
	}
	response.Created(w, toAttachmentResponse(a))
}

// ListAttachments — GET /support/tickets/{id}/attachments
func (h *Handler) ListAttachments(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	ticketID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	// دسترسی خواندن تیکت را اول بررسی کن تا پیوستِ تیکتِ خصوصی لو نرود
	if _, err := h.tickets.Get(r.Context(), tenantID, ticketID, actorFromCtx(r)); err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.tickets.Attachments(r.Context(), tenantID, ticketID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.AttachmentResponse, 0, len(items))
	for i := range items {
		a := items[i]
		out = append(out, toAttachmentResponse(&a))
	}
	response.OK(w, out)
}

// DownloadAttachment — GET /support/tickets/{id}/attachments/{attId}/download
//
// استریم مستقیم در همین پاسخ احرازشده (مجوز ticketing:ticket:read در روت +
// دسترسی دیدن تیکت و مالکیت شرکت در usecase)؛ هیچ URL عمومی یا ریدایرکتی
// ساخته نمی‌شود.
func (h *Handler) DownloadAttachment(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil {
		response.Error(w, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503))
		return
	}
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	ticketID, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	attID, err := uuidParam(r, "attId")
	if err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.tickets.AttachmentForDownload(r.Context(), tenantID, ticketID, attID, actorFromCtx(r))
	if err != nil {
		response.Error(w, err)
		return
	}
	key, ok := h.attachmentKey(a)
	if !ok {
		response.Error(w, apperror.New("FILE_GONE", "فایل پیوست یافت نشد", 404))
		return
	}
	rc, err := h.storage.Open(r.Context(), key)
	if err != nil {
		response.Error(w, apperror.New("FILE_GONE", "فایل پیوست یافت نشد", 404))
		return
	}
	upload.ServeDownload(w, rc, a.FileName, a.ContentType, a.SizeBytes)
}

// DeleteAttachment — DELETE /support/attachments/{attId}
//
// اول شیء storage حذف می‌شود، بعد ردیف؛ اگر حذف فایل نشد ردیف می‌ماند تا
// تلاش دوباره ممکن باشد و پیوست «حذف‌شده» روی storage زنده نماند.
func (h *Handler) DeleteAttachment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "attId")
	if err != nil {
		response.Error(w, err)
		return
	}
	actor := actorFromCtx(r)
	a, err := h.tickets.AttachmentForDelete(r.Context(), tenantID, id, actor)
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.storage != nil {
		// کلید نامعتبر/ناشناخته یعنی شیئی که مال این تیکت نیست یا از URL
		// قدیمی درنمی‌آید؛ آن را دست نمی‌زنیم و فقط ردیف خودمان حذف می‌شود.
		if key, ok := h.attachmentKey(a); ok {
			if err := h.storage.Delete(r.Context(), key); err != nil {
				response.Error(w, apperror.New("ATTACHMENT_DELETE_FAILED", "حذف فایل پیوست ناموفق بود", 500))
				return
			}
		}
	}
	if err := h.tickets.DeleteAttachment(r.Context(), tenantID, id, actor); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}
