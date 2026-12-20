package party

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ContractorNameInTx validates an existing commercial party without duplicating it.
func ContractorNameInTx(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `SELECT name FROM parties WHERE tenant_id=$1 AND id=$2 AND is_active AND party_type='buyer_seller'`, tenant, id).Scan(&name)
	return name, err
}
