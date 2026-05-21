package http

import (
	"encoding/json"
	"net/http"

	"github.com/saas-accounting/backend/internal/inventory/usecase/categories"
	"github.com/saas-accounting/backend/internal/inventory/usecase/documents"
	"github.com/saas-accounting/backend/internal/inventory/usecase/products"
	"github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	"github.com/saas-accounting/backend/internal/inventory/usecase/settings"
	"github.com/saas-accounting/backend/internal/inventory/usecase/stock"
	"github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Handler struct {
	categories *categories.CRUDUseCase
	products   *products.CRUDUseCase
	warehouses *warehouses.CRUDUseCase
	documents  *documents.CRUDUseCase
	stock      *stock.UseCase
	reports    *reports.UseCase
	settings   *settings.UseCase
}

func NewHandler(
	categories *categories.CRUDUseCase,
	products *products.CRUDUseCase,
	warehouses *warehouses.CRUDUseCase,
	documents *documents.CRUDUseCase,
	stock *stock.UseCase,
	reports *reports.UseCase,
	settings *settings.UseCase,
) *Handler {
	return &Handler{
		categories: categories, products: products, warehouses: warehouses,
		documents: documents, stock: stock, reports: reports, settings: settings,
	}
}

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}
