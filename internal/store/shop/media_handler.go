package shop

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/imageproc"
)

func (h *Handler) media(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListMedia(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) uploadMedia(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, imageproc.MaxInputBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		response.Error(w, apperror.New("SHOP_MEDIA_SIZE", "حجم تصویر حداکثر ۱۵ مگابایت است", 413))
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		response.Error(w, apperror.New("SHOP_MEDIA_FILE", "فایل تصویر ارسال نشده است", 400))
		return
	}
	defer file.Close()
	out, err := h.svc.UploadMedia(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), header.Filename, r.FormValue("alt_text"), header.Size, file)
	reply(w, out, err)
}

func (h *Handler) updateMedia(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		AltText string `json:"alt_text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.UpdateMediaAlt(r.Context(), contextkey.TenantID(r.Context()), id, in.AltText)
	reply(w, out, err)
}

func (h *Handler) deleteMedia(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"deleted": true}, h.svc.DeleteMedia(r.Context(), contextkey.TenantID(r.Context()), id))
}
