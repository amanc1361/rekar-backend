package container

import (
	"context"

	"github.com/google/uuid"

	paRepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	subhttp "github.com/saas-accounting/backend/internal/subscription/delivery/http"
)

// subStatusAdapter — وضعیت اشتراک ماژولی + پایان طرح فعلی هر ماژول (برای تمدید) به API اشتراک
type subStatusAdapter struct{ *paRepo.CatalogRepo }

func (a subStatusAdapter) ModuleExpiries(ctx context.Context, tenantID uuid.UUID) ([]subhttp.ModuleExpiry, error) {
	list, err := a.CatalogRepo.ModuleExpiries(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]subhttp.ModuleExpiry, 0, len(list))
	for _, m := range list {
		out = append(out, subhttp.ModuleExpiry{Code: m.Code, ExpiresAt: m.ExpiresAt, IsTrial: m.IsTrial})
	}
	return out, nil
}
