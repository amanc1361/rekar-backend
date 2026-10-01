package http

import (
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"encoding/json"
	"net/http"

	"github.com/saas-accounting/backend/internal/inventory/usecase/categories"
	"github.com/saas-accounting/backend/internal/inventory/usecase/documents"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	"github.com/saas-accounting/backend/internal/inventory/usecase/settings"
	"github.com/saas-accounting/backend/internal/inventory/usecase/stock"
	"github.com/saas-accounting/backend/internal/inventory/usecase/stockcount"
	"github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/storage"
)

type Handler struct {
	categories *categories.CRUDUseCase
	catalog    *catalog.Service
	variants   domain.VariantLookup
	warehouses *warehouses.CRUDUseCase
	documents  *documents.CRUDUseCase
	stock      *stock.UseCase
	reports    *reports.UseCase
	settings   *settings.UseCase
	stockCount *stockcount.UseCase // اختیاری — انبارگردانی
	storage    storage.Storage   // nil-safe: اگر نباشد، آپلود غیرفعال است
	images     domain.ProductImageRepository // nil-safe — SetImageRepo
	// لیست کالاها و موقعیت — SetProductList
	productList      domain.ProductListRepository
	productLocations domain.ProductLocationRepository
}

// SetStockCountUseCase — تزریق use case انبارگردانی
func (h *Handler) SetStockCountUseCase(uc *stockcount.UseCase) {
	h.stockCount = uc
}

func NewHandler(
	categories *categories.CRUDUseCase,
	catalog *catalog.Service,
	variants domain.VariantLookup,
	warehouses *warehouses.CRUDUseCase,
	documents *documents.CRUDUseCase,
	stock *stock.UseCase,
	reports *reports.UseCase,
	settings *settings.UseCase,
	storage storage.Storage,
) *Handler {
	return &Handler{
		categories: categories, catalog: catalog, variants: variants, warehouses: warehouses,
		documents: documents, stock: stock, reports: reports, settings: settings,
		storage: storage,
	}
}

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}
