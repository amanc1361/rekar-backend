package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type movementRepo struct{ db *pgxpool.Pool }

func NewMovementRepo(db *pgxpool.Pool) domain.MovementRepository {
	return &movementRepo{db: db}
}

func (r *movementRepo) Create(ctx context.Context, m *domain.StockMovement) error {
	err := r.db.QueryRow(ctx, `
		INSERT INTO stock_movements
		  (tenant_id, document_id, document_line_id, movement_type, movement_date,
		   variant_id, warehouse_id, quantity, unit_cost, total_cost,
		   balance_after_qty, balance_after_value, avg_cost_after)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id`,
		m.TenantID, m.DocumentID, m.DocumentLineID, m.MovementType, m.MovementDate,
		m.VariantID, m.WarehouseID, m.Quantity, m.UnitCost, m.TotalCost,
		m.BalanceAfterQty, m.BalanceAfterValue, m.AvgCostAfter,
	).Scan(&m.ID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *movementRepo) ListByDocument(ctx context.Context, documentID uuid.UUID) ([]*domain.StockMovement, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, document_id, document_line_id, movement_type, movement_date,
		       variant_id, warehouse_id, quantity, unit_cost, total_cost,
		       balance_after_qty, balance_after_value, avg_cost_after, created_at
		FROM stock_movements WHERE document_id = $1 ORDER BY created_at`,
		documentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	return scanMovements(rows)
}

func (r *movementRepo) Kardex(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID, from, to *time.Time) ([]*domain.StockMovement, error) {
	query := `
		SELECT id, tenant_id, document_id, document_line_id, movement_type, movement_date,
		       variant_id, warehouse_id, quantity, unit_cost, total_cost,
		       balance_after_qty, balance_after_value, avg_cost_after, created_at
		FROM stock_movements
		WHERE tenant_id = $1 AND variant_id = $2`
	args := []any{tenantID, productID}
	i := 3
	if warehouseID != nil {
		query += fmt.Sprintf(" AND warehouse_id = $%d", i)
		args = append(args, *warehouseID)
		i++
	}
	if from != nil {
		query += fmt.Sprintf(" AND movement_date >= $%d", i)
		args = append(args, *from)
		i++
	}
	if to != nil {
		query += fmt.Sprintf(" AND movement_date <= $%d", i)
		args = append(args, *to)
		i++
	}
	query += " ORDER BY movement_date, created_at"
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	return scanMovements(rows)
}

func (r *movementRepo) DeleteByDocument(ctx context.Context, documentID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM stock_movements WHERE document_id = $1`, documentID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// helper
type rowsScanner interface {
	Next() bool
	Scan(dest ...any) error
}

// UpdateBalance — به‌روزرسانی snapshot روی یک movement
func (r *movementRepo) UpdateBalance(
	ctx context.Context, movementID uuid.UUID,
	qty, value, avgCost decimal.Decimal,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE stock_movements
		SET balance_after_qty = $1, balance_after_value = $2, avg_cost_after = $3
		WHERE id = $4`,
		qty, value, avgCost, movementID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func scanMovements(rows rowsScanner) ([]*domain.StockMovement, error) {
	result := []*domain.StockMovement{}
	for rows.Next() {
		m := &domain.StockMovement{}
		err := rows.Scan(&m.ID, &m.TenantID, &m.DocumentID, &m.DocumentLineID, &m.MovementType,
			&m.MovementDate, &m.VariantID, &m.WarehouseID, &m.Quantity, &m.UnitCost, &m.TotalCost,
			&m.BalanceAfterQty, &m.BalanceAfterValue, &m.AvgCostAfter, &m.CreatedAt)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, m)
	}
	return result, nil
}

// LastPurchasePrice — آخرین قیمت واحد ورودی برای یک کالا.
// فقط ورودی‌های واقعی (in / opening) با قیمت مثبت در نظر گرفته می‌شوند؛
// transfer_in نادیده گرفته می‌شود چون قیمت داخلی است نه قیمت خرید.
func (r *movementRepo) LastPurchasePrice(
	ctx context.Context,
	tenantID, productID uuid.UUID,
) (decimal.Decimal, *time.Time, bool, error) {
	row := r.db.QueryRow(ctx, `
		SELECT unit_cost, movement_date
		FROM stock_movements
		WHERE tenant_id = $1
		  AND variant_id = $2
		  AND movement_type IN ('in', 'opening')
		  AND unit_cost > 0
		ORDER BY movement_date DESC, created_at DESC
		LIMIT 1`,
		tenantID, productID)

	var cost decimal.Decimal
	var movDate time.Time
	if err := row.Scan(&cost, &movDate); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return decimal.Zero, nil, false, nil
		}
		return decimal.Zero, nil, false, apperror.ErrInternal.Wrap(err)
	}
	return cost, &movDate, true, nil
}

// GoodsMovementReport — گزارش گردش کالا.
// برای هر کالا: موجودی ابتدای دوره (قبل از from)، مجموع ورود و خروج در بازه،
// و موجودی پایان دوره — هم تعدادی و هم ریالی.
//
// قرارداد علامت‌ها در stock_movements:
//   quantity: ورود مثبت، خروج منفی
//   total_cost: همیشه مثبت (مقدار مطلق) → برای تفکیک ورود/خروج از movement_type استفاده می‌شود.
func (r *movementRepo) GoodsMovementReport(
	ctx context.Context,
	tenantID uuid.UUID,
	filter domain.GoodsMovementFilter,
) ([]*domain.GoodsMovementRow, error) {
	// شرط‌های مشترک warehouse و product برای استفاده در هر دو بخش (opening و in-range)
	args := []any{tenantID}
	i := 2

	whCond := ""
	if len(filter.WarehouseIDs) > 0 {
		whCond = fmt.Sprintf(" AND m.warehouse_id = ANY($%d)", i)
		args = append(args, filter.WarehouseIDs)
		i++
	}

	prodCond := ""
	if len(filter.ProductIDs) > 0 { // فیلتر کالا ← همه‌ی گونه‌هایش
		prodCond = fmt.Sprintf(" AND m.variant_id IN (SELECT id FROM product_variants WHERE product_id = ANY($%d))", i)
		args = append(args, filter.ProductIDs)
		i++
	}

	// from/to — placeholderها بعد از warehouse/product
	fromIdx, toIdx := 0, 0
	if filter.From != nil {
		fromIdx = i
		args = append(args, *filter.From)
		i++
	}
	if filter.To != nil {
		toIdx = i
		args = append(args, *filter.To)
		i++
	}

	// بدون تاریخ شروع، همه‌ی حرکات «در بازه»اند و مانده‌ی اول دوره صفر است.
	// (پیش‌تر در این حالت opening هم همه‌ی حرکات را می‌گرفت و همه‌چیز دو بار
	// شمرده می‌شد: مانده‌ی پایان = دو برابر مقدار واقعی.)
	openingDateCond := " AND FALSE"
	if fromIdx > 0 {
		openingDateCond = fmt.Sprintf(" AND m.movement_date < $%d", fromIdx)
	}
	rangeFromCond := ""
	if fromIdx > 0 {
		rangeFromCond = fmt.Sprintf(" AND m.movement_date >= $%d", fromIdx)
	}
	rangeToCond := ""
	if toIdx > 0 {
		rangeToCond = fmt.Sprintf(" AND m.movement_date <= $%d", toIdx)
	}

	inTypes := "('in','opening','transfer_in','adjustment_in')"
	outTypes := "('out','transfer_out','adjustment_out')"

	query := fmt.Sprintf(`
		WITH opening AS (
			SELECT m.variant_id,
			       COALESCE(SUM(m.quantity), 0)   AS qty,
			       COALESCE(SUM(CASE WHEN m.movement_type IN %[1]s THEN m.total_cost
			                         ELSE -m.total_cost END), 0) AS val
			FROM stock_movements m
			WHERE m.tenant_id = $1%[3]s%[4]s%[5]s
			GROUP BY m.variant_id
		),
		inrange AS (
			SELECT m.variant_id,
			       COALESCE(SUM(CASE WHEN m.movement_type IN %[1]s THEN m.quantity ELSE 0 END), 0)    AS in_qty,
			       COALESCE(SUM(CASE WHEN m.movement_type IN %[1]s THEN m.total_cost ELSE 0 END), 0)  AS in_val,
			       COALESCE(SUM(CASE WHEN m.movement_type IN %[2]s THEN -m.quantity ELSE 0 END), 0)   AS out_qty,
			       COALESCE(SUM(CASE WHEN m.movement_type IN %[2]s THEN m.total_cost ELSE 0 END), 0)  AS out_val
			FROM stock_movements m
			WHERE m.tenant_id = $1%[3]s%[4]s%[6]s%[7]s
			GROUP BY m.variant_id
		),
		prods AS (
			SELECT DISTINCT variant_id FROM (
				SELECT variant_id FROM opening
				UNION SELECT variant_id FROM inrange
			) u
		)
		SELECT p.variant_id, p.code, p.name, p.label, p.base_unit,
		       COALESCE(o.qty, 0), COALESCE(o.val, 0),
		       COALESCE(ir.in_qty, 0), COALESCE(ir.in_val, 0),
		       COALESCE(ir.out_qty, 0), COALESCE(ir.out_val, 0)
		FROM prods pr
		JOIN variant_catalog p ON p.variant_id = pr.variant_id
		LEFT JOIN opening o ON o.variant_id = pr.variant_id
		LEFT JOIN inrange ir ON ir.variant_id = pr.variant_id
		ORDER BY p.code, p.label`,
		inTypes, outTypes, whCond, prodCond, openingDateCond, rangeFromCond, rangeToCond)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	var result []*domain.GoodsMovementRow
	for rows.Next() {
		row := &domain.GoodsMovementRow{}
		if err := rows.Scan(
			&row.VariantID, &row.ProductCode, &row.ProductName, &row.VariantLabel, &row.BaseUnit,
			&row.OpeningQty, &row.OpeningValue,
			&row.InQty, &row.InValue,
			&row.OutQty, &row.OutValue,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		row.ClosingQty = row.OpeningQty.Add(row.InQty).Sub(row.OutQty)
		row.ClosingValue = row.OpeningValue.Add(row.InValue).Sub(row.OutValue)
		result = append(result, row)
	}
	return result, nil
}


// OpeningBalanceAt — مقدار و ارزش موجودی درست قبل از یک تاریخ.
// کاردکس بدون این، از صفر شروع می‌شود و از نظر حسابداری اشتباه است.
func (r *movementRepo) OpeningBalanceAt(
	ctx context.Context, tenantID, productID uuid.UUID,
	warehouseID *uuid.UUID, before *time.Time,
) (qty decimal.Decimal, value decimal.Decimal, err error) {
	if before == nil {
		return decimal.Zero, decimal.Zero, nil
	}
	q := `
		-- قرارداد علامت: quantity خودش علامت‌دار ذخیره می‌شود
		--   ورود عادی: +، خروج عادی: −، معکوس ورود: −، معکوس خروج: +
		-- پس نوع حرکت فقط برچسب است و نباید دوباره جهت اعمال شود؛
		-- وگرنه ابطال یک رسید، موجودی را کم نمی‌کند بلکه اضافه می‌کند.
		SELECT COALESCE(SUM(quantity), 0)::numeric,
		       COALESCE(SUM(total_cost), 0)::numeric
		FROM stock_movements
		WHERE tenant_id = $1 AND variant_id = $2 AND movement_date < $3`
	args := []any{tenantID, productID, *before}
	if warehouseID != nil {
		q += " AND warehouse_id = $4"
		args = append(args, *warehouseID)
	}
	if err := r.db.QueryRow(ctx, q, args...).Scan(&qty, &value); err != nil {
		return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return qty, value, nil
}

func (r *movementRepo) KardexMulti(ctx context.Context, tenantID uuid.UUID, productIDs, warehouseIDs []uuid.UUID, from, to *time.Time, limit int) ([]*domain.StockMovement, error) {
	query := `
		SELECT id, tenant_id, document_id, document_line_id, movement_type, movement_date,
		       variant_id, warehouse_id, quantity, unit_cost, total_cost,
		       balance_after_qty, balance_after_value, avg_cost_after, created_at
		FROM stock_movements
		WHERE tenant_id = $1`
	args := []any{tenantID}
	i := 2
	if len(productIDs) > 0 {
		query += fmt.Sprintf(" AND variant_id IN (SELECT id FROM product_variants WHERE product_id = ANY($%d))", i)
		args = append(args, productIDs)
		i++
	}
	if len(warehouseIDs) > 0 {
		query += fmt.Sprintf(" AND warehouse_id = ANY($%d)", i)
		args = append(args, warehouseIDs)
		i++
	}
	if from != nil {
		query += fmt.Sprintf(" AND movement_date >= $%d", i)
		args = append(args, *from)
		i++
	}
	if to != nil {
		query += fmt.Sprintf(" AND movement_date <= $%d", i)
		args = append(args, *to)
		i++
	}
	query += fmt.Sprintf(" ORDER BY variant_id, movement_date, created_at LIMIT $%d", i)
	args = append(args, limit+1)
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out, err := scanMovements(rows)
	if err != nil {
		return nil, err
	}
	if len(out) > limit {
		return nil, apperror.New("REPORT_TOO_LARGE", "حرکات این بازه بیش از حد است؛ بازه‌ی تاریخ یا فیلترها را محدودتر کنید", 400)
	}
	return out, nil
}
