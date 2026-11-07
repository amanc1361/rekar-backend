package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

type stageRepo struct{ db *pgxpool.Pool }

func NewStageRepo(db *pgxpool.Pool) domain.OrderStageRepository { return &stageRepo{db: db} }

const stageCols = `id, tenant_id, name, color, sort_order, is_final, notify_sms, sms_text, is_active, created_at, updated_at`

func scanStage(row interface{ Scan(dest ...any) error }) (*domain.OrderStage, error) {
	s := &domain.OrderStage{}
	if err := row.Scan(&s.ID, &s.TenantID, &s.Name, &s.Color, &s.SortOrder, &s.IsFinal, &s.NotifySMS, &s.SMSText, &s.IsActive, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return s, nil
}

func (r *stageRepo) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.OrderStage, error) {
	q := `SELECT ` + stageCols + ` FROM order_stages WHERE tenant_id=$1`
	if activeOnly {
		q += ` AND is_active=TRUE`
	}
	rows, err := r.db.Query(ctx, q+` ORDER BY sort_order, created_at`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.OrderStage{}
	for rows.Next() {
		s, err := scanStage(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *stageRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.OrderStage, error) {
	s, err := scanStage(r.db.QueryRow(ctx, `SELECT `+stageCols+` FROM order_stages WHERE tenant_id=$1 AND id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrNotFound
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

// Replace — upsert بر اساس نام (ترتیب = ایندکس)؛ مراحلی که در لیست نیستند غیرفعال می‌شوند
// (حذف نمی‌شوند تا تاریخچه و ارجاع سفارش‌ها سالم بماند).
func (r *stageRepo) Replace(ctx context.Context, tenantID uuid.UUID, in []domain.OrderStageInput) ([]*domain.OrderStage, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE order_stages SET is_active=FALSE, updated_at=NOW() WHERE tenant_id=$1`, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for i, s := range in {
		if s.Name == "" {
			continue
		}
		color := s.Color
		if color == "" {
			color = "gray"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_stages (tenant_id, name, color, sort_order, is_final, notify_sms, sms_text, is_active)
			VALUES ($1,$2,$3,$4,$5,$6,$7,TRUE)
			ON CONFLICT DO NOTHING`, tenantID, s.Name, color, i, s.IsFinal, s.NotifySMS, s.SMSText); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		// اگر قبلاً با همین نام بود، به‌روز کن
		if _, err := tx.Exec(ctx, `
			UPDATE order_stages SET color=$3, sort_order=$4, is_final=$5, notify_sms=$6, sms_text=$7, is_active=TRUE, updated_at=NOW()
			WHERE tenant_id=$1 AND name=$2`, tenantID, s.Name, color, i, s.IsFinal, s.NotifySMS, s.SMSText); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	// حذف تکراری‌های احتمالی (نام یکسان — نگه‌داشتن قدیمی‌ترین)
	if _, err := tx.Exec(ctx, `
		DELETE FROM order_stages a USING order_stages b
		WHERE a.tenant_id=$1 AND b.tenant_id=$1 AND a.name=b.name AND a.created_at > b.created_at`, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.List(ctx, tenantID, false)
}

func (r *stageRepo) SetRefStage(ctx context.Context, tenantID uuid.UUID, ref domain.StageRefType, refID uuid.UUID, stageID *uuid.UUID) error {
	table := "shop_orders"
	switch ref {
	case domain.StageRefShopOrder:
	case domain.StageRefSalesDocument:
		table = "sales_documents"
	default:
		return apperror.New("INVALID_STAGE_REF", "نوع مرجع مرحله نامعتبر است", 400)
	}
	_, err := r.db.Exec(ctx, `UPDATE `+table+` SET stage_id=$1 WHERE tenant_id=$2 AND id=$3`, stageID, tenantID, refID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *stageRepo) AddHistory(ctx context.Context, e *domain.StageHistoryEntry) error {
	_, err := r.db.Exec(ctx, `INSERT INTO order_stage_history (tenant_id, ref_type, ref_id, stage_id, stage_name, note, sms_sent, changed_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, e.TenantID, string(e.RefType), e.RefID, e.StageID, e.StageName, e.Note, e.SMSSent, e.ChangedBy)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *stageRepo) History(ctx context.Context, tenantID uuid.UUID, ref domain.StageRefType, refID uuid.UUID) ([]*domain.StageHistoryEntry, error) {
	rows, err := r.db.Query(ctx, `SELECT id, tenant_id, ref_type, ref_id, stage_id, stage_name, note, sms_sent, changed_by, changed_at
		FROM order_stage_history WHERE tenant_id=$1 AND ref_type=$2 AND ref_id=$3 ORDER BY changed_at DESC`, tenantID, string(ref), refID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.StageHistoryEntry{}
	for rows.Next() {
		e := &domain.StageHistoryEntry{}
		var rt string
		if err := rows.Scan(&e.ID, &e.TenantID, &rt, &e.RefID, &e.StageID, &e.StageName, &e.Note, &e.SMSSent, &e.ChangedBy, &e.ChangedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		e.RefType = domain.StageRefType(rt)
		out = append(out, e)
	}
	return out, nil
}

func (r *stageRepo) RefContact(ctx context.Context, tenantID uuid.UUID, ref domain.StageRefType, refID uuid.UUID) (string, string, string, error) {
	var phone, number, name string
	var err error
	if ref == domain.StageRefShopOrder {
		err = r.db.QueryRow(ctx, `SELECT COALESCE(mobile,''), order_number::text, COALESCE(customer_name,'')
			FROM shop_orders WHERE tenant_id=$1 AND id=$2`, tenantID, refID).Scan(&phone, &number, &name)
	} else {
		err = r.db.QueryRow(ctx, `SELECT COALESCE(c.phone,''), d.document_number::text, COALESCE(c.name,'')
			FROM sales_documents d LEFT JOIN customers c ON c.id = d.customer_id
			WHERE d.tenant_id=$1 AND d.id=$2`, tenantID, refID).Scan(&phone, &number, &name)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", "", apperror.ErrNotFound
		}
		return "", "", "", apperror.ErrInternal.Wrap(err)
	}
	return phone, number, name, nil
}

func (r *stageRepo) CountByStage(ctx context.Context, tenantID uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT stage_id, COUNT(*) FROM (
			SELECT stage_id FROM shop_orders WHERE tenant_id=$1 AND stage_id IS NOT NULL AND status NOT IN ('cancelled','expired','delivered')
			UNION ALL
			SELECT stage_id FROM sales_documents WHERE tenant_id=$1 AND stage_id IS NOT NULL AND status <> 'voided'
		) x GROUP BY stage_id`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out[id] = n
	}
	return out, nil
}
