package shop

import (
	"fmt"
	"io"
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) exportBundleArchive(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ExportBundleArchive(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="rekar-storefront-%s.zip"`, contextkey.TenantID(r.Context())))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

func (h *Handler) exportBundle(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ExportBundle(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) importBundle(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<10))
	if err != nil {
		response.Error(w, apperror.New("SHOP_BUNDLE_SIZE", "حجم بسته فروشگاه حداکثر ۵۱۲ کیلوبایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.ImportBundle(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), raw)
	reply(w, out, err)
}

func (h *Handler) previewBundle(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<10))
	if err != nil {
		response.Error(w, apperror.New("SHOP_BUNDLE_SIZE", "حجم بسته فروشگاه حداکثر ۵۱۲ کیلوبایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.PreviewBundle(r.Context(), contextkey.TenantID(r.Context()), raw)
	reply(w, out, err)
}

func readBundleArchive(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(w, r.Body, maxStorefrontArchiveBytes))
}

func (h *Handler) previewBundleArchive(w http.ResponseWriter, r *http.Request) {
	raw, err := readBundleArchive(w, r)
	if err != nil {
		response.Error(w, apperror.New("SHOP_ARCHIVE_SIZE", "حجم بسته کامل فروشگاه حداکثر ۶۴ مگابایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.PreviewBundleArchive(r.Context(), contextkey.TenantID(r.Context()), raw)
	reply(w, out, err)
}

func (h *Handler) importBundleArchive(w http.ResponseWriter, r *http.Request) {
	raw, err := readBundleArchive(w, r)
	if err != nil {
		response.Error(w, apperror.New("SHOP_ARCHIVE_SIZE", "حجم بسته کامل فروشگاه حداکثر ۶۴ مگابایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.ImportBundleArchive(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), raw)
	reply(w, out, err)
}
