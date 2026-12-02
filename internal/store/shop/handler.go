package shop

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	storereturns "github.com/saas-accounting/backend/internal/store/returns"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — تنظیمات فروشگاه (پنل) و کاتالوگ عمومی (بدون ورود، با زیردامنه)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SHOP"))
		r.With(middleware.RequirePermission("store:order:manage")).Put("/shop/orders/{id}/shipment", h.shipment)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/return-requests/{id}/refund", h.requestRefund)
		r.Route("/shop/growth", func(r chi.Router) {
			r.Use(middleware.RequirePermission("store:storefront:manage"))
			r.Get("/settings", h.growthSettings)
			r.Put("/settings", h.growthSettings)
			r.Get("/coupons", h.growthCoupons)
			r.Post("/coupons", h.growthCoupons)
			r.Get("/feedback", h.growthFeedback)
			r.Put("/feedback/{id}", h.growthFeedback)
			r.Get("/stats", h.growthStats)
			r.Get("/messages", h.growthMessages)
			r.Post("/messages/{id}/retry", h.growthMessages)
		})
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/settings", h.settings)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/settings", h.saveSettings)
		r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/shop/orders", h.orders)
		r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/shop/orders/{id}", h.orderDetail)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/orders/{id}/status", h.setStatus)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/orders/{id}/mark-paid", h.markPaid)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/orders/{id}/return", h.returnOrder)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/orders/{id}/confirm-refund", h.confirmRefund)
		r.With(middleware.RequirePermission("store:order:read", "store:order:manage")).Get("/shop/return-requests", h.returnRequests)
		r.With(middleware.RequirePermission("store:order:manage")).Post("/shop/return-requests/{id}/review", h.reviewReturnRequest)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/products", h.adminProducts)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/products/{id}", h.saveListing)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/products/bulk", h.bulkList)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/domains", h.domains)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/domain-routing", h.domainRouting)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/domains", h.createDomain)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/domains/{id}/verify", h.verifyDomain)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/domains/{id}", h.deleteDomain)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/api-keys", h.connectorKeys)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/api-keys", h.createConnectorKey)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/api-keys/{id}", h.revokeConnectorKey)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/webhooks", h.webhookEndpoints)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/webhooks", h.createWebhookEndpoint)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/webhooks/{id}", h.deleteWebhookEndpoint)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/webhooks/{id}/deliveries", h.webhookDeliveries)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/webhook-deliveries/{id}/retry", h.retryWebhookDelivery)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/templates", h.templates)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/catalog/{kind}/{id}/versions", h.marketplaceCatalogVersions)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/catalog/{kind}/{id}/install", h.installMarketplaceCatalogItem)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/catalog/{kind}/{id}/versions/{versionId}/install", h.installMarketplaceCatalogVersion)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/templates/import", h.importTemplate)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/design-preview", h.designPreview)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/templates/{id}/activate", h.activateTemplate)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/templates/{id}/versions", h.templateVersions)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/templates/{id}/versions/{versionId}/restore", h.restoreTemplateVersion)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/templates/{id}", h.deleteTemplate)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/modules", h.modules)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/modules/import", h.importModule)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/modules/{id}/publish", h.publishModule)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/modules/{id}/versions", h.moduleVersions)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/modules/{id}/versions/{versionId}/restore", h.restoreModuleVersion)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/modules/{id}/state", h.setModuleState)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/modules/{id}", h.deleteModule)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/pages", h.pages)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/pages", h.savePage)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/pages/{id}/publish", h.publishPage)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/pages/{id}/unpublish", h.unpublishPage)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/pages/{id}/versions", h.pageVersions)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/pages/{id}/versions/{versionId}/restore", h.restorePageVersion)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/pages/{id}", h.deletePage)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/media", h.media)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/media", h.uploadMedia)
		r.With(middleware.RequirePermission("store:storefront:manage")).Put("/shop/media/{id}", h.updateMedia)
		r.With(middleware.RequirePermission("store:storefront:manage")).Delete("/shop/media/{id}", h.deleteMedia)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/bundle", h.exportBundle)
		r.With(middleware.RequirePermission("store:storefront:read", "store:storefront:manage")).Get("/shop/bundle/archive", h.exportBundleArchive)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/bundle/preview", h.previewBundle)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/bundle/archive/preview", h.previewBundleArchive)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/bundle/archive/import", h.importBundleArchive)
		r.With(middleware.RequirePermission("store:storefront:manage")).Post("/shop/bundle/import", h.importBundle)
	})
	// مسیرهای عمومی با محدودیت تعداد درخواست هر IP (جلوگیری از سفارش جعلی، حدس شماره‌ی سفارش و بار بیش از حد)
	browse := middleware.RateLimit("shop-browse", 300, time.Minute)
	r.With(browse).Get("/public/shop/domain/{hostname}", h.resolveDomain)
	r.With(browse).Get("/public/shop/host/{hostname}", h.resolveHost)
	r.Route("/public/shop/{subdomain}", func(r chi.Router) {
		h.registerGrowthPublic(r, false)
		r.With(browse).Get("/", h.info)
		r.With(browse).Get("/products", h.catalog)
		r.With(browse).Get("/featured", h.featured)
		r.With(browse).Get("/categories", h.categories)
		r.With(browse).Get("/sitemap", h.publicSitemap)
		r.With(browse).Get("/pages/{slug}", h.publicPage)
		r.With(browse).Get("/products/{id}", h.product)
		r.With(browse).Get("/shipping-methods", h.shipping)
		r.With(middleware.RateLimit("shop-otp", 3, 10*time.Minute)).Post("/otp", h.requestOTP)
		r.With(middleware.RateLimit("shop-order", 5, 10*time.Minute)).Post("/orders", h.placeOrder)
		r.With(middleware.RateLimit("shop-track", 30, 10*time.Minute)).Post("/orders/{number}/track", h.track)
		r.With(middleware.RateLimit("shop-account-session", 10, 10*time.Minute)).Post("/account/session", h.createCustomerSession)
		r.With(middleware.RateLimit("shop-account", 120, 10*time.Minute)).Get("/account/orders", h.customerOrders)
		r.With(middleware.RateLimit("shop-account", 120, 10*time.Minute)).Get("/account/profile", h.customerProfile)
		r.With(middleware.RateLimit("shop-account", 120, 10*time.Minute)).Get("/account/return-requests", h.customerReturnRequests)
		r.With(middleware.RateLimit("shop-account-return", 10, 10*time.Minute)).Post("/account/return-requests", h.createCustomerReturnRequest)
		r.With(middleware.RateLimit("shop-account-session", 20, 10*time.Minute)).Delete("/account/session", h.revokeCustomerSession)
	})
	r.Route("/storefront-connector/v1", func(r chi.Router) {
		h.registerGrowthPublic(r, true)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/store", h.connectorInfo)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/products", h.connectorCatalog)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/categories", h.connectorCategories)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/sitemap", h.connectorSitemap)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/pages", h.connectorPages)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/pages/{slug}", h.connectorPage)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/products/{id}", h.connectorProduct)
		r.With(middleware.RateLimit("shop-connector-catalog", 600, time.Minute), h.connectorAuth(ConnectorScopeCatalogRead)).Get("/shipping-methods", h.connectorShipping)
		r.With(middleware.RateLimit("shop-connector-otp", 20, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersWrite)).Post("/otp", h.connectorRequestOTP)
		r.With(middleware.RateLimit("shop-connector-account", 20, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Post("/account/session", h.connectorCreateCustomerSession)
		r.With(middleware.RateLimit("shop-connector-account", 120, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Get("/account/orders", h.connectorCustomerOrders)
		r.With(middleware.RateLimit("shop-connector-account", 120, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Get("/account/profile", h.connectorCustomerProfile)
		r.With(middleware.RateLimit("shop-connector-account", 120, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Get("/account/return-requests", h.connectorCustomerReturnRequests)
		r.With(middleware.RateLimit("shop-connector-account", 20, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Post("/account/return-requests", h.connectorCreateCustomerReturnRequest)
		r.With(middleware.RateLimit("shop-connector-account", 20, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Delete("/account/session", h.connectorRevokeCustomerSession)
		r.With(middleware.RateLimit("shop-connector-order", 30, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersWrite)).Post("/orders", h.connectorPlaceOrder)
		r.With(middleware.RateLimit("shop-connector-track", 120, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Get("/orders/{number}", h.connectorTrack)
		r.With(middleware.RateLimit("shop-connector-track", 120, 10*time.Minute), h.connectorAuth(ConnectorScopeOrdersRead)).Post("/orders/track", h.connectorTrackPrivate)
		r.With(middleware.RateLimit("shop-connector-events", 600, time.Minute), h.connectorAuth(ConnectorScopeEventsRead)).Get("/changes/cursor", h.connectorChangeCursor)
		r.With(middleware.RateLimit("shop-connector-events", 600, time.Minute), h.connectorAuth(ConnectorScopeEventsRead)).Get("/changes", h.connectorChanges)
	})
}

func (h *Handler) marketplaceCatalogVersions(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.ListMarketplaceCatalogVersions(r.Context(), contextkey.TenantID(r.Context()), id, chi.URLParam(r, "kind"))
	reply(w, out, err)
}

func (h *Handler) installMarketplaceCatalogVersion(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "versionId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	if chi.URLParam(r, "kind") == "templates" {
		out, err := h.svc.InstallMarketplaceTemplateVersion(r.Context(), contextkey.TenantID(r.Context()), id, versionID)
		reply(w, out, err)
		return
	}
	if chi.URLParam(r, "kind") == "modules" {
		out, err := h.svc.InstallMarketplaceModuleVersion(r.Context(), contextkey.TenantID(r.Context()), id, versionID)
		reply(w, out, err)
		return
	}
	response.Error(w, apperror.ErrInvalidID)
}

func (h *Handler) installMarketplaceCatalogItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.InstallMarketplaceCatalogItem(r.Context(), contextkey.TenantID(r.Context()), id, chi.URLParam(r, "kind"))
	reply(w, out, err)
}

func (h *Handler) domains(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ListDomains(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}
func (h *Handler) domainRouting(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.DomainRoutingSettings(r.Context())
	reply(w, out, err)
}
func (h *Handler) createDomain(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.CreateDomain(r.Context(), contextkey.TenantID(r.Context()), in.Hostname)
	reply(w, out, err)
}
func (h *Handler) verifyDomain(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.VerifyDomain(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}
func (h *Handler) deleteDomain(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	reply(w, map[string]bool{"deleted": true}, h.svc.DeleteDomain(r.Context(), contextkey.TenantID(r.Context()), id))
}
func (h *Handler) resolveDomain(w http.ResponseWriter, r *http.Request) {
	subdomain, err := h.svc.ResolveDomain(r.Context(), chi.URLParam(r, "hostname"))
	reply(w, map[string]string{"subdomain": subdomain}, err)
}

func (h *Handler) resolveHost(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ResolveHost(r.Context(), chi.URLParam(r, "hostname"))
	reply(w, out, err)
}

func (h *Handler) RegisterPlatformRoutes(r chi.Router) {
	r.Get("/platform-admin/storefront-domain-settings", h.platformDomainSettings)
	r.Put("/platform-admin/storefront-domain-settings", h.savePlatformDomainSettings)
	r.Get("/platform-admin/storefront-library", h.platformStorefrontCatalog)
	r.Post("/platform-admin/storefront-library/archive/preview", h.previewPlatformCatalogArchive)
	r.Post("/platform-admin/storefront-library/archive/import", h.importPlatformCatalogArchive)
	r.Post("/platform-admin/storefront-library/templates", h.savePlatformCatalogTemplate)
	r.Post("/platform-admin/storefront-library/modules", h.savePlatformCatalogModule)
	r.Post("/platform-admin/storefront-library/{kind}/{id}/publish", h.publishPlatformCatalogItem)
	r.Post("/platform-admin/storefront-library/{kind}/{id}/archive", h.archivePlatformCatalogItem)
	r.Delete("/platform-admin/storefront-library/{kind}/{id}/draft", h.discardPlatformCatalogDraft)
	r.Get("/platform-admin/storefront-library/{kind}/{id}/versions", h.platformCatalogVersions)
	r.Post("/platform-admin/storefront-library/{kind}/{id}/versions/{versionId}/restore", h.restorePlatformCatalogVersion)
}

func (h *Handler) previewPlatformCatalogArchive(w http.ResponseWriter, r *http.Request) {
	raw, err := readBundleArchive(w, r)
	if err != nil {
		response.Error(w, apperror.New("SHOP_ARCHIVE_SIZE", "حجم بسته کامل فروشگاه حداکثر ۶۴ مگابایت است", http.StatusRequestEntityTooLarge))
		return
	}
	out, err := h.svc.PreviewCatalogArchive(r.Context(), raw)
	reply(w, out, err)
}

func (h *Handler) importPlatformCatalogArchive(w http.ResponseWriter, r *http.Request) {
	raw, err := readBundleArchive(w, r)
	if err != nil {
		response.Error(w, apperror.New("SHOP_ARCHIVE_SIZE", "حجم بسته کامل فروشگاه حداکثر ۶۴ مگابایت است", http.StatusRequestEntityTooLarge))
		return
	}
	query := r.URL.Query()
	tags := make([]string, 0)
	for _, tag := range strings.Split(query.Get("tags"), ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	featured, _ := strconv.ParseBool(query.Get("featured"))
	gallery := make([]string, 0)
	for _, imageURL := range strings.Split(query.Get("gallery_image_urls"), ",") {
		if imageURL = strings.TrimSpace(imageURL); imageURL != "" {
			gallery = append(gallery, imageURL)
		}
	}
	requiredModules := make([]string, 0)
	for _, moduleKey := range strings.Split(query.Get("required_module_keys"), ",") {
		if moduleKey = strings.TrimSpace(moduleKey); moduleKey != "" {
			requiredModules = append(requiredModules, moduleKey)
		}
	}
	minEngine, _ := strconv.Atoi(query.Get("min_engine_version"))
	var maxEngine *int
	if value, parseErr := strconv.Atoi(query.Get("max_engine_version")); parseErr == nil && value > 0 {
		maxEngine = &value
	}
	out, err := h.svc.ImportCatalogArchive(r.Context(), contextkey.UserID(r.Context()), raw, query.Get("kind"), query.Get("key"), CatalogMetadata{
		Category: query.Get("category"), Tags: tags, PreviewImageURL: query.Get("preview_image_url"), GalleryImageURLs: gallery,
		ReleaseNotes: query.Get("release_notes"), MinEngineVersion: minEngine, MaxEngineVersion: maxEngine, RequiredModuleKeys: requiredModules, Featured: featured,
	})
	reply(w, out, err)
}

func (h *Handler) platformStorefrontCatalog(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.StorefrontCatalog(r.Context())
	reply(w, out, err)
}

func (h *Handler) savePlatformCatalogTemplate(w http.ResponseWriter, r *http.Request) {
	var in CatalogPackageInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.SaveCatalogTemplate(r.Context(), contextkey.UserID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) savePlatformCatalogModule(w http.ResponseWriter, r *http.Request) {
	var in CatalogPackageInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.SaveCatalogModule(r.Context(), contextkey.UserID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) publishPlatformCatalogItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	err = h.svc.PublishCatalogItem(r.Context(), contextkey.UserID(r.Context()), id, chi.URLParam(r, "kind"))
	reply(w, map[string]bool{"published": err == nil}, err)
}

func (h *Handler) archivePlatformCatalogItem(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	err = h.svc.ArchiveCatalogItem(r.Context(), contextkey.UserID(r.Context()), id, chi.URLParam(r, "kind"))
	reply(w, map[string]bool{"archived": err == nil}, err)
}

func (h *Handler) discardPlatformCatalogDraft(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	err = h.svc.DiscardCatalogDraft(r.Context(), contextkey.UserID(r.Context()), id, chi.URLParam(r, "kind"))
	reply(w, map[string]bool{"discarded": err == nil}, err)
}

func (h *Handler) platformCatalogVersions(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.ListCatalogVersions(r.Context(), id, chi.URLParam(r, "kind"))
	reply(w, out, err)
}

func (h *Handler) restorePlatformCatalogVersion(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "versionId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	err = h.svc.RestoreCatalogVersion(r.Context(), contextkey.UserID(r.Context()), id, versionID, chi.URLParam(r, "kind"))
	reply(w, map[string]bool{"restored": err == nil}, err)
}
func (h *Handler) platformDomainSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.DomainRoutingSettings(r.Context())
	reply(w, out, err)
}
func (h *Handler) savePlatformDomainSettings(w http.ResponseWriter, r *http.Request) {
	var in DomainRoutingSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.SaveDomainRoutingSettings(r.Context(), in, contextkey.UserID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Settings(r.Context(), contextkey.TenantID(r.Context()))
	reply(w, out, err)
}

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in SettingsInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.SaveSettings(r.Context(), contextkey.TenantID(r.Context()), in)
	reply(w, out, err)
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Info(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func (h *Handler) catalog(w http.ResponseWriter, r *http.Request) {
	cq, err := catalogRequestQuery(r.URL.Query())
	if err != nil {
		response.Error(w, err)
		return
	}
	items, total, err := h.svc.Catalog(r.Context(), chi.URLParam(r, "subdomain"), cq)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) featured(w http.ResponseWriter, r *http.Request) {
	items, total, err := h.svc.Catalog(r.Context(), chi.URLParam(r, "subdomain"), CatalogQuery{Featured: true, Page: 1, Limit: 8})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) categories(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Categories(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func (h *Handler) product(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.Product(r.Context(), chi.URLParam(r, "subdomain"), id)
	reply(w, out, err)
}

func (h *Handler) publicSitemap(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Sitemap(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

func (h *Handler) placeOrder(w http.ResponseWriter, r *http.Request) {
	var in OrderInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	if secret := r.Header.Get(customerSessionHeader); secret != "" {
		mobile, err := h.svc.customerSession(r.Context(), chi.URLParam(r, "subdomain"), secret)
		if err != nil {
			response.Error(w, err)
			return
		}
		in.VerifiedMobile = mobile
	}
	out, err := h.svc.PlaceOrder(r.Context(), chi.URLParam(r, "subdomain"), in)
	reply(w, out, err)
}

func (h *Handler) track(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseInt(chi.URLParam(r, "number"), 10, 64)
	if err != nil {
		response.Error(w, apperror.New("NOT_FOUND", "سفارش یافت نشد", 404))
		return
	}
	var in struct {
		Mobile string `json:"mobile"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	if secret := r.Header.Get(customerSessionHeader); secret != "" {
		in.Mobile, err = h.svc.customerSession(r.Context(), chi.URLParam(r, "subdomain"), secret)
		if err != nil {
			response.Error(w, err)
			return
		}
	}
	out, err := h.svc.Track(r.Context(), chi.URLParam(r, "subdomain"), n, in.Mobile)
	reply(w, out, err)
}

const customerSessionHeader = "X-Rekar-Customer-Session"

func (h *Handler) createCustomerSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile string `json:"mobile"`
		Code   string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	secret, expires, err := h.svc.CreateCustomerSession(r.Context(), chi.URLParam(r, "subdomain"), in.Mobile, in.Code)
	reply(w, map[string]any{"session_token": secret, "expires_at": expires}, err)
}

func (h *Handler) customerOrders(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CustomerOrders(r.Context(), chi.URLParam(r, "subdomain"), r.Header.Get(customerSessionHeader))
	reply(w, out, err)
}

func (h *Handler) customerProfile(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CustomerProfile(r.Context(), chi.URLParam(r, "subdomain"), r.Header.Get(customerSessionHeader))
	reply(w, out, err)
}

func (h *Handler) customerReturnRequests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.CustomerReturnRequests(r.Context(), chi.URLParam(r, "subdomain"), r.Header.Get(customerSessionHeader))
	reply(w, out, err)
}

func (h *Handler) createCustomerReturnRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrderID uuid.UUID            `json:"order_id"`
		Reason  string               `json:"reason"`
		Lines   []CustomerReturnLine `json:"lines"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.CreateCustomerReturnRequest(r.Context(), chi.URLParam(r, "subdomain"), r.Header.Get(customerSessionHeader), in.OrderID, in.Reason, in.Lines)
	reply(w, out, err)
}

func (h *Handler) revokeCustomerSession(w http.ResponseWriter, r *http.Request) {
	err := h.svc.RevokeCustomerSession(r.Context(), chi.URLParam(r, "subdomain"), r.Header.Get(customerSessionHeader))
	reply(w, map[string]bool{"revoked": err == nil}, err)
}

func (h *Handler) orders(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.Orders(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("status"), limit)
	reply(w, out, err)
}

func (h *Handler) orderDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.Order(r.Context(), contextkey.TenantID(r.Context()), id)
	reply(w, out, err)
}

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.SetStatus(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in.Status)
	reply(w, out, err)
}

// SetFulfillment — اتصال فاکتور، قبض و طرف حساب (container)
func (h *Handler) SetFulfillment(sales SaleCreator, receipt ReceiptFunc, party PartyFunc) {
	h.svc.SetFulfillment(sales, receipt, party)
}

func (h *Handler) SetReturns(manager *storereturns.Manager, refund RefundFunc) {
	h.svc.SetReturns(manager, refund)
}

// markPaid — ثبت دستی پرداخت سفارش آنلاین (مثلاً کارت‌به‌کارت تأییدشده) با شماره‌ی پیگیری: فاکتور + قبض بانکی
func (h *Handler) markPaid(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Reference string `json:"reference"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	out, err := h.svc.MarkPaid(r.Context(), contextkey.TenantID(r.Context()), id, in.Reference)
	reply(w, out, err)
}

func (h *Handler) returnOrder(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		ClientRequestID uuid.UUID `json:"client_request_id"`
		Description     string    `json:"description"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.ReturnOrder(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in.ClientRequestID, in.Description)
	reply(w, out, err)
}

func (h *Handler) returnRequests(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ReturnRequests(r.Context(), contextkey.TenantID(r.Context()), r.URL.Query().Get("status"))
	reply(w, out, err)
}

func (h *Handler) reviewReturnRequest(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Approve bool   `json:"approve"`
		Note    string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.ReviewReturnRequest(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in.Approve, in.Note)
	reply(w, out, err)
}

func (h *Handler) confirmRefund(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in struct {
		Reference string `json:"reference"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	out, err := h.svc.ConfirmRefund(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), id, in.Reference)
	reply(w, out, err)
}

func (h *Handler) shipping(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.ShippingOptions(r.Context(), chi.URLParam(r, "subdomain"))
	reply(w, out, err)
}

func (h *Handler) adminProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, total, err := h.svc.AdminProducts(r.Context(), contextkey.TenantID(r.Context()), q.Get("q"), q.Get("listed"), page, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"items": items, "total": total})
}

func (h *Handler) saveListing(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	var in ListingInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	if err := h.svc.SaveListing(r.Context(), contextkey.TenantID(r.Context()), id, in); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) bulkList(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProductIDs []uuid.UUID `json:"product_ids"`
		IsListed   bool        `json:"is_listed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	n, err := h.svc.BulkList(r.Context(), contextkey.TenantID(r.Context()), in.ProductIDs, in.IsListed)
	reply(w, map[string]int{"updated": n}, err)
}

// requestOTP — ارسال کد تأیید به موبایل (برای سفارش پرداخت در محل)
func (h *Handler) requestOTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mobile string `json:"mobile"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	ttl, err := h.svc.RequestOTP(r.Context(), chi.URLParam(r, "subdomain"), in.Mobile)
	reply(w, map[string]any{"sent": err == nil, "expires_in": ttl}, err)
}

// SetOTPSender — ارسال پیامک کد تأیید (container)
func (h *Handler) SetOTPSender(o OTPSender) { h.svc.SetOTPSender(o) }
