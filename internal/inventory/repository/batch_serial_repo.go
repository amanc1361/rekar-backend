package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── Batch repo ────────────────────────────────────────────────────

type batchRepo struct{ db *pgxpool.Pool }

func NewBatchRepo(db *pgxpool.Pool) domain.BatchRepository {
	return &batchRepo{db: db}
}

func (r *batchRepo) scan(row pgx.Row) (*domain.Batch, error) {
	b := &domain.Batch{}
	err := row.Scan(
		&b.ID, &b.TenantID, &b.ProductID, &b.WarehouseID, &b.BatchNumber,
		&b.ManufactureDate, &b.ExpiryDate, &b.Quantity, &b.UnitCost,
		&b.IsActive, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return b, nil
}

const batchCols = `id, tenant_id, product_id, warehouse_id, batch_number,
	manufacture_date, expiry_date, quantity, unit_cost, is_active, created_at, updated_at`

func (r *batchRepo) Create(ctx context.Context, in *domain.CreateBatchInput) (*domain.Batch, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO inventory_batches
			(tenant_id, product_id, warehouse_id, batch_number, manufacture_date, expiry_date, quantity, unit_cost)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING `+batchCols,
		in.TenantID, in.ProductID, in.WarehouseID, in.BatchNumber,
		in.ManufactureDate, in.ExpiryDate, in.Quantity, in.UnitCost,
	)
	b, err := r.scan(row)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در ساخت بچ")
	}
	return b, nil
}

func (r *batchRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Batch, error) {
	row := r.db.QueryRow(ctx, `SELECT `+batchCols+` FROM inventory_batches WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	b, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BATCH_NOT_FOUND", "بچ یافت نشد", 404)
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن بچ")
	}
	return b, nil
}

func (r *batchRepo) FindOrCreate(ctx context.Context, in *domain.CreateBatchInput) (*domain.Batch, error) {
	row := r.db.QueryRow(ctx, `SELECT `+batchCols+`
		FROM inventory_batches
		WHERE tenant_id=$1 AND product_id=$2 AND warehouse_id=$3 AND batch_number=$4`,
		in.TenantID, in.ProductID, in.WarehouseID, in.BatchNumber)
	b, err := r.scan(row)
	if err == nil {
		return b, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در جستجوی بچ")
	}
	return r.Create(ctx, in)
}

func (r *batchRepo) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID) ([]*domain.Batch, error) {
	q := `SELECT ` + batchCols + ` FROM inventory_batches WHERE tenant_id=$1 AND product_id=$2 AND is_active=TRUE`
	args := []any{tenantID, productID}
	if warehouseID != nil {
		q += ` AND warehouse_id=$3`
		args = append(args, *warehouseID)
	}
	q += ` ORDER BY expiry_date NULLS LAST, created_at`
	return r.queryList(ctx, q, args...)
}

func (r *batchRepo) AdjustQuantity(ctx context.Context, tenantID, batchID uuid.UUID, delta decimal.Decimal) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE inventory_batches SET quantity = quantity + $3, updated_at = NOW()
		WHERE tenant_id=$1 AND id=$2`, tenantID, batchID, delta)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در به‌روزرسانی موجودی بچ")
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("BATCH_NOT_FOUND", "بچ یافت نشد", 404)
	}
	return nil
}

func (r *batchRepo) ListExpiring(ctx context.Context, tenantID uuid.UUID, withinDays int) ([]*domain.Batch, error) {
	q := `SELECT ` + batchCols + `
		FROM inventory_batches
		WHERE tenant_id=$1 AND is_active=TRUE AND quantity > 0
		  AND expiry_date IS NOT NULL
		  AND expiry_date <= CURRENT_DATE + make_interval(days => $2)
		ORDER BY expiry_date`
	return r.queryList(ctx, q, tenantID, withinDays)
}

func (r *batchRepo) queryList(ctx context.Context, q string, args ...any) ([]*domain.Batch, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن بچ‌ها")
	}
	defer rows.Close()
	var out []*domain.Batch
	for rows.Next() {
		b, err := r.scan(rows)
		if err != nil {
			return nil, apperror.Wrap(err, "DB_ERROR", "خطا در پردازش بچ")
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ── Serial repo ───────────────────────────────────────────────────

type serialRepo struct{ db *pgxpool.Pool }

func NewSerialRepo(db *pgxpool.Pool) domain.SerialRepository {
	return &serialRepo{db: db}
}

const serialCols = `id, tenant_id, product_id, warehouse_id, serial_number, status,
	batch_id, unit_cost, received_at, sold_at, note, created_at, updated_at`

func (r *serialRepo) scan(row pgx.Row) (*domain.Serial, error) {
	s := &domain.Serial{}
	err := row.Scan(
		&s.ID, &s.TenantID, &s.ProductID, &s.WarehouseID, &s.SerialNumber, &s.Status,
		&s.BatchID, &s.UnitCost, &s.ReceivedAt, &s.SoldAt, &s.Note, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *serialRepo) Create(ctx context.Context, in *domain.CreateSerialInput) (*domain.Serial, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO inventory_serials
			(tenant_id, product_id, warehouse_id, serial_number, batch_id, unit_cost, note)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING `+serialCols,
		in.TenantID, in.ProductID, in.WarehouseID, in.SerialNumber, in.BatchID, in.UnitCost, in.Note,
	)
	s, err := r.scan(row)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در ثبت سریال (ممکن است تکراری باشد)")
	}
	return s, nil
}

func (r *serialRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Serial, error) {
	row := r.db.QueryRow(ctx, `SELECT `+serialCols+` FROM inventory_serials WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	s, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SERIAL_NOT_FOUND", "سریال یافت نشد", 404)
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن سریال")
	}
	return s, nil
}

func (r *serialRepo) GetByNumber(ctx context.Context, tenantID, productID uuid.UUID, serialNumber string) (*domain.Serial, error) {
	row := r.db.QueryRow(ctx, `SELECT `+serialCols+`
		FROM inventory_serials WHERE tenant_id=$1 AND product_id=$2 AND serial_number=$3`,
		tenantID, productID, serialNumber)
	s, err := r.scan(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SERIAL_NOT_FOUND", "سریال یافت نشد", 404)
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن سریال")
	}
	return s, nil
}

func (r *serialRepo) List(ctx context.Context, tenantID, productID uuid.UUID, status *domain.SerialStatus) ([]*domain.Serial, error) {
	q := `SELECT ` + serialCols + ` FROM inventory_serials WHERE tenant_id=$1 AND product_id=$2`
	args := []any{tenantID, productID}
	if status != nil {
		q += ` AND status=$3`
		args = append(args, *status)
	}
	q += ` ORDER BY created_at DESC`
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن سریال‌ها")
	}
	defer rows.Close()
	var out []*domain.Serial
	for rows.Next() {
		s, err := r.scan(rows)
		if err != nil {
			return nil, apperror.Wrap(err, "DB_ERROR", "خطا در پردازش سریال")
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *serialRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.SerialStatus, warehouseID *uuid.UUID) error {
	soldAt := "sold_at"
	if status == domain.SerialSold {
		soldAt = "NOW()"
	} else {
		soldAt = "sold_at"
	}
	cmd, err := r.db.Exec(ctx, `
		UPDATE inventory_serials
		SET status=$3, warehouse_id=$4, sold_at=`+soldAt+`, updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status, warehouseID)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در به‌روزرسانی سریال")
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("SERIAL_NOT_FOUND", "سریال یافت نشد", 404)
	}
	return nil
}
