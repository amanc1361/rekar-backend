package adapter

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/storefront/usecase/cashier"
	"github.com/saas-accounting/backend/pkg/jwt"
)

// ─── JWTGenerator Adapter for Cashier ──────────────────────────────

type CashierJWTAdapter struct {
	jwt *jwt.Service
}

func NewCashierJWTAdapter(j *jwt.Service) cashier.JWTGenerator {
	return &CashierJWTAdapter{jwt: j}
}

func (a *CashierJWTAdapter) GenerateCashierToken(
	cashierID, tenantID uuid.UUID, ttl time.Duration,
) (string, error) {
	return a.jwt.GenerateCashierToken(cashierID, tenantID, ttl)
}
