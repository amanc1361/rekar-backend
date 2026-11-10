// Package moadian — زیرماژول «سامانه مودیان مالیاتی» در ماژول «سامانه مالیاتی»:
// صف صورتحساب‌ها، اعتبارسنجی، ارسال گروهی به دست کاربر، استعلام و تنظیمات اتصال.
package moadian

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
)

// lockedStatuses — صورتحساب به سامانه‌ی رسمی رفته یا در حال رفتن است
const lockedStatuses = `('sending', 'submitted', 'accepted')`

// Registry — پیاده‌سازی contract.Registry روی جدول tax_submissions
type Registry struct{}

func NewRegistry() *Registry { return &Registry{} }

var _ contract.Registry = (*Registry)(nil)

func (Registry) Register(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, c *contract.Candidate) error {
	doc, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO tax_submissions (tenant_id, source_type, source_id, source_number, source_date, party_name, total_amount, tax_amount, document, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'ready')
		ON CONFLICT (tenant_id, source_type, source_id) DO UPDATE
		   SET source_number = EXCLUDED.source_number, source_date = EXCLUDED.source_date, party_name = EXCLUDED.party_name,
		       total_amount = EXCLUDED.total_amount, tax_amount = EXCLUDED.tax_amount, document = EXCLUDED.document,
		       status='ready',official_reference=NULL,official_uid=NULL,official_tax_id=NULL,official_status=NULL,submitted_at=NULL,last_inquiry_at=NULL,
		       official_errors='[]'::jsonb,official_warnings='[]'::jsonb,official_received_at=NULL,workbench_data='{}'::jsonb,
		       last_response_code=NULL,last_response_message=NULL,updated_at=NOW()
		 WHERE tax_submissions.status NOT IN `+lockedStatuses,
		tenantID, c.SourceType, c.SourceID, c.SourceNumber, c.SourceDate, c.Party.Name, c.Final, c.VAT, doc)
	return err
}

func (Registry) Withdraw(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, t contract.SourceType, sourceID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE tax_submissions SET status = 'withdrawn', updated_at = NOW()
	                        WHERE tenant_id = $1 AND source_type = $2 AND source_id = $3 AND status NOT IN `+lockedStatuses,
		tenantID, t, sourceID)
	return err
}

func (Registry) Locked(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, t contract.SourceType, sourceID uuid.UUID) (bool, error) {
	var locked bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tax_submissions WHERE tenant_id = $1 AND source_type = $2 AND source_id = $3 AND status IN `+lockedStatuses+`)`,
		tenantID, t, sourceID).Scan(&locked)
	return locked, err
}
