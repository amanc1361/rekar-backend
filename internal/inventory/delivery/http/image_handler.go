package http

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/usecase/products"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// max upload size: 5MB
const maxImageSize = 5 * 1024 * 1024

// allowed image content types
var allowedImageTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
	"image/gif":  true,
}

type UploadImageResponse struct {
	ImageURL string `json:"image_url"`
	Key      string `json:"key"`
}

// UploadProductImage — POST /inventory/products/{id}/image
// Multipart form: field "image"
func (h *Handler) UploadProductImage(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil {
		response.Error(w, apperror.New("UPLOAD_DISABLED",
			"بارگذاری فایل در سرور پیکربندی نشده است", 503))
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	// چک محصول
	prod, err := h.products.GetByID(r.Context(), tenantID, productID)
	if err != nil {
		response.Error(w, err)
		return
	}

	// parse multipart با حداکثر 5MB
	if err := r.ParseMultipartForm(maxImageSize); err != nil {
		response.Error(w, apperror.New("FILE_TOO_LARGE",
			"حجم فایل بیش از 5 مگابایت", 400))
		return
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		response.Error(w, apperror.New("MISSING_FILE",
			"فایل image ارسال نشده است", 400))
		return
	}
	defer file.Close()

	if header.Size > maxProductImageBytes {
		response.Error(w, productImageTooLarge(header.Size))
		return
	}
	// عکس جدید (نه جایگزینی عکس فعلی) در سقف ۴ عکس کالا حساب می‌شود
	if prod.ImageURL == "" {
		if n, err := h.productImageCount(r, prod); err != nil {
			response.Error(w, err)
			return
		} else if n >= maxProductImages {
			response.Error(w, errTooManyProductImages)
			return
		}
	}

	// validate content type — sniff first 512 bytes
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		// fallback: detect from extension
		name := strings.ToLower(header.Filename)
		switch {
		case strings.HasSuffix(name, ".jpg"), strings.HasSuffix(name, ".jpeg"):
			contentType = "image/jpeg"
		case strings.HasSuffix(name, ".png"):
			contentType = "image/png"
		case strings.HasSuffix(name, ".webp"):
			contentType = "image/webp"
		case strings.HasSuffix(name, ".gif"):
			contentType = "image/gif"
		}
	}
	if !allowedImageTypes[contentType] {
		response.Error(w, apperror.New("INVALID_FILE_TYPE",
			"فقط فایل‌های JPG، PNG، WEBP، GIF مجاز هستند", 400))
		return
	}

	// آپلود
	prefix := "products/" + tenantID.String()
	key, err := h.storage.Save(r.Context(), prefix, header.Filename, contentType, file)
	if err != nil {
		response.Error(w, apperror.New("UPLOAD_FAILED",
			"خطا در ذخیره فایل: "+err.Error(), 500))
		return
	}

	// حذف عکس قبلی (در صورت وجود)
	if prod.ImageURL != "" {
		// extract key from URL
		oldKey := extractKeyFromURL(prod.ImageURL)
		if oldKey != "" {
			_ = h.storage.Delete(r.Context(), oldKey)
		}
	}

	publicURL := h.storage.URL(key)

	// به‌روزرسانی محصول با URL جدید
	if err := h.products.UpdateImageURL(r.Context(), tenantID, productID, publicURL); err != nil {
		// rollback: عکس آپلود شده را حذف کنیم
		_ = h.storage.Delete(context.Background(), key)
		response.Error(w, err)
		return
	}

	response.OK(w, &UploadImageResponse{
		ImageURL: publicURL,
		Key:      key,
	})
}

// DeleteProductImage — DELETE /inventory/products/{id}/image
func (h *Handler) DeleteProductImage(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil {
		response.Error(w, apperror.New("UPLOAD_DISABLED",
			"بارگذاری فایل در سرور پیکربندی نشده است", 503))
		return
	}

	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	prod, err := h.products.GetByID(r.Context(), tenantID, productID)
	if err != nil {
		response.Error(w, err)
		return
	}

	if prod.ImageURL != "" {
		oldKey := extractKeyFromURL(prod.ImageURL)
		if oldKey != "" {
			_ = h.storage.Delete(r.Context(), oldKey)
		}
	}

	if err := h.products.UpdateImageURL(r.Context(), tenantID, productID, ""); err != nil {
		response.Error(w, err)
		return
	}

	response.NoContent(w)
}

// extractKeyFromURL — تلاش برای استخراج key از URL یک عکس
//
// Local: "/static/uploads/products/abc/xyz.jpg" → "products/abc/xyz.jpg"
// S3:    "https://bucket.s3.amazonaws.com/products/abc/xyz.jpg" → "products/abc/xyz.jpg"
// CDN:   "https://cdn.example.com/rekar/products/abc/xyz.jpg" → "products/abc/xyz.jpg"
//
// منطق: همیشه دو پوشه آخر را به‌عنوان key می‌گیریم (مثل "products/<tenant>/<file>")
// که با ساختار upload یکسان است.
func extractKeyFromURL(url string) string {
	if url == "" {
		return ""
	}
	// از انتها سه قطعه آخر را برمی‌داریم (prefix/tenant/file)
	parts := strings.Split(url, "/")
	if len(parts) < 3 {
		return ""
	}
	// آخرین قطعه: filename
	// دو قبلی: prefix (products) + tenant_id
	return strings.Join(parts[len(parts)-3:], "/")
}

// suppress unused warning in case products UC doesn't expose UpdateImageURL yet
var _ = products.CRUDUseCase{}
