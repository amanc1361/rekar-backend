package container

import (
	"context"
	"github.com/google/uuid"
	sfdomain "github.com/saas-accounting/backend/internal/storefront/domain"
)

// ════════════════════════════════════════════════════════════════════
// SalesIntegration adapter (POS → sales module)

type shopNameResolver struct {
	settings sfdomain.StorefrontSettingsRepository
}

func (s *shopNameResolver) ShopName(ctx context.Context, tenantID uuid.UUID) string {
	st, err := s.settings.GetByTenant(ctx, tenantID)
	if err != nil || st == nil {
		return ""
	}
	return st.DisplayName
}
