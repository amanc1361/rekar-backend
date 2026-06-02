package http

import (
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func RegisterRoutes(r chi.Router, h *Handler) {
	// Devices
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/devices", h.ListDevices)
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/devices/{id}", h.GetDevice)
	r.With(middleware.RequirePermission("treasury:pos:device:manage")).Post("/treasury/pos/devices", h.CreateDevice)
	r.With(middleware.RequirePermission("treasury:pos:device:manage")).Put("/treasury/pos/devices/{id}", h.UpdateDevice)
	r.With(middleware.RequirePermission("treasury:pos:device:manage")).Delete("/treasury/pos/devices/{id}", h.DeleteDevice)

	// Transactions
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/transactions", h.ListTransactions)
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/transactions/{id}", h.GetTransaction)
	r.With(middleware.RequirePermission("treasury:pos:tx:manage")).Post("/treasury/pos/transactions", h.CreateTransaction)
	r.With(middleware.RequirePermission("treasury:pos:tx:manage")).Put("/treasury/pos/transactions/{id}", h.UpdateTransaction)
	r.With(middleware.RequirePermission("treasury:pos:tx:delete")).Delete("/treasury/pos/transactions/{id}", h.DeleteTransaction)
	r.With(middleware.RequirePermission("treasury:pos:tx:manage")).Post("/treasury/pos/transactions/{id}/reverse", h.ReverseTransaction)
	r.With(middleware.RequirePermission("treasury:pos:tx:manage")).Post("/treasury/pos/transactions/import", h.ImportTransactions)

	// Settlements
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/settlements", h.ListSettlements)
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/settlements/{id}", h.GetSettlement)
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/settlements/{id}/items", h.ListSettlementItems)
	r.With(middleware.RequirePermission("treasury:pos:settle")).Post("/treasury/pos/settlements", h.CreateSettlement)
	r.With(middleware.RequirePermission("treasury:pos:settle")).Delete("/treasury/pos/settlements/{id}", h.DeleteSettlement)

	// Settings
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/settings", h.GetSettings)
	r.With(middleware.RequirePermission("treasury:pos:device:manage")).Put("/treasury/pos/settings", h.UpdateSettings)

	// Stats
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/stats", h.GetStats)
	r.With(middleware.RequirePermission("treasury:pos:read")).Get("/treasury/pos/daily-summary", h.GetDailySummary)
}
