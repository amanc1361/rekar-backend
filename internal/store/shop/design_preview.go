package shop

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Private preview uses the same catalog/price/stock queries as the public
// storefront, including when publication is disabled. It never writes settings.
func (h *Handler) designPreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var in struct {
		Template  TemplatePackage `json:"template"`
		ProductID *uuid.UUID      `json:"product_id,omitempty"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if err := validateTemplatePackage(&in.Template); err != nil {
		reply(w, nil, err)
		return
	}
	tenant := contextkey.TenantID(r.Context())
	st, err := h.svc.Settings(r.Context(), tenant)
	if err != nil {
		reply(w, nil, err)
		return
	}
	products, total, err := h.svc.catalogForTenant(r.Context(), tenant, st, CatalogQuery{Limit: 24})
	if err != nil {
		reply(w, nil, err)
		return
	}
	featured, _, err := h.svc.catalogForTenant(r.Context(), tenant, st, CatalogQuery{Limit: 8, Featured: true})
	if err != nil {
		reply(w, nil, err)
		return
	}
	categories, err := h.svc.categoriesForTenant(r.Context(), tenant)
	if err != nil {
		reply(w, nil, err)
		return
	}
	collections := map[string][]*ProductCard{}
	for _, section := range in.Template.Sections {
		if !section.Enabled || section.Kind != "collection" || section.Settings == nil {
			continue
		}
		id := section.Settings.CategoryID
		if _, ok := collections[id]; ok {
			continue
		}
		category, _ := uuid.Parse(id)
		items, _, err := h.svc.catalogForTenant(r.Context(), tenant, st, CatalogQuery{Limit: 24, CategoryID: &category})
		if err != nil {
			reply(w, nil, err)
			return
		}
		collections[id] = items
	}
	var product *ProductDetail
	id := in.ProductID
	if id == nil && len(products) > 0 {
		id = &products[0].ID
	}
	if id != nil {
		product, err = h.svc.productForTenant(r.Context(), tenant, st, *id)
		if err != nil {
			reply(w, nil, err)
			return
		}
	}
	store := &ShopInfo{Name: st.DisplayName, Tagline: st.Tagline, Description: st.Description, CoverURL: st.CoverURL, LogoURL: st.LogoURL, NavigationItems: st.NavigationItems, FooterText: st.FooterText, ShowContactInFooter: st.ShowContactInFooter, ContactPhone: st.ContactPhone, ContactEmail: st.ContactEmail, Address: st.Address}
	if store.Name == "" {
		_ = h.svc.db.QueryRow(r.Context(), `SELECT name FROM tenants WHERE id=$1`, tenant).Scan(&store.Name)
	}
	reply(w, map[string]any{"store": store, "products": products, "total": total, "featured": featured, "categories": categories, "collections": collections, "product": product}, nil)
}
