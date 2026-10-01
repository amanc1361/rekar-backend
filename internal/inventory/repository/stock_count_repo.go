package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type stockCountRepo struct{ db *pgxpool.Pool }

func NewStockCountRepo(db *pgxpool.Pool) *stockCountRepo {
	return &stockCountRepo{db: db}
}

const countCols = `id, tenant_id, warehouse_id, count_number, count_date, status,
	COALESCE(description,''), surplus_transaction_id, shortage_transaction_id,
	created_by, completed_at, created_at, updated_at`

func (r *stockCountRepo) scanCount(row pgx.Row) (*domain.StockCount, error) {
	c := &domain.StockCount{}
	err := row.Scan(
		&c.ID, &c.TenantID, &c.WarehouseID, &c.CountNumber, &c.CountDate, &c.Status,
		&c.Description, &c.SurplusTransactionID, &c.ShortageTransactionID,
		&c.CreatedBy, &c.CompletedAt, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Create — یک جلسه‌ی انبارگردانی جدید می‌سازد و سطرهای آن را از موجودی فعلی
// انبار پر می‌کند (snapshot موجودی سیستم در لحظه‌ی شروع).
func (r *stockCountRepo) Create(ctx context.Context, in *domain.CreateStockCountInput) (*domain.StockCount, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)

	// شماره‌ی ترتیبی
	var seq int
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(COUNT(*),0)+1 FROM stock_counts WHERE tenant_id=$1`, in.TenantID,
	).Scan(&seq); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	countNumber := fmt.Sprintf("SC-%05d", seq)

	row := tx.QueryRow(ctx, `
		INSERT INTO stock_counts (tenant_id, warehouse_id, count_number, description, created_by, status)
		VALUES ($1,$2,$3,$4,$5,'counting')
		RETURNING `+countCols,
		in.TenantID, in.WarehouseID, countNumber, in.Description, in.CreatedBy,
	)
	c, err := r.scanCount(row)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در ساخت انبارگردانی")
	}

	// پر کردن سطرها از موجودی فعلی انبار
	_, err = tx.Exec(ctx, `
		INSERT INTO stock_count_lines (tenant_id, count_id, variant_id, system_quantity, unit_cost)
		SELECT $1, $2, si.variant_id, si.quantity, si.avg_cost
		FROM stock_items si
		WHERE si.tenant_id = $1 AND si.warehouse_id = $3`,
		in.TenantID, c.ID, in.WarehouseID,
	)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در ثبت سطرهای انبارگردانی")
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *stockCountRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.StockCount, error) {
	row := r.db.QueryRow(ctx, `SELECT `+countCols+` FROM stock_counts WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	c, err := r.scanCount(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("COUNT_NOT_FOUND", "انبارگردانی یافت نشد", 404)
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن انبارگردانی")
	}
	// سطرها با نام کالا
	rows, err := r.db.Query(ctx, `
		SELECT l.id, l.tenant_id, l.count_id, l.variant_id,
		       COALESCE(p.name,''), COALESCE(p.code,''), COALESCE(p.label,''),
		       l.system_quantity, l.counted_quantity, l.unit_cost, COALESCE(l.note,''),
		       l.created_at, l.updated_at
		FROM stock_count_lines l
		JOIN variant_catalog p ON p.variant_id = l.variant_id
		WHERE l.count_id=$1
		ORDER BY p.name, p.label`, id)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن سطرها")
	}
	defer rows.Close()
	for rows.Next() {
		l := &domain.StockCountLine{}
		if err := rows.Scan(
			&l.ID, &l.TenantID, &l.CountID, &l.VariantID,
			&l.ProductName, &l.ProductCode, &l.VariantLabel,
			&l.SystemQuantity, &l.CountedQuantity, &l.UnitCost, &l.Note,
			&l.CreatedAt, &l.UpdatedAt,
		); err != nil {
			return nil, apperror.Wrap(err, "DB_ERROR", "خطا در پردازش سطر")
		}
		c.Lines = append(c.Lines, l)
	}
	return c, rows.Err()
}

func (r *stockCountRepo) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockCount, error) {
	rows, err := r.db.Query(ctx, `SELECT `+countCols+` FROM stock_counts WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن انبارگردانی‌ها")
	}
	defer rows.Close()
	var out []*domain.StockCount
	for rows.Next() {
		c, err := r.scanCount(rows)
		if err != nil {
			return nil, apperror.Wrap(err, "DB_ERROR", "خطا در پردازش")
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetCountedQuantity — موجودی شمارش‌شده‌ی یک کالا را ثبت می‌کند.
func (r *stockCountRepo) SetCountedQuantity(ctx context.Context, tenantID, countID, productID uuid.UUID, qty decimal.Decimal, note string) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE stock_count_lines SET counted_quantity=$4, note=$5, updated_at=NOW()
		WHERE tenant_id=$1 AND count_id=$2 AND variant_id=$3`,
		tenantID, countID, productID, qty, note)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ثبت شمارش")
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("LINE_NOT_FOUND", "این کالا در انبارگردانی نیست", 404)
	}
	return nil
}

func (r *stockCountRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.StockCountStatus) error {
	_, err := r.db.Exec(ctx,
		`UPDATE stock_counts SET status=$3, updated_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status)
	return err
}

// LinkTransactions — شناسه‌ی پیش‌نویس‌های فزونی و کسری، پیش از قطعی‌سازی؛
// تلاش دوباره همان سندها را ادامه می‌دهد، نه سند تکراری
func (r *stockCountRepo) LinkTransactions(ctx context.Context, tenantID, id uuid.UUID, surplus, shortage *uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE stock_counts SET surplus_transaction_id = COALESCE($3, surplus_transaction_id),
	                          shortage_transaction_id = COALESCE($4, shortage_transaction_id), updated_at = NOW()
	                          WHERE id = $1 AND tenant_id = $2`, id, tenantID, surplus, shortage)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// MarkCompleted — انبارگردانی تمام شد
func (r *stockCountRepo) MarkCompleted(ctx context.Context, tenantID, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE stock_counts SET status = 'completed', completed_at = NOW(), updated_at = NOW() WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
