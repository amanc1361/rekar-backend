package invoicing

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/storage"
)

// MaxAttachmentBytes — حد پیش‌فرض حجم پیوست
const MaxAttachmentBytes = 400 << 10

// AttachmentStore — پیوست یک نوع فاکتور (جدول خودش)
type AttachmentStore interface {
	AttachmentKey(ctx context.Context, tenantID, id uuid.UUID) (key, name, contentType string, err error)
	SetAttachment(ctx context.Context, tenantID, id uuid.UUID, key, name, contentType string, size int) (string, error)
}

func attachmentLimit(st AttachmentStore) int64 {
	if s, ok := st.(interface{ AttachmentLimit() int64 }); ok {
		return s.AttachmentLimit()
	}
	return MaxAttachmentBytes
}

// UploadAttachment — یک فایل با محدودیت اندازه متناسب با سند و اعتبارسنجی مشترک پیوست‌ها؛ جایگزین فایل قبلی
func UploadAttachment(w http.ResponseWriter, r *http.Request, files storage.Storage, st AttachmentStore, tenantID, id uuid.UUID, prefix string) {
	if files == nil {
		response.Error(w, apperror.New("STORAGE_UNAVAILABLE", "سرویس ذخیره‌ی فایل در دسترس نیست", 503))
		return
	}
	if _, _, _, err := st.AttachmentKey(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	limit := attachmentLimit(st)
	tooLarge := apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از حد مجاز است", 413)
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	if err := r.ParseMultipartForm(limit + (64 << 10)); err != nil {
		response.Error(w, tooLarge)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	count := 0
	if r.MultipartForm != nil {
		for _, files := range r.MultipartForm.File {
			count += len(files)
		}
	}
	if count != 1 {
		response.Error(w, apperror.New("INVALID_FILES", "برای هر فاکتور دقیقاً یک فایل ارسال کنید", 400))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل ارسال نشده", 400))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل ناخواناست", 400))
		return
	}
	if int64(len(data)) > limit {
		response.Error(w, tooLarge)
		return
	}
	contentType, err := validateAttachment(header.Filename, data)
	if err != nil {
		response.Error(w, err)
		return
	}
	key, err := files.Save(r.Context(), fmt.Sprintf("%s/%s/%s", prefix, tenantID, id), header.Filename, contentType, bytes.NewReader(data))
	if err != nil {
		response.Error(w, apperror.New("UPLOAD_FAILED", "ذخیره‌ی فایل ناموفق بود", 500).Wrap(err))
		return
	}
	old, err := st.SetAttachment(r.Context(), tenantID, id, key, filepath.Base(header.Filename), contentType, len(data))
	if err != nil {
		_ = files.Delete(r.Context(), key)
		response.Error(w, err)
		return
	}
	if old != "" {
		_ = files.Delete(r.Context(), old)
	}
	response.OK(w, map[string]any{"attachment_name": filepath.Base(header.Filename), "attachment_size": len(data)})
}

func DownloadAttachment(w http.ResponseWriter, r *http.Request, files storage.Storage, st AttachmentStore, tenantID, id uuid.UUID) {
	key, name, contentType, err := st.AttachmentKey(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if key == "" || files == nil {
		response.Error(w, apperror.New("NO_ATTACHMENT", "این فاکتور پیوست ندارد", 404))
		return
	}
	rc, err := files.Open(r.Context(), key)
	if err != nil {
		response.Error(w, apperror.New("ATTACHMENT_UNAVAILABLE", "فایل پیوست در دسترس نیست", 404))
		return
	}
	defer rc.Close()
	limit := attachmentLimit(st)
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		response.Error(w, apperror.New("ATTACHMENT_UNAVAILABLE", "خواندن فایل پیوست ناموفق بود", 500))
		return
	}
	if int64(len(data)) > limit {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم پیوست بیش از حد مجاز است", 413))
		return
	}
	// Never trust a legacy MIME value. Unsupported historical files remain download-only.
	contentType = "application/octet-stream"
	if validated, err := validateAttachment(name, data); err == nil {
		contentType = validated
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(filepath.Base(name))))
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(data)
}

func DeleteAttachment(w http.ResponseWriter, r *http.Request, files storage.Storage, st AttachmentStore, tenantID, id uuid.UUID) {
	old, err := st.SetAttachment(r.Context(), tenantID, id, "", "", "", 0)
	if err != nil {
		response.Error(w, err)
		return
	}
	if old != "" && files != nil {
		_ = files.Delete(r.Context(), old)
	}
	response.OK(w, map[string]bool{"deleted": true})
}
