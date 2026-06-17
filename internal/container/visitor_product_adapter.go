package container

import (
	"context"

	"github.com/google/uuid"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	invproducts "github.com/saas-accounting/backend/internal/inventory/usecase/products"
	visitorportalhttp "github.com/saas-accounting/backend/internal/visitor_portal/delivery/http"
)

// visitorProductAdapter — pivot inventory products به ProductReader visitor_portal
type visitorProductAdapter struct {
	productsUC *invproducts.CRUDUseCase
}

var _ visitorportalhttp.ProductReader = (*visitorProductAdapter)(nil)

func (a *visitorProductAdapter) List(
	ctx context.Context, tenantID uuid.UUID, opts visitorportalhttp.ProductListOptions,
) ([]visitorportalhttp.ProductDTO, error) {
	list, _, err := a.productsUC.List(ctx, tenantID, invdomain.ListProductOptions{
		Search:     opts.Search,
		ActiveOnly: opts.ActiveOnly,
	})
	if err != nil {
		return nil, err
	}
	// limit clientside (در آینده می‌توان به repo اضافه کرد)
	if opts.Limit > 0 && len(list) > opts.Limit {
		list = list[:opts.Limit]
	}
	result := make([]visitorportalhttp.ProductDTO, 0, len(list))
	for _, p := range list {
		result = append(result, toProductDTO(p))
	}
	return result, nil
}

func (a *visitorProductAdapter) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*visitorportalhttp.ProductDTO, error) {
	p, err := a.productsUC.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	dto := toProductDTO(p)
	return &dto, nil
}

func toProductDTO(p *invdomain.Product) visitorportalhttp.ProductDTO {
	return visitorportalhttp.ProductDTO{
		ID:         p.ID,
		Code:       p.Code,
		Name:       p.Name,
		BaseUnit:   p.BaseUnit,
		TaxRate:    p.TaxRate.String(),
		ImageURL:   p.ImageURL,
		CategoryID: p.CategoryID,
		IsActive:   p.IsActive,
	}
}
