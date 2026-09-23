package http

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/ticketing/delivery/dto"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
	"github.com/saas-accounting/backend/pkg/storage"
)

// SetStorage فضای ذخیره‌سازی را تزریق می‌کند. اگر nil بماند، مسیرهای
// پیوست با ۵۰۳ پاسخ می‌دهند و بقیه‌ی ماژول سالم کار می‌کند.
func (h *Handler) SetStorage(st storage.Storage) { h.storage = st }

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
		FileURL: h.storage.URL(key), FileName: header.Filename,
		ContentType: ct, SizeBytes: header.Size, UploadedBy: &uploader,
	}
	if err := h.tickets.AddAttachment(r.Context(), a, actorFromCtx(r)); err != nil {
		// فایل را برگردان تا زباله در storage نماند
		_ = h.storage.Delete(r.Context(), key)
		response.Error(w, err)
		return
	}
	response.Created(w, dto.AttachmentResponse{
		ID: a.ID, TicketID: a.TicketID, FileURL: a.FileURL, FileName: a.FileName,
		ContentType: a.ContentType, SizeBytes: a.SizeBytes, CreatedAt: a.CreatedAt,
	})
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
		out = append(out, dto.AttachmentResponse{
			ID: a.ID, TicketID: a.TicketID, FileURL: a.FileURL, FileName: a.FileName,
			ContentType: a.ContentType, SizeBytes: a.SizeBytes, CreatedAt: a.CreatedAt,
		})
	}
	response.OK(w, out)
}

// DeleteAttachment — DELETE /support/attachments/{attId}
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
	if err := h.tickets.DeleteAttachment(r.Context(), tenantID, id, actorFromCtx(r)); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}
