package http

import (
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes — همه‌ی routes زیر `/v1/visitor/portal/...`
// نیاز به VisitorMW دارد (در router اصلی اعمال می‌شود)
func RegisterRoutes(r chi.Router, h *Handler) {
	r.Route("/v1/visitor/portal", func(r chi.Router) {
		// Customers
		r.Get("/customers", h.ListCustomers)
		r.Post("/customers", h.CreateCustomer)
		r.Get("/customers/{id}", h.GetCustomer)
		r.Put("/customers/{id}/location", h.UpdateCustomerLocation)

		// Sales documents (quote + invoice)
		r.Post("/documents", h.CreateDocument)
		r.Get("/documents", h.ListMyDocuments)
		r.Get("/documents/{id}", h.GetMyDocument)
		r.Put("/documents/{id}/signature", h.SetDocumentSignature)

		// Products (read-only - Phase 4.2)
		r.Get("/products", h.ListProducts)
		r.Get("/products/{id}", h.GetProduct)

		// Visits (Phase 4.3: GPS tracking)
		r.Post("/visits", h.CreateVisit)
		r.Get("/visits", h.ListMyVisits)
	})
}
