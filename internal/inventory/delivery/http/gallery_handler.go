package http

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/imageproc"
)

// SetImageRepo — تزریق repository گالری
func (h *Handler) SetImageRepo(r domain.ProductImageRepository) { h.images = r }

type productImageResp struct {
	ID        string `json:"id"`
	ThumbURL  string `json:"thumb_url"`
	CardURL   string `json:"card_url"`
	LargeURL  string `json:"large_url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	AltText   string `json:"alt_text"`
	SortOrder int    `json:"sort_order"`
	IsPrimary bool   `json:"is_primary"`
}

func toImageResp(i *domain.ProductImage) productImageResp {
	return productImageResp{
		ID: i.ID.String(), ThumbURL: i.ThumbURL, CardURL: i.CardURL, LargeURL: i.LargeURL,
		Width: i.Width, Height: i.Height, AltText: i.AltText, SortOrder: i.SortOrder, IsPrimary: i.IsPrimary,
	}
}

// GET /inventory/products/{id}/images
func (h *Handler) ListProductImages(w http.ResponseWriter, r *http.Request) {
	if h.images == nil {
		response.OK(w, []productImageResp{})
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	imgs, err := h.images.ListByProduct(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]productImageResp, 0, len(imgs))
	for _, i := range imgs {
		out = append(out, toImageResp(i))
	}
	response.OK(w, out)
}

// POST /inventory/products/{id}/images  (multipart: image)
// آپلود + بهینه‌سازی: سه سایز (200/600/1600) ساخته و ذخیره می‌شود.
func (h *Handler) UploadProductGalleryImage(w http.ResponseWriter, r *http.Request) {
	if h.storage == nil || h.images == nil {
		response.Error(w, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if _, err := h.products.GetByID(r.Context(), tenantID, productID); err != nil {
		response.Error(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, imageproc.MaxInputBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		response.Error(w, apperror.New("FILE_TOO_LARGE", "حجم فایل بیش از حد مجاز است (حداکثر ۱۵ مگابایت)", 413))
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		response.Error(w, apperror.New("NO_FILE", "فایل تصویر ارسال نشده", 400))
		return
	}
	defer file.Close()

	variants, err := imageproc.Process(file, imageproc.DefaultSizes)
	if err != nil {
		response.Error(w, apperror.New("INVALID_IMAGE", err.Error(), 400))
		return
	}

	// ذخیره‌ی هر سایز
	base := strings.TrimSuffix(header.Filename, "."+strings.ToLower(strings.TrimPrefix(strings.ToLower(filepathExt(header.Filename)), ".")))
	base = sanitizeName(base)
	prefix := fmt.Sprintf("products/%s/%s", tenantID.String(), productID.String())
	img := &domain.ProductImage{TenantID: tenantID, ProductID: productID}
	keys := make([]string, 0, 3)
	for _, v := range variants {
		key, err := h.storage.Save(r.Context(), prefix, fmt.Sprintf("%s-%s.jpg", base, v.Name), v.Type, bytes.NewReader(v.Data))
		if err != nil {
			for _, k := range keys {
				_ = h.storage.Delete(r.Context(), k)
			}
			response.Error(w, apperror.New("UPLOAD_FAILED", "خطا در ذخیره فایل: "+err.Error(), 500))
			return
		}
		keys = append(keys, key)
		url := h.storage.URL(key)
		switch v.Name {
		case "thumb":
			img.ThumbURL = url
		case "card":
			img.CardURL = url
		case "large":
			img.LargeURL, img.Width, img.Height = url, v.Width, v.Height
		}
	}
	img.StorageKeys = keys

	created, err := h.images.Create(r.Context(), img)
	if err != nil {
		for _, k := range keys {
			_ = h.storage.Delete(r.Context(), k)
		}
		response.Error(w, err)
		return
	}
	// همگام‌سازی image_url محصول (سازگاری با کد قبلی) با عکس اصلی
	if created.IsPrimary {
		_ = h.products.UpdateImageURL(r.Context(), tenantID, productID, created.CardURL)
	}
	response.OK(w, toImageResp(created))
}

// DELETE /inventory/products/images/{imageId}
func (h *Handler) DeleteProductGalleryImage(w http.ResponseWriter, r *http.Request) {
	if h.images == nil {
		response.Error(w, apperror.ErrNotFound)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "imageId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	img, err := h.images.Delete(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.storage != nil {
		for _, k := range img.StorageKeys {
			_ = h.storage.Delete(r.Context(), k)
		}
	}
	h.syncPrimaryImageURL(r, tenantID, img.ProductID)
	response.OK(w, map[string]bool{"ok": true})
}

// PUT /inventory/products/images/{imageId}/primary
func (h *Handler) SetPrimaryProductImage(w http.ResponseWriter, r *http.Request) {
	if h.images == nil {
		response.Error(w, apperror.ErrNotFound)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "imageId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var body struct {
		ProductID uuid.UUID `json:"product_id"`
	}
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.images.SetPrimary(r.Context(), tenantID, body.ProductID, id); err != nil {
		response.Error(w, err)
		return
	}
	h.syncPrimaryImageURL(r, tenantID, body.ProductID)
	response.OK(w, map[string]bool{"ok": true})
}

// PUT /inventory/products/{id}/images/order  {ids:[...]}
func (h *Handler) ReorderProductImages(w http.ResponseWriter, r *http.Request) {
	if h.images == nil {
		response.Error(w, apperror.ErrNotFound)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var body struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.images.Reorder(r.Context(), tenantID, productID, body.IDs); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"ok": true})
}

func (h *Handler) syncPrimaryImageURL(r *http.Request, tenantID, productID uuid.UUID) {
	imgs, err := h.images.ListByProduct(r.Context(), tenantID, productID)
	if err != nil {
		return
	}
	url := ""
	for _, i := range imgs {
		if i.IsPrimary {
			url = i.CardURL
			break
		}
	}
	_ = h.products.UpdateImageURL(r.Context(), tenantID, productID, url)
}

func filepathExt(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}

func sanitizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	out := b.String()
	if out == "" {
		out = "img"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out + "-" + uuid.New().String()[:8]
}
