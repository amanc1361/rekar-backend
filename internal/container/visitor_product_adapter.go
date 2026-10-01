package container

import (
	"context"

	"github.com/google/uuid"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	visitorportalhttp "github.com/saas-accounting/backend/internal/visitor_portal/delivery/http"
)

// visitorProductAdapter — اقلام کاتالوگ برای پورتال ویزیتور، بر اساس گونه
// (همان شناسه‌ای که ماژول‌های فروش پس از بازنویسی نگه می‌دارند).
// نیازمند migration آینده: نرخ مالیات (پروفایل) و تصویر هنوز پر نمی‌شوند.
type visitorProductAdapter struct {
	catalog invdomain.CatalogRepository
	lookup  invdomain.VariantLookup
}

var _ visitorportalhttp.ProductReader = (*visitorProductAdapter)(nil)

func (a *visitorProductAdapter) List(
	ctx context.Context, tenantID uuid.UUID, opts visitorportalhttp.ProductListOptions,
) ([]visitorportalhttp.ProductDTO, error) {
	list, err := a.catalog.SearchVariants(ctx, tenantID, opts.Search, opts.Limit)
	if err != nil {
		return nil, err
	}
	out := make([]visitorportalhttp.ProductDTO, 0, len(list))
	for _, v := range list {
		out = append(out, toProductDTO(v))
	}
	return out, nil
}

func (a *visitorProductAdapter) Get(ctx context.Context, tenantID, id uuid.UUID) (*visitorportalhttp.ProductDTO, error) {
	v, err := a.lookup.GetVariant(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	d := toProductDTO(v)
	return &d, nil
}

func toProductDTO(v *invdomain.VariantInfo) visitorportalhttp.ProductDTO {
	return visitorportalhttp.ProductDTO{ID: v.VariantID, Code: v.Code, Name: v.DisplayName, BaseUnit: v.BaseUnit, IsActive: v.IsActive}
}
