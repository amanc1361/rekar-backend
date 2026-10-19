// Package stockcount — انبارگردانی: پیش‌نویس ← شروع (snapshot و قفل انبار) ←
// شمارش ← نهایی‌سازی اتمی یا لغو.
//
// انبارگردانی هرگز موجودی را مستقیم تغییر نمی‌دهد: مغایرت ← حواله‌ی کسری و رسید
// فزونی از موتور رسید و حواله ← حرکت انبار ← سند حسابداری. هیچ حساب یا کلید
// قراردادی نمی‌شناسد.
package stockcount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

const (
	SourceModule = "INVENTORY_COUNT"
	shortageType = "INV_I_SHORTAGE" // حواله کسری انبار (نوع موجود)
	surplusType  = "INV_R_SURPLUS"  // رسید فزونی انبار (نوع موجود)
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusCounting  Status = "counting"
	StatusFinalized Status = "finalized"
	StatusCancelled Status = "cancelled"
)

type Service struct {
	db *pgxpool.Pool
	tx *transactions.Service
}

func NewService(db *pgxpool.Pool, tx *transactions.Service) *Service { return &Service{db: db, tx: tx} }

func bad(code, msg string) error      { return apperror.New(code, msg, 400) }
func conflict(code, msg string) error { return apperror.New(code, msg, 409) }

func wrap(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	return apperror.ErrInternal.Wrap(err)
}

// ── مدل خروجی ───────────────────────────────────────────────────────────

type Count struct {
	ID            uuid.UUID  `json:"id"`
	CountNumber   string     `json:"count_number"`
	WarehouseID   uuid.UUID  `json:"warehouse_id"`
	WarehouseName string     `json:"warehouse_name"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	Status        Status     `json:"status"`
	SnapshotAt    *time.Time `json:"snapshot_at"`
	StartedAt     *time.Time `json:"started_at"`
	FinalizedAt   *time.Time `json:"finalized_at"`
	CancelledAt   *time.Time `json:"cancelled_at"`
	ShortageID    *uuid.UUID `json:"shortage_issue_transaction_id"`
	SurplusID     *uuid.UUID `json:"surplus_receipt_transaction_id"`
	CreatedAt     time.Time  `json:"created_at"`
	Summary       *Summary   `json:"summary,omitempty"`
}

type Summary struct {
	TotalLines     int             `json:"total_lines"`
	CountedLines   int             `json:"counted_lines"`
	UncountedLines int             `json:"uncounted_lines"`
	ShortageLines  int             `json:"shortage_lines"`
	SurplusLines   int             `json:"surplus_lines"`
	ShortageQty    decimal.Decimal `json:"total_shortage_quantity"`
	SurplusQty     decimal.Decimal `json:"total_surplus_quantity"`
}

type Line struct {
	ID                  uuid.UUID        `json:"id"`
	LineNo              int              `json:"line_no"`
	VariantID           uuid.UUID        `json:"variant_id"`
	ProductID           uuid.UUID        `json:"product_id"`
	ProductCode         string           `json:"product_code"`
	ProductName         string           `json:"product_name"`
	VariantLabel        string           `json:"variant_label"`
	BaseUnit            string           `json:"base_unit"`
	TrackingType        string           `json:"tracking_type"`
	SystemQuantity      *decimal.Decimal `json:"system_quantity_snapshot"` // پیش از شروع: null
	CountedQuantity     *decimal.Decimal `json:"counted_quantity"`         // null = شمارش نشده
	CountUnitID         *uuid.UUID       `json:"count_unit_id"`
	CountUnitName       string           `json:"count_unit_name"`
	BaseCountedQuantity *decimal.Decimal `json:"base_counted_quantity"`
	Difference          *decimal.Decimal `json:"difference"`
	CountedAt           *time.Time       `json:"counted_at"`
	Description         string           `json:"description"`
	Version             int              `json:"version"`
	// واحدهای کالا (برای انتخاب واحد شمارش) — در همان کوئری، نه یک درخواست برای هر ردیف
	Units json.RawMessage `json:"units"`
}

type BatchCount struct {
	ID             uuid.UUID        `json:"id"`
	BatchID        *uuid.UUID       `json:"batch_id"`
	BatchNumber    string           `json:"batch_number"`
	ProductionDate *time.Time       `json:"production_date"`
	ExpirationDate *time.Time       `json:"expiration_date"`
	SystemQuantity decimal.Decimal  `json:"system_quantity_snapshot"`
	Counted        *decimal.Decimal `json:"counted_quantity"`
}

type SerialCount struct {
	SerialNumber string `json:"serial_number"`
	Expected     bool   `json:"expected"`
	Counted      bool   `json:"counted"`
}

// ═══════════════════════════════════════════════════════════════════════
// پیش‌نویس
// ═══════════════════════════════════════════════════════════════════════

func (s *Service) Create(ctx context.Context, tenantID, userID, warehouseID uuid.UUID, title, description string) (uuid.UUID, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 AND is_active)`, warehouseID, tenantID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return bad("INVALID_WAREHOUSE", "انبار نامعتبر یا غیرفعال است")
		}
		var num int
		if err := tx.QueryRow(ctx, `INSERT INTO stock_count_sequences (tenant_id, last_number) VALUES ($1, 1)
		                            ON CONFLICT (tenant_id) DO UPDATE SET last_number = stock_count_sequences.last_number + 1 RETURNING last_number`,
			tenantID).Scan(&num); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO stock_counts (tenant_id, warehouse_id, count_number, title, description, status, created_by, updated_by)
		                         VALUES ($1, $2, $3, $4, $5, 'draft', $6, $6) RETURNING id`,
			tenantID, warehouseID, fmt.Sprint(num), strings.TrimSpace(title), strings.TrimSpace(description), userID).Scan(&id)
	})
	return id, wrap(err)
}

func (s *Service) UpdateDraft(ctx context.Context, tenantID, userID, id uuid.UUID, title, description string) error {
	tag, err := s.db.Exec(ctx, `UPDATE stock_counts SET title = $3, description = $4, updated_at = NOW(), updated_by = $5
	                            WHERE id = $1 AND tenant_id = $2 AND status IN ('draft', 'counting')`,
		id, tenantID, strings.TrimSpace(title), strings.TrimSpace(description), userID)
	if err != nil {
		return wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return conflict("INVALID_STATUS", "انبارگردانی نهایی یا لغو شده قابل ویرایش نیست")
	}
	return nil
}

// DeleteDraft — فقط پیش‌نویس (بدون هیچ اثر)؛ شمارش‌شده، نهایی و لغوشده برای ممیزی می‌مانند
func (s *Service) DeleteDraft(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM stock_counts WHERE id = $1 AND tenant_id = $2 AND status = 'draft'`, id, tenantID)
	if err != nil {
		return wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return conflict("INVALID_STATUS", "فقط انبارگردانی پیش‌نویس حذف می‌شود")
	}
	return nil
}

// lockCount — سرصفحه با قفل ردیفی
func lockCount(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (Status, uuid.UUID, string, error) {
	var st Status
	var wh uuid.UUID
	var num string
	err := tx.QueryRow(ctx, `SELECT status, warehouse_id, count_number FROM stock_counts WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&st, &wh, &num)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", uuid.Nil, "", apperror.New("STOCK_COUNT_NOT_FOUND", "انبارگردانی یافت نشد", 404)
	}
	return st, wh, num, err
}

// addLines — درج گروهی؛ تکراری‌ها نادیده (یکتایی شمارش+گونه). در حال شمارش،
// snapshot همان لحظه (انبار قفل است، پس موجودی ثابت است).
func addLines(ctx context.Context, tx pgx.Tx, tenantID, countID, warehouseID uuid.UUID, variantIDs []uuid.UUID, counting bool) (int, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO stock_count_lines (tenant_id, count_id, variant_id, line_no, system_quantity_snapshot)
		SELECT $1, $2, v.id,
		       COALESCE((SELECT MAX(line_no) FROM stock_count_lines WHERE count_id = $2), 0) + row_number() OVER (ORDER BY c.code, c.label),
		       CASE WHEN $5 THEN COALESCE((SELECT quantity FROM stock_items i WHERE i.variant_id = v.id AND i.warehouse_id = $4), 0) END
		  FROM product_variants v JOIN variant_catalog c ON c.variant_id = v.id
		 WHERE v.tenant_id = $1 AND v.id = ANY($3)
		ON CONFLICT (count_id, variant_id) DO NOTHING`, tenantID, countID, variantIDs, warehouseID, counting)
	if err != nil {
		return 0, err
	}
	if counting {
		if err := snapshotTracking(ctx, tx, countID, warehouseID, variantIDs); err != nil {
			return 0, err
		}
	}
	return int(tag.RowsAffected()), nil
}

// AddVariants — افزودن دستی (حتی کالای با موجودی صفر). در پیش‌نویس و حین شمارش.
func (s *Service) AddVariants(ctx context.Context, tenantID, countID uuid.UUID, variantIDs []uuid.UUID) (int, error) {
	if len(variantIDs) == 0 {
		return 0, nil
	}
	var added int
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, wh, _, err := lockCount(ctx, tx, tenantID, countID)
		if err != nil {
			return err
		}
		if st != StatusDraft && st != StatusCounting {
			return conflict("INVALID_STATUS", "به انبارگردانی نهایی یا لغو شده کالا اضافه نمی‌شود")
		}
		var found int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM product_variants WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, variantIDs).Scan(&found); err != nil {
			return err
		}
		if found != len(uniq(variantIDs)) {
			return bad("INVALID_VARIANT", "کالا یافت نشد")
		}
		added, err = addLines(ctx, tx, tenantID, countID, wh, variantIDs, st == StatusCounting)
		if err != nil {
			return err
		}
		if added == 0 && len(variantIDs) == 1 {
			return conflict("DUPLICATE_COUNT_LINE", "این کالا قبلاً در انبارگردانی هست")
		}
		return nil
	})
	return added, wrap(err)
}

// LoadWarehouseProducts — همه‌ی گونه‌هایی که در این انبار سابقه‌ی موجودی دارند
func (s *Service) LoadWarehouseProducts(ctx context.Context, tenantID, countID uuid.UUID) (int, error) {
	var added int
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, wh, _, err := lockCount(ctx, tx, tenantID, countID)
		if err != nil {
			return err
		}
		if st != StatusDraft && st != StatusCounting {
			return conflict("INVALID_STATUS", "به انبارگردانی نهایی یا لغو شده کالا اضافه نمی‌شود")
		}
		var ids []uuid.UUID
		rows, err := tx.Query(ctx, `SELECT i.variant_id FROM stock_items i JOIN product_variants v ON v.id = i.variant_id
		                            WHERE i.tenant_id = $1 AND i.warehouse_id = $2 AND (i.quantity <> 0 OR v.is_active)`, tenantID, wh)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if len(ids) == 0 {
			return nil
		}
		added, err = addLines(ctx, tx, tenantID, countID, wh, ids, st == StatusCounting)
		return err
	})
	return added, wrap(err)
}

// RemoveLine — فقط در پیش‌نویس
func (s *Service) RemoveLine(ctx context.Context, tenantID, countID, lineID uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, _, _, err := lockCount(ctx, tx, tenantID, countID)
		if err != nil {
			return err
		}
		if st != StatusDraft {
			return conflict("INVALID_STATUS", "ردیف فقط در پیش‌نویس حذف می‌شود")
		}
		_, err = tx.Exec(ctx, `DELETE FROM stock_count_lines WHERE id = $1 AND count_id = $2`, lineID, countID)
		return err
	}))
}

// ═══════════════════════════════════════════════════════════════════════
// شروع — اتمی: قفل انبار (FOR UPDATE روی ردیف انبار، هم‌آهنگ با FOR SHARE در
// قطعی‌سازی رسید و حواله)، snapshot، وضعیت «در حال شمارش»
// ═══════════════════════════════════════════════════════════════════════

func (s *Service) Start(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, wh, _, err := lockCount(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		if st != StatusDraft {
			return conflict("INVALID_STATUS", "فقط انبارگردانی پیش‌نویس شروع می‌شود")
		}
		// قفل انبار: منتظر قطعی‌سازی‌های در جریان می‌ماند؛ پس از این، هیچ سند تازه‌ای تا commit
		// قفل و بررسی در دو دستور جدا (همان دلیل ensureNotCounting در موتور رسید و حواله)
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 AND is_active FOR UPDATE`, wh, tenantID).Scan(&one); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return bad("INVALID_WAREHOUSE", "انبار نامعتبر یا غیرفعال است")
			}
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_counts WHERE warehouse_id = $1 AND status = 'counting')`, wh).Scan(&active); err != nil {
			return err
		}
		if active {
			return conflict("INVENTORY_COUNT_ALREADY_ACTIVE", "برای این انبار یک انبارگردانی در حال انجام است")
		}
		var lines int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM stock_count_lines WHERE count_id = $1`, id).Scan(&lines); err != nil {
			return err
		}
		if lines == 0 {
			return bad("EMPTY_STOCK_COUNT", "انبارگردانی کالایی ندارد؛ کالاهای انبار را اضافه کنید")
		}
		// snapshot گروهی: موجودی هر گونه در این انبار (نبود ردیف موجودی = صفر)
		if _, err := tx.Exec(ctx, `
			UPDATE stock_count_lines l SET system_quantity_snapshot = COALESCE(i.quantity, 0), updated_at = NOW()
			  FROM stock_count_lines x LEFT JOIN stock_items i ON i.variant_id = x.variant_id AND i.warehouse_id = $2
			 WHERE l.id = x.id AND l.count_id = $1`, id, wh); err != nil {
			return err
		}
		if err := snapshotTracking(ctx, tx, id, wh, nil); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE stock_counts SET status = 'counting', snapshot_at = NOW(), started_at = NOW(), started_by = $2,
		                       updated_at = NOW(), updated_by = $2 WHERE id = $1`, id, userID)
		return err
	}))
}

// snapshotTracking — بچ‌های دارای موجودی و سریال‌های موجودِ این انبار، برای
// ردیف‌های ردیابی‌دار (variantIDs خالی = همه‌ی ردیف‌ها)
func snapshotTracking(ctx context.Context, tx pgx.Tx, countID, warehouseID uuid.UUID, variantIDs []uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_count_line_batches (line_id, batch_id, batch_number, production_date, expiration_date, system_quantity_snapshot)
		SELECT l.id, b.id, b.batch_number, b.production_date, b.expiration_date, q.qty
		  FROM stock_count_lines l
		  JOIN variant_catalog c ON c.variant_id = l.variant_id AND c.tracking_type = 'batch'
		  JOIN inventory_batches b ON b.variant_id = l.variant_id
		  JOIN LATERAL (SELECT SUM(m.quantity) AS qty FROM stock_movements m WHERE m.batch_id = b.id AND m.warehouse_id = $2) q ON q.qty > 0
		 WHERE l.count_id = $1 AND ($3::uuid[] IS NULL OR cardinality($3::uuid[]) = 0 OR l.variant_id = ANY($3))
		ON CONFLICT (line_id, batch_number) DO NOTHING`, countID, warehouseID, variantIDs); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO stock_count_line_serials (line_id, serial_number, expected)
		SELECT l.id, s.serial_number, TRUE
		  FROM stock_count_lines l
		  JOIN variant_catalog c ON c.variant_id = l.variant_id AND c.tracking_type = 'serial'
		  JOIN inventory_serials s ON s.variant_id = l.variant_id AND s.warehouse_id = $2 AND s.status = 'available'
		 WHERE l.count_id = $1 AND ($3::uuid[] IS NULL OR cardinality($3::uuid[]) = 0 OR l.variant_id = ANY($3))
		ON CONFLICT (line_id, serial_number) DO UPDATE SET expected = TRUE`, countID, warehouseID, variantIDs)
	return err
}

// ═══════════════════════════════════════════════════════════════════════
// شمارش — مستقل برای هر ردیف، با همزمانی خوش‌بینانه (version)
// ═══════════════════════════════════════════════════════════════════════

// CountInput — مقدار شمارش‌شده‌ی یک ردیف (کالای بدون ردیابی). Quantity nil = پاک کردن شمارش.
type CountInput struct {
	LineID   uuid.UUID
	Quantity *decimal.Decimal
	UnitID   *uuid.UUID // nil = واحد اصلی
	Version  int
}

// SetCounts — یک یا چند ردیف در یک تراکنش؛ اختلاف در backend. ردیفی که از نسخه‌ی
// خوانده‌شده تغییر کرده رد می‌شود (بدون بازنویسی بی‌صدای شمارش دیگران).
func (s *Service) SetCounts(ctx context.Context, tenantID, userID, countID uuid.UUID, in []CountInput) ([]*Line, error) {
	var ids []uuid.UUID
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := ensureCounting(ctx, tx, tenantID, countID); err != nil {
			return err
		}
		for _, c := range in {
			var variant uuid.UUID
			var tracking string
			var version int
			err := tx.QueryRow(ctx, `SELECT l.variant_id, c.tracking_type, l.version FROM stock_count_lines l JOIN variant_catalog c ON c.variant_id = l.variant_id
			                         WHERE l.id = $1 AND l.count_id = $2 FOR UPDATE OF l`, c.LineID, countID).Scan(&variant, &tracking, &version)
			if errors.Is(err, pgx.ErrNoRows) {
				return bad("COUNT_LINE_NOT_FOUND", "ردیف انبارگردانی یافت نشد")
			}
			if err != nil {
				return err
			}
			if version != c.Version {
				return conflict("COUNT_LINE_CHANGED", "شمارش این ردیف هم‌زمان توسط کاربر دیگری تغییر کرده است؛ صفحه را تازه کنید")
			}
			if tracking != "none" {
				return bad("TRACKED_LINE", "کالای دارای بچ یا سریال از بخش بچ/سریال همان ردیف شمرده می‌شود")
			}
			if c.Quantity == nil {
				if _, err := tx.Exec(ctx, `UPDATE stock_count_lines SET counted_quantity = NULL, count_unit_id = NULL, conversion_factor = NULL,
				                          base_counted_quantity = NULL, difference = NULL, counted_at = NULL, counted_by = NULL,
				                          version = version + 1, updated_at = NOW() WHERE id = $1`, c.LineID); err != nil {
					return err
				}
				ids = append(ids, c.LineID)
				continue
			}
			if c.Quantity.IsNegative() {
				return bad("INVALID_QUANTITY", "مقدار شمارش‌شده منفی نمی‌شود")
			}
			factor, unitID, err := unitFactor(ctx, tx, variant, c.UnitID)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE stock_count_lines SET counted_quantity = $2, count_unit_id = $3, conversion_factor = $4,
				       base_counted_quantity = round($2::numeric * $4::numeric, 4), difference = round($2::numeric * $4::numeric, 4) - system_quantity_snapshot,
				       counted_at = NOW(), counted_by = $5, version = version + 1, updated_at = NOW()
				 WHERE id = $1`, c.LineID, *c.Quantity, unitID, factor, userID); err != nil {
				return err
			}
			ids = append(ids, c.LineID)
		}
		return nil
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.linesByID(ctx, tenantID, countID, ids)
}

func ensureCounting(ctx context.Context, tx pgx.Tx, tenantID, countID uuid.UUID) error {
	var st Status
	err := tx.QueryRow(ctx, `SELECT status FROM stock_counts WHERE id = $1 AND tenant_id = $2 FOR SHARE`, countID, tenantID).Scan(&st)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("STOCK_COUNT_NOT_FOUND", "انبارگردانی یافت نشد", 404)
	}
	if err != nil {
		return err
	}
	if st != StatusCounting {
		return conflict("INVALID_STATUS", "شمارش فقط پس از شروع و پیش از نهایی‌سازی ثبت می‌شود")
	}
	return nil
}

// unitFactor — ضریب واحد شمارش (باید واحدِ همان کالا باشد)؛ nil = واحد اصلی
func unitFactor(ctx context.Context, tx pgx.Tx, variantID uuid.UUID, unitID *uuid.UUID) (decimal.Decimal, uuid.UUID, error) {
	var f decimal.Decimal
	var u uuid.UUID
	q := `SELECT pu.conversion_factor, pu.unit_id FROM product_variants v JOIN products p ON p.id = v.product_id
	      JOIN product_units pu ON pu.product_id = p.id AND pu.is_active WHERE v.id = $1 AND `
	var err error
	if unitID == nil {
		err = tx.QueryRow(ctx, q+`pu.unit_id = p.base_unit_id`, variantID).Scan(&f, &u)
	} else {
		err = tx.QueryRow(ctx, q+`pu.unit_id = $2`, variantID, *unitID).Scan(&f, &u)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, uuid.Nil, bad("UNIT_NOT_ON_PRODUCT", "این واحد برای کالا تعریف نشده است")
	}
	return f, u, err
}

// BatchCountInput — شمارش بچ‌های یک ردیف (به واحد اصلی). همه‌ی بچ‌های snapshot
// باید مقدار داشته باشند (صفر یعنی یافت نشد)؛ بچ تازه با شماره اضافه می‌شود.
type BatchCountInput struct {
	BatchNumber    string
	Counted        decimal.Decimal
	ProductionDate *time.Time
	ExpirationDate *time.Time
}

func (s *Service) SetBatchCounts(ctx context.Context, tenantID, userID, countID, lineID uuid.UUID, version int, in []BatchCountInput) (*Line, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := ensureCounting(ctx, tx, tenantID, countID); err != nil {
			return err
		}
		if err := lockTrackedLine(ctx, tx, countID, lineID, "batch", version); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, b := range in {
			n := strings.TrimSpace(b.BatchNumber)
			if n == "" || b.Counted.IsNegative() || seen[n] {
				return bad("INVALID_BATCH_COUNT", "شماره‌ی بچ تکراری یا خالی، یا مقدار منفی")
			}
			seen[n] = true
			if _, err := tx.Exec(ctx, `
				INSERT INTO stock_count_line_batches (line_id, batch_number, production_date, expiration_date, counted_quantity)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (line_id, batch_number) DO UPDATE SET counted_quantity = EXCLUDED.counted_quantity`,
				lineID, n, b.ProductionDate, b.ExpirationDate, b.Counted); err != nil {
				return err
			}
		}
		var uncounted int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM stock_count_line_batches WHERE line_id = $1 AND counted_quantity IS NULL`, lineID).Scan(&uncounted); err != nil {
			return err
		}
		if uncounted > 0 {
			return bad("BATCH_UNCOUNTED", "مقدار همه‌ی بچ‌های این کالا را وارد کنید (صفر یعنی یافت نشد)")
		}
		_, err := tx.Exec(ctx, `
			UPDATE stock_count_lines l SET counted_quantity = t.total, base_counted_quantity = t.total, count_unit_id = NULL, conversion_factor = 1,
			       difference = t.total - l.system_quantity_snapshot, counted_at = NOW(), counted_by = $2, version = version + 1, updated_at = NOW()
			  FROM (SELECT COALESCE(SUM(counted_quantity), 0) AS total FROM stock_count_line_batches WHERE line_id = $1) t
			 WHERE l.id = $1`, lineID, userID)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.lineByID(ctx, tenantID, countID, lineID)
}

// SetSerialCounts — سریال‌های یافت‌شده (جایگزین کامل). سریال مورد انتظارِ یافت‌نشده
// ← کسری؛ سریال غیرمنتظره ← فزونی؛ حتی اگر تعداد کل برابر باشد.
func (s *Service) SetSerialCounts(ctx context.Context, tenantID, userID, countID, lineID uuid.UUID, version int, serials []string) (*Line, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := ensureCounting(ctx, tx, tenantID, countID); err != nil {
			return err
		}
		if err := lockTrackedLine(ctx, tx, countID, lineID, "serial", version); err != nil {
			return err
		}
		clean := make([]string, 0, len(serials))
		seen := map[string]bool{}
		for _, sn := range serials {
			if sn = strings.TrimSpace(sn); sn != "" && !seen[sn] {
				seen[sn] = true
				clean = append(clean, sn)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM stock_count_line_serials WHERE line_id = $1 AND NOT expected`, lineID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_count_line_serials SET counted = (serial_number = ANY($2)) WHERE line_id = $1`, lineID, clean); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stock_count_line_serials (line_id, serial_number, expected, counted)
		                          SELECT $1, sn, FALSE, TRUE FROM unnest($2::text[]) sn ON CONFLICT (line_id, serial_number) DO NOTHING`, lineID, clean); err != nil {
			return err
		}
		n := decimal.NewFromInt(int64(len(clean)))
		_, err := tx.Exec(ctx, `UPDATE stock_count_lines SET counted_quantity = $2, base_counted_quantity = $2, count_unit_id = NULL, conversion_factor = 1,
		                        difference = $2 - system_quantity_snapshot, counted_at = NOW(), counted_by = $3, version = version + 1, updated_at = NOW()
		                        WHERE id = $1`, lineID, n, userID)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.lineByID(ctx, tenantID, countID, lineID)
}

func lockTrackedLine(ctx context.Context, tx pgx.Tx, countID, lineID uuid.UUID, want string, version int) error {
	var tracking string
	var v int
	err := tx.QueryRow(ctx, `SELECT c.tracking_type, l.version FROM stock_count_lines l JOIN variant_catalog c ON c.variant_id = l.variant_id
	                         WHERE l.id = $1 AND l.count_id = $2 FOR UPDATE OF l`, lineID, countID).Scan(&tracking, &v)
	if errors.Is(err, pgx.ErrNoRows) {
		return bad("COUNT_LINE_NOT_FOUND", "ردیف انبارگردانی یافت نشد")
	}
	if err != nil {
		return err
	}
	if tracking != want {
		return bad("TRACKING_MISMATCH", "نوع ردیابی این کالا با روش شمارش هم‌خوان نیست")
	}
	if v != version {
		return conflict("COUNT_LINE_CHANGED", "شمارش این ردیف هم‌زمان توسط کاربر دیگری تغییر کرده است؛ صفحه را تازه کنید")
	}
	return nil
}

// ═══════════════════════════════════════════════════════════════════════
// نهایی‌سازی — اتمی و idempotent: مغایرت ← یک حواله‌ی کسری و یک رسید فزونی از
// موتور رسید و حواله (با سند حسابداری)، یا هیچ‌چیز
// ═══════════════════════════════════════════════════════════════════════

type FinalizeResult struct {
	AlreadyFinalized bool       `json:"already_finalized"`
	ShortageID       *uuid.UUID `json:"shortage_issue_transaction_id"`
	SurplusID        *uuid.UUID `json:"surplus_receipt_transaction_id"`
}

func (s *Service) Finalize(ctx context.Context, tenantID, userID, id uuid.UUID) (*FinalizeResult, error) {
	res := &FinalizeResult{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, wh, num, err := lockCount(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		if st == StatusFinalized {
			res.AlreadyFinalized = true
			return tx.QueryRow(ctx, `SELECT shortage_transaction_id, surplus_transaction_id FROM stock_counts WHERE id = $1`, id).Scan(&res.ShortageID, &res.SurplusID)
		}
		if st != StatusCounting {
			return conflict("INVALID_STATUS", "فقط انبارگردانیِ در حال شمارش نهایی می‌شود")
		}
		var uncounted int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM stock_count_lines WHERE count_id = $1 AND counted_quantity IS NULL`, id).Scan(&uncounted); err != nil {
			return err
		}
		if uncounted > 0 {
			return conflict("INVENTORY_COUNT_HAS_UNCOUNTED_ITEMS", fmt.Sprintf("انبارگردانی دارای کالاهای شمارش‌نشده است (%d کالا).", uncounted))
		}
		// قفل انبار با FOR UPDATE؛ سپس «نهایی» تا سندهای اصلاحی همین شمارش از قفل عبور کنند
		if _, err := tx.Exec(ctx, `SELECT 1 FROM warehouses WHERE id = $1 FOR UPDATE`, wh); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE stock_counts SET status = 'finalized', finalized_at = NOW(), finalized_by = $2, updated_at = NOW(), updated_by = $2
		                          WHERE id = $1`, id, userID); err != nil {
			return err
		}
		// اختلاف دوباره در backend (به مقدار ذخیره‌شده‌ی کلاینت اعتماد نمی‌شود)
		if _, err := tx.Exec(ctx, `UPDATE stock_count_lines SET difference = base_counted_quantity - system_quantity_snapshot WHERE count_id = $1`, id); err != nil {
			return err
		}
		shortage, surplus, err := buildCorrections(ctx, tx, tenantID, id, wh)
		if err != nil {
			return err
		}
		src := &transactions.SourceRef{Module: SourceModule, DocumentID: id, DocumentNumber: num}
		date := time.Now().UTC().Truncate(24 * time.Hour)
		post := func(code string, lines []domain.TransactionLineInput, reactivate bool) (*uuid.UUID, error) {
			if len(lines) == 0 {
				return nil, nil
			}
			typeID, err := s.tx.TypeID(ctx, code)
			if err != nil {
				return nil, err
			}
			txID, _, err := s.tx.PostInTx(ctx, tx, tenantID, userID, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: wh, DocumentDate: date,
				Description: "انبارگردانی شماره " + num, Lines: lines}, src, reactivate)
			if err != nil {
				return nil, err
			}
			return &txID, nil
		}
		if res.ShortageID, err = post(shortageType, shortage, false); err != nil {
			return err
		}
		if res.SurplusID, err = post(surplusType, surplus, true); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE stock_counts SET shortage_transaction_id = $2, surplus_transaction_id = $3 WHERE id = $1`, id, res.ShortageID, res.SurplusID)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return res, nil
}

// buildCorrections — ردیف‌های حواله‌ی کسری و رسید فزونی (به واحد اصلی):
// بدون ردیابی از اختلاف کل؛ بچ از اختلاف هر بچ؛ سریال از سریال‌های گم‌شده/غیرمنتظره.
// بهای فزونی: میانگین موزون همان کالا در همین انبار؛ اگر صفر، آخرین بهای ورودی
// همان گونه؛ وگرنه صفر. (قیمت فروش هرگز.) بهای کسری را موتور از میانگین می‌گیرد.
func buildCorrections(ctx context.Context, tx pgx.Tx, tenantID, countID, wh uuid.UUID) (shortage, surplus []domain.TransactionLineInput, err error) {
	costRows, err := tx.Query(ctx, `
		SELECT l.variant_id,
		       COALESCE(NULLIF((SELECT avg_cost FROM stock_items i WHERE i.variant_id = l.variant_id AND i.warehouse_id = $3), 0),
		                (SELECT m.unit_cost FROM stock_movements m WHERE m.variant_id = l.variant_id AND m.tenant_id = $1 AND m.movement_type = 'in'
		                  ORDER BY m.movement_date DESC, m.created_at DESC LIMIT 1), 0)
		  FROM stock_count_lines l WHERE l.count_id = $2`, tenantID, countID, wh)
	if err != nil {
		return nil, nil, err
	}
	cost := map[uuid.UUID]decimal.Decimal{}
	for costRows.Next() {
		var v uuid.UUID
		var c decimal.Decimal
		if err := costRows.Scan(&v, &c); err != nil {
			costRows.Close()
			return nil, nil, err
		}
		cost[v] = c.Round(4)
	}
	costRows.Close()

	rows, err := tx.Query(ctx, `
		SELECT l.variant_id, c.tracking_type, l.difference FROM stock_count_lines l JOIN variant_catalog c ON c.variant_id = l.variant_id
		 WHERE l.count_id = $1 ORDER BY l.line_no`, countID)
	if err != nil {
		return nil, nil, err
	}
	type ln struct {
		variant  uuid.UUID
		tracking string
		diff     decimal.Decimal
	}
	var lines []ln
	for rows.Next() {
		var x ln
		if err := rows.Scan(&x.variant, &x.tracking, &x.diff); err != nil {
			rows.Close()
			return nil, nil, err
		}
		lines = append(lines, x)
	}
	rows.Close()
	desc := "مغایرت انبارگردانی"
	for _, x := range lines {
		switch x.tracking {
		case "none":
			if x.diff.IsNegative() {
				shortage = append(shortage, domain.TransactionLineInput{VariantID: x.variant, Quantity: x.diff.Abs(), Description: desc})
			} else if x.diff.IsPositive() {
				surplus = append(surplus, domain.TransactionLineInput{VariantID: x.variant, Quantity: x.diff, UnitCost: cost[x.variant], Description: desc})
			}
		case "batch":
			brows, err := tx.Query(ctx, `
				SELECT b.batch_id, b.batch_number, b.production_date, b.expiration_date, COALESCE(b.counted_quantity, 0) - b.system_quantity_snapshot
				  FROM stock_count_line_batches b JOIN stock_count_lines l ON l.id = b.line_id
				 WHERE l.count_id = $1 AND l.variant_id = $2 ORDER BY b.batch_number`, countID, x.variant)
			if err != nil {
				return nil, nil, err
			}
			for brows.Next() {
				var bid *uuid.UUID
				var bn string
				var pd, ed *time.Time
				var d decimal.Decimal
				if err := brows.Scan(&bid, &bn, &pd, &ed, &d); err != nil {
					brows.Close()
					return nil, nil, err
				}
				if d.IsNegative() && bid != nil {
					shortage = append(shortage, domain.TransactionLineInput{VariantID: x.variant, Quantity: d.Abs(), BatchID: bid, Description: desc + " — بچ " + bn})
				} else if d.IsPositive() {
					surplus = append(surplus, domain.TransactionLineInput{VariantID: x.variant, Quantity: d, UnitCost: cost[x.variant], BatchNumber: bn,
						ProductionDate: pd, ExpirationDate: ed, Description: desc + " — بچ " + bn})
				}
			}
			brows.Close()
		case "serial":
			var missing, extra []string
			srows, err := tx.Query(ctx, `
				SELECT s.serial_number, s.expected, s.counted FROM stock_count_line_serials s JOIN stock_count_lines l ON l.id = s.line_id
				 WHERE l.count_id = $1 AND l.variant_id = $2 AND s.expected <> s.counted ORDER BY s.serial_number`, countID, x.variant)
			if err != nil {
				return nil, nil, err
			}
			for srows.Next() {
				var sn string
				var exp, cnt bool
				if err := srows.Scan(&sn, &exp, &cnt); err != nil {
					srows.Close()
					return nil, nil, err
				}
				if exp {
					missing = append(missing, sn)
				} else {
					extra = append(extra, sn)
				}
			}
			srows.Close()
			if len(missing) > 0 {
				shortage = append(shortage, domain.TransactionLineInput{VariantID: x.variant, Quantity: decimal.NewFromInt(int64(len(missing))), Serials: missing, Description: desc})
			}
			if len(extra) > 0 {
				surplus = append(surplus, domain.TransactionLineInput{VariantID: x.variant, Quantity: decimal.NewFromInt(int64(len(extra))), UnitCost: cost[x.variant],
					Serials: extra, Description: desc})
			}
		}
	}
	return shortage, surplus, nil
}

// Cancel — پیش‌نویس یا در حال شمارش؛ بدون هیچ اصلاح، انبار آزاد. نهایی ← ممنوع.
func (s *Service) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, _, _, err := lockCount(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		switch st {
		case StatusCancelled:
			return nil
		case StatusFinalized:
			return conflict("STOCK_COUNT_FINALIZED", "انبارگردانی نهایی‌شده لغو نمی‌شود؛ برای اصلاح، سند اصلاحی (رسید یا حواله) ثبت کنید")
		}
		_, err = tx.Exec(ctx, `UPDATE stock_counts SET status = 'cancelled', cancelled_at = NOW(), cancelled_by = $2, updated_at = NOW(), updated_by = $2
		                       WHERE id = $1`, id, userID)
		return err
	}))
}

// ═══════════════════════════════════════════════════════════════════════
// خواندن
// ═══════════════════════════════════════════════════════════════════════

const countCols = `c.id, c.count_number, c.warehouse_id, w.name, c.title, COALESCE(c.description, ''), c.status, c.snapshot_at, c.started_at,
	c.finalized_at, c.cancelled_at, c.shortage_transaction_id, c.surplus_transaction_id, c.created_at`

func scanCount(row pgx.Row) (*Count, error) {
	c := &Count{}
	err := row.Scan(&c.ID, &c.CountNumber, &c.WarehouseID, &c.WarehouseName, &c.Title, &c.Description, &c.Status, &c.SnapshotAt, &c.StartedAt,
		&c.FinalizedAt, &c.CancelledAt, &c.ShortageID, &c.SurplusID, &c.CreatedAt)
	return c, err
}

func (s *Service) List(ctx context.Context, tenantID uuid.UUID) ([]*Count, error) {
	rows, err := s.db.Query(ctx, `SELECT `+countCols+` FROM stock_counts c JOIN warehouses w ON w.id = c.warehouse_id
	                              WHERE c.tenant_id = $1 ORDER BY c.created_at DESC LIMIT 500`, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []*Count{}
	for rows.Next() {
		c, err := scanCount(rows)
		if err != nil {
			return nil, wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Get — سرصفحه با خلاصه (یک کوئری تجمیعی)
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (*Count, error) {
	c, err := scanCount(s.db.QueryRow(ctx, `SELECT `+countCols+` FROM stock_counts c JOIN warehouses w ON w.id = c.warehouse_id
	                                        WHERE c.id = $1 AND c.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("STOCK_COUNT_NOT_FOUND", "انبارگردانی یافت نشد", 404)
	}
	if err != nil {
		return nil, wrap(err)
	}
	sm := &Summary{}
	err = s.db.QueryRow(ctx, `
		SELECT count(*), count(counted_quantity), count(*) FILTER (WHERE counted_quantity IS NULL),
		       count(*) FILTER (WHERE difference < 0), count(*) FILTER (WHERE difference > 0),
		       COALESCE(-SUM(difference) FILTER (WHERE difference < 0), 0), COALESCE(SUM(difference) FILTER (WHERE difference > 0), 0)
		  FROM stock_count_lines WHERE count_id = $1`, id).Scan(&sm.TotalLines, &sm.CountedLines, &sm.UncountedLines, &sm.ShortageLines,
		&sm.SurplusLines, &sm.ShortageQty, &sm.SurplusQty)
	if err != nil {
		return nil, wrap(err)
	}
	c.Summary = sm
	return c, nil
}

// LineFilter — all | uncounted | counted | shortage | surplus | nodiff
type LineFilter struct {
	Status string
	Search string // کد، نام، برچسب، SKU یا بارکد
	Limit  int
	Offset int
}

const lineCols = `l.id, l.line_no, l.variant_id, c.product_id, c.code, c.name, c.label, c.base_unit, c.tracking_type,
	l.system_quantity_snapshot, l.counted_quantity, l.count_unit_id, COALESCE(u.name, ''), l.base_counted_quantity, l.difference,
	l.counted_at, COALESCE(l.description, ''), l.version,
	COALESCE((SELECT json_agg(json_build_object('unit_id', pu.unit_id, 'name', un.name, 'factor', pu.conversion_factor::text,
	                                            'is_base', pu.unit_id = pr.base_unit_id) ORDER BY pu.conversion_factor)
	            FROM products pr JOIN product_units pu ON pu.product_id = pr.id AND pu.is_active JOIN units un ON un.id = pu.unit_id
	           WHERE pr.id = c.product_id), '[]'::json)`

func scanLine(row pgx.Row) (*Line, error) {
	l := &Line{}
	err := row.Scan(&l.ID, &l.LineNo, &l.VariantID, &l.ProductID, &l.ProductCode, &l.ProductName, &l.VariantLabel, &l.BaseUnit, &l.TrackingType,
		&l.SystemQuantity, &l.CountedQuantity, &l.CountUnitID, &l.CountUnitName, &l.BaseCountedQuantity, &l.Difference, &l.CountedAt, &l.Description, &l.Version, &l.Units)
	return l, err
}

const lineFrom = ` FROM stock_count_lines l JOIN stock_counts sc ON sc.id = l.count_id JOIN variant_catalog c ON c.variant_id = l.variant_id
	LEFT JOIN units u ON u.id = l.count_unit_id`

func (s *Service) Lines(ctx context.Context, tenantID, countID uuid.UUID, f LineFilter) ([]*Line, int64, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	where := ` WHERE sc.tenant_id = $1 AND l.count_id = $2`
	switch f.Status {
	case "uncounted":
		where += ` AND l.counted_quantity IS NULL`
	case "counted":
		where += ` AND l.counted_quantity IS NOT NULL`
	case "shortage":
		where += ` AND l.difference < 0`
	case "surplus":
		where += ` AND l.difference > 0`
	case "nodiff":
		where += ` AND l.difference = 0`
	}
	args := []any{tenantID, countID}
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+q+"%", q)
		where += ` AND (c.code ILIKE $3 OR c.name ILIKE $3 OR c.label ILIKE $3
		               OR EXISTS (SELECT 1 FROM product_barcodes b WHERE b.variant_id = l.variant_id AND b.barcode = $4))`
	}
	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*)`+lineFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.db.Query(ctx, `SELECT `+lineCols+lineFrom+where+fmt.Sprintf(` ORDER BY l.line_no LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Line{}
	for rows.Next() {
		l, err := scanLine(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

func (s *Service) lineByID(ctx context.Context, tenantID, countID, lineID uuid.UUID) (*Line, error) {
	l, err := scanLine(s.db.QueryRow(ctx, `SELECT `+lineCols+lineFrom+` WHERE sc.tenant_id = $1 AND l.count_id = $2 AND l.id = $3`, tenantID, countID, lineID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, bad("COUNT_LINE_NOT_FOUND", "ردیف انبارگردانی یافت نشد")
	}
	return l, wrap(err)
}

func (s *Service) linesByID(ctx context.Context, tenantID, countID uuid.UUID, ids []uuid.UUID) ([]*Line, error) {
	rows, err := s.db.Query(ctx, `SELECT `+lineCols+lineFrom+` WHERE sc.tenant_id = $1 AND l.count_id = $2 AND l.id = ANY($3) ORDER BY l.line_no`, tenantID, countID, ids)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []*Line{}
	for rows.Next() {
		l, err := scanLine(rows)
		if err != nil {
			return nil, wrap(err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LineByBarcode — بارکد ← ردیف (و واحدِ بارکد، اگر بارکد مال واحد فرعی است)
func (s *Service) LineByBarcode(ctx context.Context, tenantID, countID uuid.UUID, barcode string) (*Line, *uuid.UUID, error) {
	var lineID uuid.UUID
	var unitID *uuid.UUID
	err := s.db.QueryRow(ctx, `
		SELECT l.id, pu.unit_id FROM product_barcodes b
		  JOIN stock_count_lines l ON l.variant_id = b.variant_id AND l.count_id = $2
		  LEFT JOIN product_units pu ON pu.id = b.product_unit_id
		 WHERE b.tenant_id = $1 AND b.barcode = $3 AND b.is_active LIMIT 1`, tenantID, countID, strings.TrimSpace(barcode)).Scan(&lineID, &unitID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperror.New("BARCODE_NOT_IN_COUNT", "این بارکد در این انبارگردانی نیست", 404)
	}
	if err != nil {
		return nil, nil, wrap(err)
	}
	l, err := s.lineByID(ctx, tenantID, countID, lineID)
	return l, unitID, err
}

// Tracking — بچ‌ها یا سریال‌های یک ردیف (بارگذاری تنبل برای ردیف‌های ردیابی‌دار)
func (s *Service) Tracking(ctx context.Context, tenantID, countID, lineID uuid.UUID) ([]BatchCount, []SerialCount, error) {
	if _, err := s.lineByID(ctx, tenantID, countID, lineID); err != nil {
		return nil, nil, err
	}
	batches := []BatchCount{}
	rows, err := s.db.Query(ctx, `SELECT id, batch_id, batch_number, production_date, expiration_date, system_quantity_snapshot, counted_quantity
	                              FROM stock_count_line_batches WHERE line_id = $1 ORDER BY expiration_date NULLS LAST, batch_number`, lineID)
	if err != nil {
		return nil, nil, wrap(err)
	}
	for rows.Next() {
		var b BatchCount
		if err := rows.Scan(&b.ID, &b.BatchID, &b.BatchNumber, &b.ProductionDate, &b.ExpirationDate, &b.SystemQuantity, &b.Counted); err != nil {
			rows.Close()
			return nil, nil, wrap(err)
		}
		batches = append(batches, b)
	}
	rows.Close()
	serials := []SerialCount{}
	rows, err = s.db.Query(ctx, `SELECT serial_number, expected, counted FROM stock_count_line_serials WHERE line_id = $1 ORDER BY serial_number`, lineID)
	if err != nil {
		return nil, nil, wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var sc SerialCount
		if err := rows.Scan(&sc.SerialNumber, &sc.Expected, &sc.Counted); err != nil {
			return nil, nil, wrap(err)
		}
		serials = append(serials, sc)
	}
	return batches, serials, rows.Err()
}

func uniq(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
