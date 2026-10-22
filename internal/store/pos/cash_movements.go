package pos

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CashMovementShift struct {
	ID            uuid.UUID `json:"id"`
	RegisterID    uuid.UUID `json:"register_id"`
	RegisterName  string    `json:"register_name"`
	CashAccountID uuid.UUID `json:"cash_account_id"`
	OpenedAt      time.Time `json:"opened_at"`
	MovementDate  string    `json:"movement_date"`
}

// The endpoint is also an explicit capability check for frontend rollouts.
func (s *Service) CashMovementShifts(ctx context.Context, tenantID, userID uuid.UUID, manage bool) ([]CashMovementShift, error) {
	rows, err := s.db.Query(ctx, `SELECT s.id,r.id,r.name,r.cash_account_id,s.opened_at
	 FROM register_shifts s JOIN cash_registers r ON r.id=s.register_id AND r.tenant_id=s.tenant_id
	 JOIN cash_accounts a ON a.id=r.cash_account_id AND a.tenant_id=r.tenant_id AND a.is_active
	 WHERE s.tenant_id=$1 AND s.status='open' AND ($3 OR s.user_id=$2) ORDER BY r.name`, tenantID, userID, manage)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []CashMovementShift{}
	today := time.Now().In(s.tz).Format("2006-01-02")
	for rows.Next() {
		var item CashMovementShift
		if err := rows.Scan(&item.ID, &item.RegisterID, &item.RegisterName, &item.CashAccountID, &item.OpenedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, item)
		out[len(out)-1].MovementDate = today
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}
