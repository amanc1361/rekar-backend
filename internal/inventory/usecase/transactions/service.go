// Package transactions — رسید و حواله‌ی انبار: پیش‌نویس، قطعی‌سازی اتمی با
// سند حسابداری، و ابطال.
package transactions

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

const projectTafsiliType = 51 // نوع تفصیلی «پروژه»

type Service struct {
	reservations StockReservationReader
	db           *pgxpool.Pool
	poster       domain.AccountingPoster
}

func NewService(db *pgxpool.Pool, poster domain.AccountingPoster) *Service {
	return &Service{db: db, poster: poster}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

// ═══════════════════════════════════════════════════════════════════════
// پیش‌نویس: ساخت، ویرایش، حذف — بدون اثر موجودی و حسابداری
// ═══════════════════════════════════════════════════════════════════════

// variantMeta — آنچه اعتبارسنجی ردیف از گونه لازم دارد (یک کوئری برای همه)
type variantMeta struct {
	productID uuid.UUID
	tracking  domain.TrackingType
	baseUnit  uuid.UUID
	active    bool
	units     map[uuid.UUID]decimal.Decimal // واحد ← ضریب تبدیل
}

func loadVariants(ctx context.Context, q pgx.Tx, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*variantMeta, error) {
	rows, err := q.Query(ctx, `
		SELECT v.id, p.id, p.tracking_type, p.base_unit_id, v.is_active AND p.is_active, pu.unit_id, pu.conversion_factor
		  FROM product_variants v
		  JOIN products p ON p.id = v.product_id
		  JOIN product_units pu ON pu.product_id = p.id AND pu.is_active
		 WHERE v.tenant_id = $1 AND v.id = ANY($2)`, tenantID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]*variantMeta{}
	for rows.Next() {
		var vid, pid, base, unit uuid.UUID
		var tr domain.TrackingType
		var active bool
		var f decimal.Decimal
		if err := rows.Scan(&vid, &pid, &tr, &base, &active, &unit, &f); err != nil {
			return nil, err
		}
		m := out[vid]
		if m == nil {
			m = &variantMeta{productID: pid, tracking: tr, baseUnit: base, active: active, units: map[uuid.UUID]decimal.Decimal{}}
			out[vid] = m
		}
		m.units[unit] = f
	}
	return out, rows.Err()
}

type typeMeta struct {
	domain.TransactionType
}

func loadType(ctx context.Context, q pgx.Tx, id uuid.UUID) (*domain.TransactionType, error) {
	t := &domain.TransactionType{}
	err := q.QueryRow(ctx, `
		SELECT t.id, t.code, t.title, t.direction, t.accounting_document_type_id, COALESCE(d.code, ''), t.requires_accounting,
		       t.requires_counterparty, t.requires_project, t.requires_destination_warehouse, t.paired_receipt_type_id, t.is_system, t.is_active,
		       t.requires_cost_center
		  FROM inventory_transaction_types t LEFT JOIN posting_document_types d ON d.id = t.accounting_document_type_id
		 WHERE t.id = $1`, id).Scan(&t.ID, &t.Code, &t.Title, &t.Direction, &t.AccountingDocumentTypeID, &t.AccountingDocumentCode,
		&t.RequiresAccounting, &t.RequiresCounterparty, &t.RequiresProject, &t.RequiresDestinationWarehouse, &t.PairedReceiptTypeID, &t.IsSystem, &t.IsActive, &t.RequiresCostCenter)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, bad("INVALID_TRANSACTION_TYPE", "نوع عملیات انبار نامعتبر است")
	}
	return t, err
}

// prepared — سند ساخته‌شده در حافظه، آماده‌ی ذخیره
type prepared struct {
	typ   *domain.TransactionType
	fyID  uuid.UUID
	lines []*domain.TransactionLine
	qty   decimal.Decimal
	cost  decimal.Decimal
}

// prepare — اعتبارسنجی کامل ورودی پیش‌نویس با کوئری‌های گروهی
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.SaveTransactionInput, allowSystem bool) (*prepared, error) {
	typ, err := loadType(ctx, tx, in.TypeID)
	if err != nil {
		return nil, err
	}
	if !typ.IsActive {
		return nil, bad("TRANSACTION_TYPE_INACTIVE", "نوع عملیات «"+typ.Title+"» غیرفعال است")
	}
	if typ.IsSystem && !allowSystem {
		return nil, bad("SYSTEM_TRANSACTION_TYPE", "«"+typ.Title+"» را خود سیستم می‌سازد و دستی ثبت نمی‌شود")
	}
	if typ.RequiresDestinationWarehouse {
		if in.DestinationWarehouseID == nil {
			return nil, bad("DESTINATION_REQUIRED", "انبار مقصد را انتخاب کنید")
		}
		if *in.DestinationWarehouseID == in.WarehouseID {
			return nil, bad("SAME_WAREHOUSE", "انبار مقصد باید با انبار مبدأ فرق کند")
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 AND is_active)`, *in.DestinationWarehouseID, tenantID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, bad("INVALID_DESTINATION", "انبار مقصد نامعتبر یا غیرفعال است")
		}
	} else {
		in.DestinationWarehouseID = nil
	}
	var whOK bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 AND is_active)`, in.WarehouseID, tenantID).Scan(&whOK); err != nil {
		return nil, err
	}
	if !whOK {
		return nil, bad("INVALID_WAREHOUSE", "انبار نامعتبر یا غیرفعال است")
	}
	var fyID uuid.UUID
	if in.FiscalYearID != uuid.Nil {
		// دوره مالی فعال کاربر: باید باز باشد و تاریخ برگه در محدوده‌اش
		var status string
		var inRange bool
		err := tx.QueryRow(ctx, `SELECT status, $3::date BETWEEN start_date AND end_date FROM fiscal_years WHERE id = $1 AND tenant_id = $2`,
			in.FiscalYearID, tenantID, in.DocumentDate).Scan(&status, &inRange)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, bad("FISCAL_YEAR_NOT_FOUND", "دوره مالی فعال یافت نشد")
		}
		if err != nil {
			return nil, err
		}
		if status != "open" {
			return nil, bad("FISCAL_YEAR_CLOSED", "دوره مالی فعال بسته است")
		}
		if !inRange {
			return nil, bad("DATE_OUTSIDE_FISCAL_YEAR", "تاریخ برگه در محدوده‌ی دوره مالی فعال نیست")
		}
		fyID = in.FiscalYearID
	} else if err := tx.QueryRow(ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 AND $2::date BETWEEN start_date AND end_date ORDER BY start_date DESC LIMIT 1`,
		tenantID, in.DocumentDate).Scan(&fyID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, bad("NO_FISCAL_YEAR", "تاریخ سند در هیچ سال مالی‌ای نیست")
		}
		return nil, err
	}
	// طرف مقابل و پروژه — قاعده از متادیتای نوع، نه switch پراکنده
	if typ.RequiresCounterparty && in.CounterpartyDetailID == nil {
		return nil, bad("COUNTERPARTY_REQUIRED", "برای «"+typ.Title+"» طرف مقابل الزامی است")
	}
	if typ.RequiresProject && in.ProjectDetailID == nil {
		return nil, bad("PROJECT_REQUIRED", "برای «"+typ.Title+"» پروژه الزامی است")
	}
	if in.CounterpartyDetailID != nil {
		// طرف مقابل: تفصیلی فعالِ اشخاص (انواع ۱۱ تا ۱۶) در همین شرکت
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2 AND is_active AND type_id BETWEEN 11 AND 16)`,
			*in.CounterpartyDetailID, tenantID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, bad("INVALID_COUNTERPARTY", "طرف مقابل یافت نشد یا غیرفعال است")
		}
	}
	if typ.RequiresCostCenter && in.CostCenterID == nil {
		return nil, bad("COST_CENTER_REQUIRED", "برای «"+typ.Title+"» مرکز هزینه الزامی است")
	}
	if !typ.RequiresCostCenter {
		in.CostCenterID = nil
	}
	if in.CostCenterID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cost_centers WHERE id = $1 AND tenant_id = $2 AND is_active)`, *in.CostCenterID, tenantID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, bad("INVALID_COST_CENTER", "مرکز هزینه نامعتبر یا غیرفعال است")
		}
	}
	if in.ProjectDetailID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2 AND type_id = $3)`,
			*in.ProjectDetailID, tenantID, projectTafsiliType).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, bad("INVALID_PROJECT", "پروژه یافت نشد")
		}
	}
	if len(in.Lines) == 0 {
		return nil, bad("NO_LINES", "سند دست‌کم یک ردیف لازم دارد")
	}
	ids := make([]uuid.UUID, 0, len(in.Lines))
	for _, l := range in.Lines {
		ids = append(ids, l.VariantID)
	}
	meta, err := loadVariants(ctx, tx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	p := &prepared{typ: typ, fyID: fyID, qty: decimal.Zero, cost: decimal.Zero}
	receipt := typ.Direction == domain.DirectionReceipt
	for i, l := range in.Lines {
		n := i + 1
		m := meta[l.VariantID]
		if m == nil {
			return nil, bad("INVALID_VARIANT", fmt.Sprintf("ردیف %d: کالا یافت نشد", n))
		}
		if !m.active {
			return nil, bad("VARIANT_INACTIVE", fmt.Sprintf("ردیف %d: کالا غیرفعال است", n))
		}
		unit := m.baseUnit
		if l.UnitID != nil {
			unit = *l.UnitID
		}
		factor, ok := m.units[unit]
		if !ok {
			return nil, bad("UNIT_NOT_ON_PRODUCT", fmt.Sprintf("ردیف %d: این واحد برای کالا تعریف نشده است", n))
		}
		if !l.Quantity.IsPositive() {
			return nil, bad("INVALID_QUANTITY", fmt.Sprintf("ردیف %d: مقدار باید بزرگ‌تر از صفر باشد", n))
		}
		base := l.Quantity.Mul(factor).Round(4)
		line := &domain.TransactionLine{LineNo: n, VariantID: l.VariantID, UnitID: unit, ConversionFactor: factor,
			Quantity: l.Quantity, BaseQuantity: base, Description: strings.TrimSpace(l.Description), TrackingType: m.tracking,
			BatchNumber: strings.TrimSpace(l.BatchNumber), ProductionDate: l.ProductionDate, ExpirationDate: l.ExpirationDate, BatchID: l.BatchID,
			CostSourceLineID: l.CostSourceLineID, ReceiptSpecificationValues: l.ReceiptSpecificationValues,
			ReceiptSpecificationDefinitions: l.ReceiptSpecificationDefinitions}
		// بها: رسید از ورودی (برای یک واحد ورود)، حواله در قطعی‌سازی از میانگین موزون
		if receipt {
			if l.UnitCost.IsNegative() {
				return nil, bad("INVALID_UNIT_COST", fmt.Sprintf("ردیف %d: بها نمی‌تواند منفی باشد", n))
			}
			line.UnitCost = l.UnitCost
			line.TotalCost = l.Quantity.Mul(l.UnitCost).Round(4)
		}
		// ردیابی: شکل ورودی؛ موجود بودن بچ و سریال در قطعی‌سازی
		if err := checkTrackingShape(n, receipt, line, l.Serials); err != nil {
			return nil, err
		}
		line.Serials = cleanSerials(l.Serials)
		p.lines = append(p.lines, line)
		p.qty = p.qty.Add(base)
		p.cost = p.cost.Add(line.TotalCost)
	}
	return p, nil
}

func cleanSerials(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func checkTrackingShape(n int, receipt bool, l *domain.TransactionLine, serials []string) error {
	ser := cleanSerials(serials)
	switch l.TrackingType {
	case domain.TrackingNone:
		if l.BatchNumber != "" || l.BatchID != nil || len(ser) > 0 {
			return bad("TRACKING_NOT_APPLICABLE", fmt.Sprintf("ردیف %d: این کالا بچ یا سریال ندارد", n))
		}
	case domain.TrackingBatch:
		if receipt && l.BatchNumber == "" {
			return bad("BATCH_REQUIRED", fmt.Sprintf("ردیف %d: شماره‌ی بچ الزامی است", n))
		}
		if !receipt && l.BatchID == nil {
			return bad("BATCH_REQUIRED", fmt.Sprintf("ردیف %d: بچ را انتخاب کنید", n))
		}
		if l.ProductionDate != nil && l.ExpirationDate != nil && l.ExpirationDate.Before(*l.ProductionDate) {
			return bad("INVALID_BATCH_DATES", fmt.Sprintf("ردیف %d: تاریخ انقضا پیش از تاریخ تولید است", n))
		}
	case domain.TrackingSerial:
		if !l.BaseQuantity.Equal(l.BaseQuantity.Truncate(0)) || int64(len(ser)) != l.BaseQuantity.IntPart() {
			return bad("SERIAL_COUNT_MISMATCH", fmt.Sprintf("ردیف %d: تعداد شماره سریال‌ها (%d) باید با مقدار به واحد اصلی (%s) برابر باشد", n, len(ser), l.BaseQuantity))
		}
		seen := map[string]bool{}
		for _, s := range ser {
			if seen[s] {
				return bad("DUPLICATE_SERIAL", fmt.Sprintf("ردیف %d: شماره سریال تکراری: %s", n, s))
			}
			seen[s] = true
		}
	}
	return nil
}

// CreateDraft — شماره از دنباله‌ی شرکت/سال/جهت (قفل ردیفی)
func (s *Service) CreateDraft(ctx context.Context, tenantID, userID uuid.UUID, in *domain.SaveTransactionInput) (uuid.UUID, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		id, err = s.createDraftTx(ctx, tx, tenantID, userID, in, nil, false)
		return err
	})
	return id, wrap(err)
}

// SourceRef — مدرکی که سند انبار از آن ساخته شده (مثلاً انبارگردانی)
type SourceRef struct {
	RespectReservations bool
	Module              string
	DocumentID          uuid.UUID
	DocumentNumber      string
	// AllowNegativeStock — مدرک مبدأ (مثل فاکتور فروش) کمبود موجودی را فقط هشدار می‌دهد؛
	// خروج حتی با منفی شدن موجودی ثبت می‌شود (مستقل از تنظیم شرکت)
	AllowNegativeStock bool
}

func (s *Service) createDraftTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *domain.SaveTransactionInput, src *SourceRef, allowSystem bool) (uuid.UUID, error) {
	p, err := s.prepare(ctx, tx, tenantID, in, allowSystem)
	if err != nil {
		return uuid.Nil, err
	}
	var num int
	if err := tx.QueryRow(ctx, `
		INSERT INTO inv_transaction_sequences (tenant_id, fiscal_year_id, direction, last_number) VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, fiscal_year_id, direction) DO UPDATE SET last_number = inv_transaction_sequences.last_number + 1
		RETURNING last_number`, tenantID, p.fyID, p.typ.Direction).Scan(&num); err != nil {
		return uuid.Nil, err
	}
	var srcModule, srcNumber *string
	var srcID *uuid.UUID
	if src != nil {
		srcModule, srcID, srcNumber = &src.Module, &src.DocumentID, &src.DocumentNumber
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO inventory_transactions (tenant_id, fiscal_year_id, transaction_type_id, direction, transaction_number, warehouse_id,
		       destination_warehouse_id, document_date, description, counterparty_detail_id, project_detail_id,
		       total_quantity, total_cost, created_by, updated_by, cost_center_id, source_module, source_document_id, source_document_number)
		VALUES ($1, $2, $3, $4, $5, $6, $14, $7, $8, $9, $10, $11, $12, $13, $13, $15, $16, $17, $18) RETURNING id`,
		tenantID, p.fyID, p.typ.ID, p.typ.Direction, num, in.WarehouseID, in.DocumentDate, strings.TrimSpace(in.Description),
		in.CounterpartyDetailID, in.ProjectDetailID, p.qty, p.cost, userID, in.DestinationWarehouseID, in.CostCenterID,
		srcModule, srcID, srcNumber).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	return id, insertLines(ctx, tx, id, p.lines)
}

// PostInTx — سند رسید/حواله را در تراکنش فراخوان می‌سازد و قطعی می‌کند (اتمی با
// کار فراخوان؛ مثلاً سندهای اصلاحی انبارگردانی). reactivateSerials: سریالِ
// موجود ولی خارج‌شده در رسید دوباره «موجود» می‌شود (سریال یافت‌شده در شمارش).
func (s *Service) PostInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *domain.SaveTransactionInput, src *SourceRef,
	reactivateSerials bool) (uuid.UUID, *FinalizeResult, error) {
	// سند ساخته‌ی ماژول مبدأ (src) را «خود سیستم» می‌سازد؛ نوع سیستمی مجاز است
	id, err := s.createDraftTx(ctx, tx, tenantID, userID, in, src, src != nil)
	if err != nil {
		return uuid.Nil, nil, err
	}
	res := &FinalizeResult{}
	if err := s.finalizeTx(ctx, tx, tenantID, userID, id, res, finalizeOpts{respectReservations: src != nil && src.RespectReservations, reactivateSerials: reactivateSerials, allowNegative: src != nil && src.AllowNegativeStock}); err != nil {
		return uuid.Nil, nil, err
	}
	return id, res, nil
}

// PostReceiptWithLineTotalsInTx lets an owning module provide the exact value
// of each receipt line. Inventory remains responsible for stock, valuation,
// movements and the accounting document in the caller's transaction.
func (s *Service) PostReceiptWithLineTotalsInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *domain.SaveTransactionInput, src *SourceRef, totals map[int]decimal.Decimal, reactivateSerials bool) (uuid.UUID, *FinalizeResult, error) {
	if src == nil || in == nil || len(totals) != len(in.Lines) {
		return uuid.Nil, nil, bad("INVALID_LINE_TOTALS", "بهای دقیق همه ردیف‌های رسید الزامی است")
	}
	for i := range in.Lines {
		value, ok := totals[i+1]
		if !ok || value.IsNegative() {
			return uuid.Nil, nil, bad("INVALID_LINE_TOTALS", "ارزش ردیف رسید نامعتبر است")
		}
	}
	id, err := s.createDraftTx(ctx, tx, tenantID, userID, in, src, true)
	if err != nil {
		return uuid.Nil, nil, err
	}
	res := &FinalizeResult{}
	if err := s.finalizeTx(ctx, tx, tenantID, userID, id, res, finalizeOpts{lineTotals: totals, reactivateSerials: reactivateSerials, respectReservations: src.RespectReservations}); err != nil {
		return uuid.Nil, nil, err
	}
	return id, res, nil
}

// ensureNotCounting — قفل انبارگردانی (بند ۱۱–۱۷): هیچ تغییر موجودی در انبارِ
// در حال شمارش. ردیف انبار با FOR SHARE قفل می‌شود؛ شروع شمارش آن را با
// FOR UPDATE می‌گیرد، پس هیچ سندی نمی‌تواند بین snapshot و فعال شدن قفل جا بیفتد.
func ensureNotCounting(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, warehouseIDs ...uuid.UUID) error {
	ids := append([]uuid.UUID{}, warehouseIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for _, wh := range ids {
		// قفل و بررسی در دو دستور جدا: در READ COMMITTED، زیرکوئریِ همان دستورِ
		// قفل‌گیر پس از انتظار با snapshot پیش از انتظار ارزیابی می‌شود و شروعِ
		// تازه commit‌شده‌ی شمارش را نمی‌بیند. دستور بعدی snapshot تازه دارد.
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 FOR SHARE`, wh, tenantID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return bad("INVALID_WAREHOUSE", "انبار نامعتبر است")
		}
		if err != nil {
			return err
		}
		var counting bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_counts WHERE warehouse_id = $1 AND status = 'counting')`, wh).Scan(&counting); err != nil {
			return err
		}
		if counting {
			return apperror.New("WAREHOUSE_UNDER_INVENTORY_COUNT", "امکان ثبت نهایی عملیات انبار وجود ندارد. انبار انتخاب‌شده در حال انبارگردانی است.", 409)
		}
	}
	return nil
}

// UpdateDraft — فقط پیش‌نویس؛ ردیف‌ها کامل جایگزین می‌شوند. جهت سند ثابت است.
func (s *Service) UpdateDraft(ctx context.Context, tenantID, userID, id uuid.UUID, in *domain.SaveTransactionInput) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, dir, fy, err := lockHeader(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		if st != domain.TxDraft {
			return apperror.New("NOT_DRAFT", "فقط سند پیش‌نویس قابل ویرایش است؛ سند قطعی را باطل کنید", 409)
		}
		p, err := s.prepare(ctx, tx, tenantID, in, false)
		if err != nil {
			return err
		}
		if p.typ.Direction != dir {
			return bad("DIRECTION_CHANGE", "جهت سند (رسید/حواله) پس از ساخت تغییر نمی‌کند")
		}
		if p.fyID != fy {
			return bad("FISCAL_YEAR_CHANGE", "تاریخ سند باید در همان سال مالی بماند")
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inventory_transactions SET transaction_type_id = $3, warehouse_id = $4, document_date = $5, description = $6,
			       counterparty_detail_id = $7, project_detail_id = $8, total_quantity = $9, total_cost = $10,
			       updated_at = NOW(), updated_by = $11, destination_warehouse_id = $12, cost_center_id = $13
			 WHERE id = $1 AND tenant_id = $2`, id, tenantID, p.typ.ID, in.WarehouseID, in.DocumentDate, strings.TrimSpace(in.Description),
			in.CounterpartyDetailID, in.ProjectDetailID, p.qty, p.cost, userID, in.DestinationWarehouseID, in.CostCenterID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM inventory_transaction_lines WHERE transaction_id = $1`, id); err != nil {
			return err
		}
		return insertLines(ctx, tx, id, p.lines)
	}))
}

// Save — ویرایش سند: پیش‌نویس ← ویرایش ساده؛ قطعی ← ویرایش با ثبت مجدد
func (s *Service) Save(ctx context.Context, tenantID, userID, id uuid.UUID, in *domain.SaveTransactionInput) error {
	var st domain.TxStatus
	if err := s.db.QueryRow(ctx, `SELECT status FROM inventory_transactions WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&st); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("TRANSACTION_NOT_FOUND", "سند انبار یافت نشد", 404)
		}
		return wrap(err)
	}
	if st == domain.TxFinalized {
		_, err := s.Revise(ctx, tenantID, userID, id, in)
		return err
	}
	return s.UpdateDraft(ctx, tenantID, userID, id, in)
}

// Revise — ویرایش سند قطعی، اتمی: اثر قبلی (موجودی، بچ، سریال، رسید جفت انتقال)
// برگردانده، سند با مقادیر تازه دوباره قطعی، و سند حسابداری با نسخه‌ی بالاتر
// در جا ثبت مجدد می‌شود (همان شماره). منفی شدن موقت در میانه مجاز است و کنترل
// موجودی روی وضعیت نهایی است. سند حسابداریِ دائم‌شده ← ویرایش رد، بدون اثر.
func (s *Service) Revise(ctx context.Context, tenantID, userID, id uuid.UUID, in *domain.SaveTransactionInput) (*FinalizeResult, error) {
	res := &FinalizeResult{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := guardForeignSource(ctx, tx, tenantID, id); err != nil {
			return err
		}
		return s.reviseTx(ctx, tx, tenantID, userID, id, in, res, false, false)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return res, nil
}

// ReviseInTx — ثبت مجدد سند قطعی در تراکنش فراخوان (برای ماژول مبدأ، مثل فاکتور خرید)
func (s *Service) ReviseInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, in *domain.SaveTransactionInput, allowNegative bool) (*FinalizeResult, error) {
	res := &FinalizeResult{}
	if err := s.reviseTx(ctx, tx, tenantID, userID, id, in, res, true, allowNegative); err != nil {
		return nil, wrap(err)
	}
	return res, nil
}

func (s *Service) reviseTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, in *domain.SaveTransactionInput, res *FinalizeResult, allowSystem, allowNegative bool) error {
	st, dir, fy, err := lockHeader(ctx, tx, tenantID, id)
	if err != nil {
		return err
	}
	if st != domain.TxFinalized {
		return apperror.New("NOT_FINALIZED", "فقط سند قطعی با ثبت مجدد ویرایش می‌شود", 409)
	}
	old, err := loadLines(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.cancelTx(ctx, tx, tenantID, userID, id, "ویرایش سند", cancelOpts{keepVoucher: true, transient: true}); err != nil {
		return err
	}
	p, err := s.prepare(ctx, tx, tenantID, in, allowSystem)
	if err != nil {
		return err
	}
	if p.typ.Direction != dir {
		return bad("DIRECTION_CHANGE", "جهت سند (رسید/حواله) پس از ساخت تغییر نمی‌کند")
	}
	if p.fyID != fy {
		return bad("FISCAL_YEAR_CHANGE", "تاریخ سند باید در همان سال مالی بماند")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE inventory_transactions SET status = 'draft', transaction_type_id = $3, warehouse_id = $4, document_date = $5, description = $6,
		       counterparty_detail_id = $7, project_detail_id = $8, destination_warehouse_id = $9, cost_center_id = $10,
		       paired_transaction_id = NULL, cancelled_at = NULL, cancelled_by = NULL, cancel_reason = NULL,
		       revision = revision + 1, updated_at = NOW(), updated_by = $11
		 WHERE id = $1 AND tenant_id = $2`, id, tenantID, p.typ.ID, in.WarehouseID, in.DocumentDate, strings.TrimSpace(in.Description),
		in.CounterpartyDetailID, in.ProjectDetailID, in.DestinationWarehouseID, in.CostCenterID, userID); err != nil {
		return err
	}
	// حرکت‌های نسخه‌ی قبل (و برگشتشان) همراه ردیف‌ها می‌روند؛ کاردکس فقط نسخه‌ی جاری را دارد
	if _, err := tx.Exec(ctx, `DELETE FROM inventory_transaction_lines WHERE transaction_id = $1`, id); err != nil {
		return err
	}
	if err := insertLines(ctx, tx, id, p.lines); err != nil {
		return err
	}
	if err := s.finalizeTx(ctx, tx, tenantID, userID, id, res, finalizeOpts{allowNegative: allowNegative}); err != nil {
		return err
	}
	return checkFinalStock(ctx, tx, tenantID, old, p.lines, allowNegative)
}

// RemoveInTx — حذف کامل سند قطعیِ ساخته‌شده توسط ماژول مبدأ (مثلاً حذف فاکتور خرید)،
// در تراکنش فراخوان: اثر موجودی با همان برگشتِ گذرای ثبت مجدد برداشته و سند حذف می‌شود؛
// اگر کالای این رسید مصرف شده باشد (موجودی منفی شود) رد می‌شود.
// CancelSourceInTx — ابطال سند انبارِ یک مدرک مبدأ (مثل تولید) توسط خود ماژول مبدأ، در تراکنش فراخوان؛
// اثر موجودی و سند حسابداری سند انبار برمی‌گردد. کاربر از صفحه‌ی انبار چنین سندی را باطل نمی‌کند (guardForeignSource).
func (s *Service) CancelSourceInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, reason string) error {
	return wrap(s.cancelTx(ctx, tx, tenantID, userID, id, reason, cancelOpts{}))
}

func (s *Service) RemoveInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, allowNegative bool) error {
	st, _, _, err := lockHeader(ctx, tx, tenantID, id)
	if err != nil {
		return wrap(err)
	}
	if st != domain.TxFinalized {
		return wrap(apperror.New("NOT_FINALIZED", "فقط سند قطعی این‌گونه حذف می‌شود", 409))
	}
	old, err := loadLines(ctx, tx, id)
	if err != nil {
		return wrap(err)
	}
	if err := s.cancelTx(ctx, tx, tenantID, userID, id, "حذف مدرک مبدأ", cancelOpts{keepVoucher: true, transient: true}); err != nil {
		return wrap(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory_transaction_lines WHERE transaction_id = $1`, id); err != nil {
		return wrap(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM inventory_transactions WHERE id = $1 AND tenant_id = $2`, id, tenantID); err != nil {
		return wrap(err)
	}
	return wrap(checkFinalStock(ctx, tx, tenantID, old, nil, allowNegative))
}

// guardForeignSource — هر سندی که ماژول دیگری ساخته، فقط از همان مدرک مبدأ
// ویرایش، ابطال یا حذف می‌شود. nil بودن source_module تعریف سند دستی است.
func guardForeignSource(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) error {
	var module *string
	if err := tx.QueryRow(ctx, `SELECT source_module FROM inventory_transactions WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&module); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if module != nil {
		return apperror.New("SOURCE_OWNED", "این رسید یا حواله را ماژول دیگری ساخته است؛ ویرایش، ابطال یا حذف آن فقط از همان مدرک مبدأ ممکن است", 409)
	}
	return nil
}

// checkFinalStock — پس از ویرایش: موجودی هیچ کالا و بچی که در نسخه‌ی قبل یا جدید
// آمده منفی نباشد (مگر منفی شدن موجودی در تنظیمات مجاز باشد)
func checkFinalStock(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, old, cur []*domain.TransactionLine, allowNegative bool) error {
	if !allowNegative {
		_ = tx.QueryRow(ctx, `SELECT COALESCE((SELECT allow_negative_stock FROM inventory_settings WHERE tenant_id = $1), FALSE)`, tenantID).Scan(&allowNegative)
	}
	if allowNegative {
		return nil
	}
	var variants, batches []uuid.UUID
	for _, l := range append(append([]*domain.TransactionLine{}, old...), cur...) {
		variants = append(variants, l.VariantID)
		if l.BatchID != nil {
			batches = append(batches, *l.BatchID)
		}
	}
	var name string
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(c.display_name, '') FROM stock_items i LEFT JOIN variant_catalog c ON c.variant_id = i.variant_id
		 WHERE i.tenant_id = $1 AND i.variant_id = ANY($2) AND i.quantity < 0 LIMIT 1`, tenantID, variants).Scan(&name)
	if err == nil {
		return apperror.New("INSUFFICIENT_STOCK", "با این ویرایش موجودی «"+name+"» منفی می‌شود (بخشی از کالای این سند قبلاً خارج شده است)", 409)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if len(batches) > 0 {
		var bn string
		err = tx.QueryRow(ctx, `SELECT b.batch_number FROM inventory_batches b
		                         WHERE b.id = ANY($1) AND (SELECT COALESCE(SUM(m.quantity), 0) FROM stock_movements m WHERE m.batch_id = b.id) < 0 LIMIT 1`,
			batches).Scan(&bn)
		if err == nil {
			return apperror.New("INSUFFICIENT_BATCH_STOCK", "با این ویرایش موجودی بچ «"+bn+"» منفی می‌شود", 409)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return nil
}

// DeleteDraft برای سازگاری فراخوان‌های قدیمی فقط پیش‌نویس را حذف می‌کند.
func (s *Service) DeleteDraft(ctx context.Context, tenantID, id uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		st, _, _, err := lockHeader(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		if st != domain.TxDraft {
			return apperror.New("NOT_DRAFT", "فقط سند پیش‌نویس حذف می‌شود؛ سند قطعی را باطل کنید", 409)
		}
		_, err = tx.Exec(ctx, `DELETE FROM inventory_transactions WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		return err
	}))
}

// DeleteManual رسید/حواله‌ی دستی را کامل حذف می‌کند. سند قطعی ابتدا با همان
// منطق ابطال از موجودی برگردانده می‌شود، سپس سند حسابداری غیردائم و خود مدرک
// حذف می‌شوند. همه‌ی مراحل در یک تراکنش‌اند؛ سند حسابداری دائم کل کار را رد می‌کند.
func (s *Service) DeleteManual(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		h, err := loadHeader(ctx, tx, tenantID, id, true)
		if err != nil {
			return err
		}
		if h.SourceModule != nil {
			return apperror.New("SOURCE_OWNED", "این رسید یا حواله از ماژول دیگری آمده و از صفحه انبار حذف نمی‌شود", 409)
		}
		var system bool
		if err := tx.QueryRow(ctx, `SELECT is_system FROM inventory_transaction_types WHERE id = $1`, h.TypeID).Scan(&system); err != nil {
			return err
		}
		if system || (h.Direction == domain.DirectionReceipt && h.PairedTransactionID != nil) {
			return apperror.New("DELETE_VIA_TRANSFER", "رسید مقصد انتقال را جداگانه نمی‌توان حذف کرد؛ حواله انتقال را حذف کنید", 409)
		}

		pairedID := h.PairedTransactionID
		if h.Status == domain.TxFinalized {
			if err := s.cancelTx(ctx, tx, tenantID, userID, id, "حذف رسید یا حواله دستی", cancelOpts{keepVoucher: true}); err != nil {
				return err
			}
		}
		if err := s.discardInventoryVoucher(ctx, tx, tenantID, id); err != nil {
			return err
		}
		if pairedID != nil {
			if err := s.discardInventoryVoucher(ctx, tx, tenantID, *pairedID); err != nil {
				return err
			}
		}
		ids := []uuid.UUID{id}
		if pairedID != nil {
			ids = append(ids, *pairedID)
		}
		_, err = tx.Exec(ctx, `DELETE FROM inventory_transactions WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, ids)
		return err
	}))
}

func (s *Service) discardInventoryVoucher(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) error {
	h, err := loadHeader(ctx, tx, tenantID, id, true)
	if err != nil {
		return err
	}
	if h.VoucherID == nil {
		return nil
	}
	typ, err := loadType(ctx, tx, h.TypeID)
	if err != nil {
		return err
	}
	return s.poster.Discard(ctx, tx, tenantID, domain.SourceModuleInventory, typ.Code, id.String())
}

func lockHeader(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (domain.TxStatus, domain.Direction, uuid.UUID, error) {
	var st domain.TxStatus
	var dir domain.Direction
	var fy uuid.UUID
	err := tx.QueryRow(ctx, `SELECT status, direction, fiscal_year_id FROM inventory_transactions WHERE id = $1 AND tenant_id = $2 FOR UPDATE`,
		id, tenantID).Scan(&st, &dir, &fy)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", uuid.Nil, apperror.New("TRANSACTION_NOT_FOUND", "سند انبار یافت نشد", 404)
	}
	return st, dir, fy, err
}

// insertLines — ردیف‌ها و سریال‌ها در یک Batch (نه ذخیره‌ی تک‌به‌تک)
func insertLines(ctx context.Context, tx pgx.Tx, txID uuid.UUID, lines []*domain.TransactionLine) error {
	b := &pgx.Batch{}
	for _, l := range lines {
		l.ID = uuid.New()
		b.Queue(`INSERT INTO inventory_transaction_lines (id, transaction_id, line_no, variant_id, unit_id, conversion_factor, quantity,
		         base_quantity, unit_cost, total_cost, batch_number, production_date, expiration_date, batch_id, description, cost_source_line_id,
		         receipt_specification_values, receipt_specification_definitions)
		         VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, ''), $12, $13, $14, $15, $16,
		         COALESCE($17, '{}'::jsonb), COALESCE($18, '[]'::jsonb))`,
			l.ID, txID, l.LineNo, l.VariantID, l.UnitID, l.ConversionFactor, l.Quantity, l.BaseQuantity, l.UnitCost, l.TotalCost,
			l.BatchNumber, l.ProductionDate, l.ExpirationDate, l.BatchID, l.Description, l.CostSourceLineID,
			l.ReceiptSpecificationValues, l.ReceiptSpecificationDefinitions)
		for _, sn := range l.Serials {
			b.Queue(`INSERT INTO inventory_transaction_line_serials (line_id, serial_number) VALUES ($1, $2)`, l.ID, sn)
		}
	}
	return tx.SendBatch(ctx, b).Close()
}

// ═══════════════════════════════════════════════════════════════════════
// قطعی‌سازی — کاملاً اتمی: انبار + حرکت + موجودی + سند حسابداری، یا هیچ
// ═══════════════════════════════════════════════════════════════════════

// FinalizeResult — نتیجه برای کاربر
type FinalizeResult struct {
	AlreadyFinalized bool
	VoucherID        *uuid.UUID
	VoucherNumber    string
	TotalCost        decimal.Decimal
}

type stockState struct {
	qty, value decimal.Decimal
}

// Finalize — مراحل به ترتیب بند ۱۹. قفل ردیف سند، قطعی‌سازی هم‌زمان یا تکراری
// را سریال می‌کند؛ دومی سند قطعی‌شده را می‌بیند و بی‌اثر برمی‌گردد. قفل
// ردیف‌های موجودی (به ترتیب ثابت) دو حواله‌ی هم‌زمان را از مصرف دوباره‌ی یک
// موجودی بازمی‌دارد.
func (s *Service) Finalize(ctx context.Context, tenantID, userID, id uuid.UUID) (*FinalizeResult, error) {
	res := &FinalizeResult{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error { return s.finalizeTx(ctx, tx, tenantID, userID, id, res, finalizeOpts{}) })
	if err != nil {
		return nil, wrap(err)
	}
	return res, nil
}

// finalizeOpts — حالت‌های داخلی قطعی‌سازی (انتقال)
type finalizeOpts struct {
	respectReservations bool
	allowNegative       bool                    // موجودی منفی مجاز (مدرک مبدأ)
	transferIn          bool                    // رسید جفت انتقال: سریال‌ها جابه‌جا می‌شوند، نه ثبت دوباره
	lineTotals          map[int]decimal.Decimal // بهای دقیق هر ردیف (همان بهای خروج انتقال)
	reactivateSerials   bool                    // رسید: سریالِ موجودِ خارج‌شده دوباره «موجود» (سریال یافت‌شده در شمارش)
}

// finalizeTx — قطعی‌سازی در تراکنش فراخوان (برای انتقال: حواله و رسید جفت در یک تراکنش)
func (s *Service) finalizeTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, res *FinalizeResult, opt finalizeOpts) error {
	// ۱. سند (قفل) و idempotency
	h, err := loadHeader(ctx, tx, tenantID, id, true)
	if err != nil {
		return err
	}
	switch h.Status {
	case domain.TxFinalized:
		res.AlreadyFinalized, res.VoucherID, res.TotalCost = true, h.VoucherID, h.TotalCost
		return nil
	case domain.TxCancelled:
		return apperror.New("TRANSACTION_CANCELLED", "سند باطل شده است", 409)
	}
	typ, err := loadType(ctx, tx, h.TypeID)
	if err != nil {
		return err
	}
	if !typ.IsActive {
		return bad("TRANSACTION_TYPE_INACTIVE", "نوع عملیات «"+typ.Title+"» غیرفعال است")
	}
	// The warehouse owns its sale policy. This also covers invoices and store
	// sales that create their inventory issue through different callers.
	if typ.Direction == domain.DirectionIssue && strings.Contains(typ.Code, "SALE") {
		var saleBlocked bool
		if err := tx.QueryRow(ctx, `SELECT sale_blocked FROM warehouses WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, h.WarehouseID).Scan(&saleBlocked); err != nil {
			return err
		}
		if saleBlocked {
			return apperror.New("WAREHOUSE_SALE_BLOCKED", "فروش از انبار معیوب یا قرنطینه مجاز نیست", 409)
		}
	}
	if typ.Code == "INV_I_TRANSFER" {
		var sourceBlocked, destinationBlocked bool
		if err := tx.QueryRow(ctx, `SELECT sale_blocked FROM warehouses WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, h.WarehouseID).Scan(&sourceBlocked); err != nil {
			return err
		}
		if sourceBlocked && h.DestinationWarehouseID != nil {
			if err := tx.QueryRow(ctx, `SELECT sale_blocked FROM warehouses WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, *h.DestinationWarehouseID).Scan(&destinationBlocked); err != nil {
				return err
			}
			if !destinationBlocked {
				return apperror.New("QUARANTINE_TRANSFER_BLOCKED", "انتقال موجودی قرنطینه به انبار قابل فروش مجاز نیست", 409)
			}
		}
	}
	lines, err := loadLines(ctx, tx, id)
	if err != nil {
		return err
	}
	// ۲–۶. اعتبارسنجی دوباره با وضعیت فعلی (انبار، گونه، واحد، مقدار، ردیابی)
	in := &domain.SaveTransactionInput{TypeID: h.TypeID, WarehouseID: h.WarehouseID, DestinationWarehouseID: h.DestinationWarehouseID, DocumentDate: h.DocumentDate,
		Description: h.Description, CounterpartyDetailID: h.CounterpartyDetailID, ProjectDetailID: h.ProjectDetailID,
		CostCenterID: h.CostCenterID}
	for _, l := range lines {
		u := l.UnitID
		in.Lines = append(in.Lines, domain.TransactionLineInput{VariantID: l.VariantID, UnitID: &u, Quantity: l.Quantity, UnitCost: l.UnitCost,
			BatchNumber: l.BatchNumber, ProductionDate: l.ProductionDate, ExpirationDate: l.ExpirationDate, BatchID: l.BatchID,
			Serials: l.Serials, Description: l.Description, CostSourceLineID: l.CostSourceLineID,
			ReceiptSpecificationValues: l.ReceiptSpecificationValues, ReceiptSpecificationDefinitions: l.ReceiptSpecificationDefinitions})
	}
	p, err := s.prepare(ctx, tx, tenantID, in, true)
	if err != nil {
		return err
	}
	for i, l := range p.lines {
		l.ID = lines[i].ID
	}
	receipt := typ.Direction == domain.DirectionReceipt

	// Reservation providers acquire their source locks before stock row locks,
	// matching the order used by checkout/sale and preventing lock inversion.
	if !receipt && opt.respectReservations {
		if err := s.guardReservations(ctx, tx, tenantID, h.WarehouseID, p.lines); err != nil {
			return err
		}
	}
	// ۷–۸. قفل موجودی (ترتیب ثابت) و محاسبه‌ی بها
	if err := ensureNotCounting(ctx, tx, tenantID, h.WarehouseID); err != nil {
		return err
	}
	state, err := lockStock(ctx, tx, tenantID, h.WarehouseID, p.lines)
	if err != nil {
		return err
	}
	allowNegative := opt.allowNegative
	if !allowNegative {
		_ = tx.QueryRow(ctx, `SELECT COALESCE((SELECT allow_negative_stock FROM inventory_settings WHERE tenant_id = $1), FALSE)`, tenantID).Scan(&allowNegative)
	}
	if err := s.resolveBatches(ctx, tx, tenantID, h.WarehouseID, receipt, p.lines); err != nil {
		return err
	}
	mb := &pgx.Batch{}
	totalCost := decimal.Zero
	for _, l := range p.lines {
		st := state[l.VariantID]
		var unitCostBase decimal.Decimal
		srcCost, hasSrc, err := sourceUnitCost(ctx, tx, tenantID, l)
		if err != nil {
			return err
		}
		if receipt {
			if t, ok := opt.lineTotals[l.LineNo]; ok {
				l.TotalCost = t
			}
			if hasSrc { // بهای حرکت اصلی (مثلاً بهای حواله‌ی فروش برای برگشت از فروش)
				l.TotalCost = srcCost.Mul(l.BaseQuantity).Round(4)
				l.UnitCost = srcCost.Mul(l.ConversionFactor).Round(4)
			}
			unitCostBase = l.TotalCost.Div(l.BaseQuantity).Round(6)
			st.qty, st.value = st.qty.Add(l.BaseQuantity), st.value.Add(l.TotalCost)
		} else if hasSrc { // خروج با بهای حرکت اصلی (مثلاً بهای رسید خرید برای برگشت از خرید)
			if !allowNegative && st.qty.LessThan(l.BaseQuantity) {
				return apperror.New("INSUFFICIENT_STOCK", fmt.Sprintf("ردیف %d: موجودی کافی نیست — موجود %s، درخواست %s (به واحد اصلی)",
					l.LineNo, st.qty.String(), l.BaseQuantity.String()), 409)
			}
			unitCostBase = srcCost.Round(6)
			l.TotalCost = srcCost.Mul(l.BaseQuantity).Round(4)
			l.UnitCost = srcCost.Mul(l.ConversionFactor).Round(4)
			st.qty, st.value = st.qty.Sub(l.BaseQuantity), st.value.Sub(l.TotalCost)
		} else {
			if !allowNegative && st.qty.LessThan(l.BaseQuantity) {
				return apperror.New("INSUFFICIENT_STOCK", fmt.Sprintf("ردیف %d: موجودی کافی نیست — موجود %s، درخواست %s (به واحد اصلی)",
					l.LineNo, st.qty.String(), l.BaseQuantity.String()), 409)
			}
			avg, err := issueAverage(ctx, tx, tenantID, h.WarehouseID, l.VariantID, st.qty, st.value)
			if err != nil {
				return err
			}
			unitCostBase = avg.Round(6)
			l.TotalCost = avg.Mul(l.BaseQuantity).Round(4)
			l.UnitCost = avg.Mul(l.ConversionFactor).Round(4)
			// آخرین خروج کل موجودی: ارزش دقیقاً صفر شود (بدون پسماند گرد کردن)
			if st.qty.Equal(l.BaseQuantity) {
				l.TotalCost = st.value
			}
			st.qty, st.value = st.qty.Sub(l.BaseQuantity), st.value.Sub(l.TotalCost)
		}
		totalCost = totalCost.Add(l.TotalCost)
		avgAfter := decimal.Zero
		if !st.qty.IsZero() { // موجودی منفی هم میانگین دارد (ارزش و مقدار هر دو منفی)
			avgAfter = st.value.Div(st.qty).Round(6)
		}
		// قرارداد جدول حرکت: مقدار خروج منفی، بها همیشه مثبت (جهت از نوع حرکت)
		mtype, mqty := "in", l.BaseQuantity
		if !receipt {
			mtype, mqty = "out", l.BaseQuantity.Neg()
		}
		// ۹. حرکت انبار
		mb.Queue(`INSERT INTO stock_movements (tenant_id, transaction_id, transaction_line_id, movement_type, movement_date, variant_id,
		          warehouse_id, quantity, unit_cost, total_cost, balance_after_qty, balance_after_value, avg_cost_after, batch_id)
		          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			tenantID, id, l.ID, mtype, h.DocumentDate, l.VariantID, h.WarehouseID, mqty, unitCostBase, l.TotalCost,
			st.qty, st.value, avgAfter, l.BatchID)
		mb.Queue(`UPDATE inventory_transaction_lines SET unit_cost = $2, total_cost = $3, batch_id = $4 WHERE id = $1`,
			l.ID, l.UnitCost, l.TotalCost, l.BatchID)
	}
	for vid, st := range state {
		avg := decimal.Zero
		if st.qty.IsPositive() {
			avg = st.value.Div(st.qty).Round(6)
		}
		mb.Queue(`UPDATE stock_items SET quantity = $4, total_value = $5, avg_cost = $6, updated_at = NOW()
		          WHERE tenant_id = $1 AND warehouse_id = $2 AND variant_id = $3`, tenantID, h.WarehouseID, vid, st.qty, st.value, avg)
	}
	if err := tx.SendBatch(ctx, mb).Close(); err != nil {
		return err
	}
	if err := s.applySerials(ctx, tx, tenantID, h.WarehouseID, receipt, opt.transferIn || opt.reactivateSerials, opt.reactivateSerials, p.lines); err != nil {
		return err
	}
	res.TotalCost = totalCost

	// ۱۰–۱۲. درخواست ثبت از روی نگاشت و قرارداد، و موتور در همین تراکنش
	var voucherID *uuid.UUID
	if typ.RequiresAccounting {
		req, err := buildPostingRequest(ctx, tx, tenantID, typ, h, p.qty, totalCost)
		if err != nil {
			return err
		}
		r, err := s.poster.Post(ctx, tx, tenantID, userID, req)
		if err != nil {
			return err // خطای حسابداری ← بازگشت کل عملیات انبار
		}
		voucherID, res.VoucherNumber = &r.VoucherID, fmt.Sprint(r.DocumentNumber)
		res.VoucherID = voucherID
	}
	if _, err := tx.Exec(ctx, `
		UPDATE inventory_transactions SET status = 'finalized', total_quantity = $3, total_cost = $4, voucher_id = $5,
		       finalized_at = NOW(), finalized_by = $6, updated_at = NOW(), updated_by = $6
		 WHERE id = $1 AND tenant_id = $2`, id, tenantID, p.qty, totalCost, voucherID, userID); err != nil {
		return err
	}
	if typ.RequiresDestinationWarehouse {
		return s.transferReceipt(ctx, tx, tenantID, userID, h, typ, p.lines)
	}
	return nil
}

// Cancel — ابطال سند قطعی، اتمی: حرکت‌های معکوس با بهای اصلی همان سند
// (ارزش دقیقاً برمی‌گردد)، بازگرداندن بچ و سریال، و لغو ثبت سند حسابداری.
// سند حسابداریِ قطعی‌شده ← رد (اصلاح با سند اصلاحی). ابطال تکراری بی‌اثر است.
func (s *Service) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return bad("CANCEL_REASON_REQUIRED", "دلیل ابطال را بنویسید")
	}
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var system bool
		if err := tx.QueryRow(ctx, `SELECT t.is_system FROM inventory_transactions x JOIN inventory_transaction_types t ON t.id = x.transaction_type_id
		                            WHERE x.id = $1 AND x.tenant_id = $2`, id, tenantID).Scan(&system); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := guardForeignSource(ctx, tx, tenantID, id); err != nil {
			return err
		}
		if system {
			return apperror.New("CANCEL_VIA_TRANSFER", "این رسیدِ انتقال است؛ حواله‌ی انتقال را باطل کنید تا هر دو با هم باطل شوند", 409)
		}
		return s.cancelTx(ctx, tx, tenantID, userID, id, reason, cancelOpts{})
	}))
}

// cancelOpts — حالت‌های داخلی ابطال
type cancelOpts struct {
	transferIn  bool // رسید جفت انتقال: سریال‌ها به حالت «در راه» برمی‌گردند
	keepVoucher bool // ویرایش سند قطعی: سند حسابداری لغو نمی‌شود؛ ثبت مجدد آن را در جا به‌روز می‌کند
	transient   bool // ویرایش: منفی شدن موقت مجاز؛ کنترل روی وضعیت نهایی
}

// cancelTx — ابطال در تراکنش فراخوان
func (s *Service) cancelTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, reason string, opt cancelOpts) error {
	transferIn := opt.transferIn
	h, err := loadHeader(ctx, tx, tenantID, id, true)
	if err != nil {
		return err
	}
	switch h.Status {
	case domain.TxCancelled:
		return nil
	case domain.TxDraft:
		return apperror.New("NOT_FINALIZED", "سند پیش‌نویس ابطال نمی‌شود؛ حذفش کنید", 409)
	}
	// انتقال: اول رسید مقصد (موجودی مقصد را لازم دارد)، بعد همین حواله
	if h.PairedTransactionID != nil && h.Direction == domain.DirectionIssue {
		if err := s.cancelTx(ctx, tx, tenantID, userID, *h.PairedTransactionID, reason, cancelOpts{transferIn: true, keepVoucher: opt.keepVoucher, transient: opt.transient}); err != nil {
			return err
		}
	}
	typ, err := loadType(ctx, tx, h.TypeID)
	if err != nil {
		return err
	}
	lines, err := loadLines(ctx, tx, id)
	if err != nil {
		return err
	}
	receipt := h.Direction == domain.DirectionReceipt
	if err := ensureNotCounting(ctx, tx, tenantID, h.WarehouseID); err != nil {
		return err
	}
	state, err := lockStock(ctx, tx, tenantID, h.WarehouseID, lines)
	if err != nil {
		return err
	}
	var allowNegative bool
	_ = tx.QueryRow(ctx, `SELECT COALESCE((SELECT allow_negative_stock FROM inventory_settings WHERE tenant_id = $1), FALSE)`, tenantID).Scan(&allowNegative)
	// ابطال رسید = خروج: بچ باید هنوز موجودی داشته باشد
	if receipt {
		if err := s.resolveBatches(ctx, tx, tenantID, h.WarehouseID, false, lines); err != nil && !opt.transient {
			return err
		}
	}
	mb := &pgx.Batch{}
	for _, l := range lines {
		st := state[l.VariantID]
		mtype, mqty := "out", l.BaseQuantity.Neg()
		if receipt {
			if !allowNegative && !opt.transient && st.qty.LessThan(l.BaseQuantity) {
				return apperror.New("INSUFFICIENT_STOCK", fmt.Sprintf("ردیف %d: کالای این رسید دیگر به این مقدار در انبار نیست؛ ابطال ممکن نیست", l.LineNo), 409)
			}
			st.qty, st.value = st.qty.Sub(l.BaseQuantity), st.value.Sub(l.TotalCost)
		} else {
			mtype, mqty = "in", l.BaseQuantity
			st.qty, st.value = st.qty.Add(l.BaseQuantity), st.value.Add(l.TotalCost)
		}
		avgAfter := decimal.Zero
		if !st.qty.IsZero() { // موجودی منفی هم میانگین دارد (ارزش و مقدار هر دو منفی)
			avgAfter = st.value.Div(st.qty).Round(6)
		}
		mb.Queue(`INSERT INTO stock_movements (tenant_id, transaction_id, transaction_line_id, movement_type, movement_date, variant_id,
		          warehouse_id, quantity, unit_cost, total_cost, balance_after_qty, balance_after_value, avg_cost_after, batch_id)
		          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
			tenantID, id, l.ID, mtype, h.DocumentDate, l.VariantID, h.WarehouseID, mqty,
			l.TotalCost.Div(l.BaseQuantity).Round(6), l.TotalCost, st.qty, st.value, avgAfter, l.BatchID)
	}
	for vid, st := range state {
		avg := decimal.Zero
		if st.qty.IsPositive() {
			avg = st.value.Div(st.qty).Round(6)
		}
		mb.Queue(`UPDATE stock_items SET quantity = $4, total_value = $5, avg_cost = $6, updated_at = NOW()
		          WHERE tenant_id = $1 AND warehouse_id = $2 AND variant_id = $3`, tenantID, h.WarehouseID, vid, st.qty, st.value, avg)
	}
	if err := tx.SendBatch(ctx, mb).Close(); err != nil {
		return err
	}
	// سریال‌ها: ابطال رسید ← حذف (باید هنوز موجود و در این انبار باشند)؛ ابطال حواله ← بازگشت به انبار
	for _, l := range lines {
		if len(l.Serials) == 0 {
			continue
		}
		var tag pgconn.CommandTag
		if receipt && transferIn {
			tag, err = tx.Exec(ctx, `UPDATE inventory_serials SET status = 'issued', warehouse_id = NULL, updated_at = NOW()
			                          WHERE tenant_id = $1 AND variant_id = $2 AND warehouse_id = $3 AND status = 'available' AND serial_number = ANY($4)`,
				tenantID, l.VariantID, h.WarehouseID, l.Serials)
		} else if receipt {
			tag, err = tx.Exec(ctx, `WITH restored AS(
 UPDATE inventory_serials x SET status='issued',warehouse_id=NULL,updated_at=now()
 WHERE x.tenant_id=$1 AND x.variant_id=$2 AND x.warehouse_id=$3 AND x.status='available'AND x.serial_number=ANY($4)
 AND EXISTS(SELECT 1 FROM inventory_transaction_line_serials s WHERE s.line_id=$5 AND s.serial_number=x.serial_number AND s.reactivated)RETURNING x.id),
 removed AS(DELETE FROM inventory_serials x WHERE x.tenant_id=$1 AND x.variant_id=$2 AND x.warehouse_id=$3 AND x.status='available'AND x.serial_number=ANY($4)
 AND NOT EXISTS(SELECT 1 FROM inventory_transaction_line_serials s WHERE s.line_id=$5 AND s.serial_number=x.serial_number AND s.reactivated)RETURNING x.id)
 SELECT 1 FROM restored UNION ALL SELECT 1 FROM removed`, tenantID, l.VariantID, h.WarehouseID, l.Serials, l.ID)
		} else {
			tag, err = tx.Exec(ctx, `UPDATE inventory_serials SET status = 'available', warehouse_id = $3, updated_at = NOW()
			                          WHERE tenant_id = $1 AND variant_id = $2 AND status = 'issued' AND serial_number = ANY($4)`,
				tenantID, l.VariantID, h.WarehouseID, l.Serials)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(l.Serials)) {
			return apperror.New("SERIAL_NOT_AVAILABLE", fmt.Sprintf("ردیف %d: وضعیت بعضی شماره سریال‌ها از زمان ثبت تغییر کرده؛ ابطال ممکن نیست", l.LineNo), 409)
		}
	}
	if h.VoucherID != nil && !opt.keepVoucher {
		if err := s.poster.Unpost(ctx, tx, tenantID, userID, domain.SourceModuleInventory, typ.Code, id.String(), "ابطال سند انبار: "+reason); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE inventory_transactions SET status = 'cancelled', cancelled_at = NOW(), cancelled_by = $3, cancel_reason = $4,
	                       updated_at = NOW(), updated_by = $3 WHERE id = $1 AND tenant_id = $2`, id, tenantID, userID, reason)
	return err
}

// transferReceipt — رسید جفت انتقال در انبار مقصد، در همان تراکنش حواله:
// همان کالا، واحد و مقدار، همان بچ، سریال‌ها جابه‌جا، و بهای هر ردیف دقیقاً
// همان بهای خروج (ارزش منتقل می‌شود؛ گرد کردن آن را عوض نمی‌کند).
func (s *Service) transferReceipt(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, h *domain.Transaction, typ *domain.TransactionType,
	lines []*domain.TransactionLine) error {
	var num int
	if err := tx.QueryRow(ctx, `
		INSERT INTO inv_transaction_sequences (tenant_id, fiscal_year_id, direction, last_number) VALUES ($1, $2, 'receipt', 1)
		ON CONFLICT (tenant_id, fiscal_year_id, direction) DO UPDATE SET last_number = inv_transaction_sequences.last_number + 1
		RETURNING last_number`, tenantID, h.FiscalYearID).Scan(&num); err != nil {
		return err
	}
	var srcName string
	_ = tx.QueryRow(ctx, `SELECT name FROM warehouses WHERE id = $1`, h.WarehouseID).Scan(&srcName)
	var rid uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO inventory_transactions (tenant_id, fiscal_year_id, transaction_type_id, direction, transaction_number, warehouse_id,
		       document_date, description, paired_transaction_id, created_by, updated_by)
		VALUES ($1, $2, $3, 'receipt', $4, $5, $6, $7, $8, $9, $9) RETURNING id`,
		tenantID, h.FiscalYearID, *typ.PairedReceiptTypeID, num, *h.DestinationWarehouseID, h.DocumentDate,
		fmt.Sprintf("انتقال از انبار %s — حواله %d", srcName, h.Number), h.ID, userID).Scan(&rid); err != nil {
		return err
	}
	totals := map[int]decimal.Decimal{}
	copies := make([]*domain.TransactionLine, 0, len(lines))
	for _, l := range lines {
		c := *l
		c.Serials = append([]string{}, l.Serials...)
		if l.BatchID != nil { // همان بچ در مقصد
			if err := tx.QueryRow(ctx, `SELECT batch_number, production_date, expiration_date FROM inventory_batches WHERE id = $1`, *l.BatchID).
				Scan(&c.BatchNumber, &c.ProductionDate, &c.ExpirationDate); err != nil {
				return err
			}
		}
		c.BatchID = nil
		totals[c.LineNo] = l.TotalCost
		copies = append(copies, &c)
	}
	if err := insertLines(ctx, tx, rid, copies); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE inventory_transactions SET paired_transaction_id = $2 WHERE id = $1`, h.ID, rid); err != nil {
		return err
	}
	return s.finalizeTx(ctx, tx, tenantID, userID, rid, &FinalizeResult{}, finalizeOpts{transferIn: true, lineTotals: totals})
}

// lockStock — ردیف‌های موجودی گونه‌های سند در این انبار، قفل‌شده به ترتیب
// شناسه (ترتیب ثابت ← بدون deadlock بین دو قطعی‌سازی هم‌زمان)
func lockStock(ctx context.Context, tx pgx.Tx, tenantID, warehouseID uuid.UUID, lines []*domain.TransactionLine) (map[uuid.UUID]*stockState, error) {
	set := map[uuid.UUID]bool{}
	for _, l := range lines {
		set[l.VariantID] = true
	}
	ids := make([]uuid.UUID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_items (tenant_id, variant_id, warehouse_id, quantity, avg_cost, total_value)
		SELECT $1, v, $2, 0, 0, 0 FROM unnest($3::uuid[]) v
		ON CONFLICT (tenant_id, variant_id, warehouse_id) DO NOTHING`, tenantID, warehouseID, ids); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT variant_id, quantity, total_value FROM stock_items
		 WHERE tenant_id = $1 AND warehouse_id = $2 AND variant_id = ANY($3)
		 ORDER BY variant_id FOR UPDATE`, tenantID, warehouseID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]*stockState{}
	for rows.Next() {
		var vid uuid.UUID
		st := &stockState{}
		if err := rows.Scan(&vid, &st.qty, &st.value); err != nil {
			return nil, err
		}
		out[vid] = st
	}
	return out, rows.Err()
}

// resolveBatches — رسید: بچ را پیدا یا بساز؛ حواله: بچ باید مال همین گونه
// باشد و در این انبار به اندازه‌ی کافی موجودی داشته باشد (مجموع حرکت‌ها)
func (s *Service) resolveBatches(ctx context.Context, tx pgx.Tx, tenantID, warehouseID uuid.UUID, receipt bool, lines []*domain.TransactionLine) error {
	need := map[uuid.UUID]decimal.Decimal{}
	for _, l := range lines {
		if l.TrackingType != domain.TrackingBatch {
			continue
		}
		if receipt {
			if err := tx.QueryRow(ctx, `
				INSERT INTO inventory_batches (tenant_id, variant_id, batch_number, production_date, expiration_date)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (variant_id, batch_number) DO UPDATE SET batch_number = EXCLUDED.batch_number
				RETURNING id`, tenantID, l.VariantID, l.BatchNumber, l.ProductionDate, l.ExpirationDate).Scan(&l.BatchID); err != nil {
				return err
			}
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inventory_batches WHERE id = $1 AND variant_id = $2 AND tenant_id = $3)`,
			*l.BatchID, l.VariantID, tenantID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return bad("INVALID_BATCH", fmt.Sprintf("ردیف %d: بچ مال این کالا نیست", l.LineNo))
		}
		need[*l.BatchID] = need[*l.BatchID].Add(l.BaseQuantity)
	}
	if len(need) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(need))
	for id := range need {
		ids = append(ids, id)
	}
	rows, err := tx.Query(ctx, `
		SELECT b, COALESCE((SELECT SUM(m.quantity) FROM stock_movements m WHERE m.batch_id = b AND m.warehouse_id = $2), 0)
		  FROM unnest($1::uuid[]) b`, ids, warehouseID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var avail decimal.Decimal
		if err := rows.Scan(&id, &avail); err != nil {
			return err
		}
		if avail.LessThan(need[id]) {
			return apperror.New("INSUFFICIENT_BATCH_STOCK", fmt.Sprintf("موجودی بچ کافی نیست — موجود %s، درخواست %s", avail, need[id]), 409)
		}
	}
	return rows.Err()
}

// applySerials — رسید: سریال‌ها ثبت (یکتا در شرکت)؛ حواله: سریال‌ها باید
// «موجود» و در همین انبار باشند، سپس «خارج‌شده»
func (s *Service) applySerials(ctx context.Context, tx pgx.Tx, tenantID, warehouseID uuid.UUID, receipt, transferIn, upsert bool, lines []*domain.TransactionLine) error {
	for _, l := range lines {
		if l.TrackingType != domain.TrackingSerial || len(l.Serials) == 0 {
			continue
		}
		if receipt && upsert {
			if _, err := tx.Exec(ctx, `UPDATE inventory_transaction_line_serials s SET reactivated=true FROM inventory_serials existing WHERE s.line_id=$1 AND existing.tenant_id=$2 AND existing.variant_id=$3 AND existing.serial_number=s.serial_number AND existing.status='issued'`, l.ID, tenantID, l.VariantID); err != nil {
				return err
			}
			// انبارگردانی: سریال یافت‌شده؛ اگر نیست ثبت، اگر خارج‌شده بود دوباره موجود.
			// سریالی که همین حالا در انبار دیگری «موجود» است، دو جا نمی‌تواند باشد ← خطا
			if _, err := tx.Exec(ctx, `INSERT INTO inventory_serials (tenant_id, variant_id, serial_number, status, warehouse_id)
			                          SELECT $1, $2, unnest($3::text[]), 'issued', NULL ON CONFLICT (tenant_id, serial_number) DO NOTHING`,
				tenantID, l.VariantID, l.Serials); err != nil {
				return err
			}
		}
		if receipt && transferIn {
			// انتقال (و انبارگردانی): سریال‌های «خارج‌شده» در این انبار موجود می‌شوند
			tag, err := tx.Exec(ctx, `UPDATE inventory_serials SET status = 'available', warehouse_id = $3, updated_at = NOW()
			                          WHERE tenant_id = $1 AND variant_id = $2 AND status = 'issued' AND serial_number = ANY($4)`,
				tenantID, l.VariantID, warehouseID, l.Serials)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != int64(len(l.Serials)) {
				return apperror.New("SERIAL_NOT_AVAILABLE", fmt.Sprintf("ردیف %d: سریال‌های انتقال در وضعیت مورد انتظار نیستند", l.LineNo), 409)
			}
			continue
		}
		if receipt {
			if _, err := tx.Exec(ctx, `INSERT INTO inventory_serials (tenant_id, variant_id, serial_number, status, warehouse_id)
			                          SELECT $1, $2, unnest($3::text[]), 'available', $4`, tenantID, l.VariantID, l.Serials, warehouseID); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23505" {
					return apperror.New("DUPLICATE_SERIAL", fmt.Sprintf("ردیف %d: شماره سریال قبلاً ثبت شده است", l.LineNo), 409)
				}
				return err
			}
			continue
		}
		tag, err := tx.Exec(ctx, `
			UPDATE inventory_serials SET status = 'issued', warehouse_id = NULL, updated_at = NOW()
			 WHERE tenant_id = $1 AND variant_id = $2 AND warehouse_id = $3 AND status = 'available' AND serial_number = ANY($4)`,
			tenantID, l.VariantID, warehouseID, l.Serials)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(l.Serials)) {
			return apperror.New("SERIAL_NOT_AVAILABLE", fmt.Sprintf("ردیف %d: بعضی شماره سریال‌ها در این انبار موجود نیستند", l.LineNo), 409)
		}
	}
	return nil
}

// buildPostingRequest — از نوع عملیات ← نوع سند حسابداری، و از نگاشت ← مقادیر
// قرارداد. هیچ switch روی نوع سند؛ فقط منبع مقدار (فهرست بسته).
func buildPostingRequest(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, typ *domain.TransactionType, h *domain.Transaction,
	totalQty, totalCost decimal.Decimal) (*pc.Request, error) {
	if typ.AccountingDocumentCode == "" {
		return nil, apperror.New("ACCOUNTING_TYPE_NOT_SET", "برای نوع «"+typ.Title+"» نوع سند حسابداری تعیین نشده است", 409)
	}
	rows, err := tx.Query(ctx, `
		SELECT f.key, f.field_type, m.value_source
		  FROM inventory_accounting_mappings m JOIN posting_field_definitions f ON f.id = m.posting_field_id
		 WHERE m.transaction_type_id = $1 AND m.is_active`, typ.ID)
	if err != nil {
		return nil, err
	}
	type mp struct {
		key, ftype string
		src        domain.ValueSource
	}
	var maps []mp
	for rows.Next() {
		var x mp
		if err := rows.Scan(&x.key, &x.ftype, &x.src); err != nil {
			rows.Close()
			return nil, err
		}
		maps = append(maps, x)
	}
	rows.Close()
	req := &pc.Request{
		DocumentTypeCode: typ.AccountingDocumentCode, DocumentDate: h.DocumentDate,
		SourceModule: domain.SourceModuleInventory, SourceDocumentType: typ.Code, SourceDocumentID: h.ID.String(), SourceRevision: int64(h.Revision),
		SourceDocumentNumber: fmt.Sprintf("%s-%d", map[domain.Direction]string{domain.DirectionReceipt: "R", domain.DirectionIssue: "I"}[h.Direction], h.Number),
		ExtraDescription:     h.Description,
		Amounts:              map[string]decimal.Decimal{}, Details: map[string]uuid.UUID{},
		Metadata: map[string]string{"inventory_type": typ.Title},
	}
	for _, m := range maps {
		if m.src.IsAmount() {
			v := totalCost
			if m.src == domain.SourceDocumentTotalQuantity {
				v = totalQty
			}
			req.Amounts[m.key] = v
			continue
		}
		var detail *uuid.UUID
		switch m.src {
		case domain.SourceCounterpartyDetail:
			detail = h.CounterpartyDetailID
		case domain.SourceProjectDetail:
			detail = h.ProjectDetailID
		case domain.SourceCostCenterDetail:
			if h.CostCenterID != nil {
				if err := tx.QueryRow(ctx, `SELECT accounting_detail_id FROM cost_centers WHERE id = $1 AND tenant_id = $2`, *h.CostCenterID, tenantID).Scan(&detail); err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, err
				}
			}
		case domain.SourceWarehouseDetail:
			if err := tx.QueryRow(ctx, `SELECT accounting_detail_id FROM warehouses WHERE id = $1`, h.WarehouseID).Scan(&detail); err != nil {
				return nil, err
			}
		}
		// نبودِ تفصیلی را موتور با خطای دقیق قرارداد (REQUIRED_DETAIL_MISSING) رد می‌کند
		if detail != nil {
			req.Details[m.key] = *detail
		}
	}
	return req, nil
}

// ═══════════════════════════════════════════════════════════════════════
// خواندن
// ═══════════════════════════════════════════════════════════════════════

func loadHeader(ctx context.Context, q pgx.Tx, tenantID, id uuid.UUID, lock bool) (*domain.Transaction, error) {
	h := &domain.Transaction{}
	sql := `SELECT id, tenant_id, fiscal_year_id, transaction_type_id, direction, transaction_number, warehouse_id, document_date, status,
	               description, counterparty_detail_id, project_detail_id, total_quantity, total_cost, voucher_id,
	               destination_warehouse_id, paired_transaction_id, cost_center_id, revision, source_module
	          FROM inventory_transactions WHERE id = $1 AND tenant_id = $2`
	if lock {
		sql += " FOR UPDATE"
	}
	err := q.QueryRow(ctx, sql, id, tenantID).Scan(&h.ID, &h.TenantID, &h.FiscalYearID, &h.TypeID, &h.Direction, &h.Number, &h.WarehouseID,
		&h.DocumentDate, &h.Status, &h.Description, &h.CounterpartyDetailID, &h.ProjectDetailID, &h.TotalQuantity, &h.TotalCost, &h.VoucherID,
		&h.DestinationWarehouseID, &h.PairedTransactionID, &h.CostCenterID, &h.Revision, &h.SourceModule)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TRANSACTION_NOT_FOUND", "سند انبار یافت نشد", 404)
	}
	h.IsManual = h.SourceModule == nil
	return h, err
}

// loadLines — ردیف‌ها و سریال‌ها با دو کوئری (نه N+1)
func loadLines(ctx context.Context, q pgx.Tx, txID uuid.UUID) ([]*domain.TransactionLine, error) {
	rows, err := q.Query(ctx, `
		SELECT l.id, l.line_no, l.variant_id, l.unit_id, l.conversion_factor, l.quantity, l.base_quantity, l.unit_cost, l.total_cost,
		       COALESCE(l.batch_number, ''), l.production_date, l.expiration_date, l.batch_id, l.description, l.cost_source_line_id,
		       l.receipt_specification_values, l.receipt_specification_definitions,
		       COALESCE(c.code, ''), COALESCE(c.display_name, ''), COALESCE(u.name, ''), COALESCE(c.tracking_type, 'none')
		  FROM inventory_transaction_lines l
		  LEFT JOIN variant_catalog c ON c.variant_id = l.variant_id
		  LEFT JOIN units u ON u.id = l.unit_id
		 WHERE l.transaction_id = $1 ORDER BY l.line_no`, txID)
	if err != nil {
		return nil, err
	}
	var out []*domain.TransactionLine
	byID := map[uuid.UUID]*domain.TransactionLine{}
	for rows.Next() {
		l := &domain.TransactionLine{}
		if err := rows.Scan(&l.ID, &l.LineNo, &l.VariantID, &l.UnitID, &l.ConversionFactor, &l.Quantity, &l.BaseQuantity, &l.UnitCost, &l.TotalCost,
			&l.BatchNumber, &l.ProductionDate, &l.ExpirationDate, &l.BatchID, &l.Description, &l.CostSourceLineID,
			&l.ReceiptSpecificationValues, &l.ReceiptSpecificationDefinitions,
			&l.ProductCode, &l.ProductName, &l.UnitName, &l.TrackingType); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, l)
		byID[l.ID] = l
	}
	rows.Close()
	srows, err := q.Query(ctx, `SELECT s.line_id, s.serial_number FROM inventory_transaction_line_serials s
	                            JOIN inventory_transaction_lines l ON l.id = s.line_id WHERE l.transaction_id = $1 ORDER BY s.serial_number`, txID)
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var lid uuid.UUID
		var sn string
		if err := srows.Scan(&lid, &sn); err != nil {
			return nil, err
		}
		if l := byID[lid]; l != nil {
			l.Serials = append(l.Serials, sn)
		}
	}
	return out, srows.Err()
}

// Get — سند با ردیف‌ها و نام‌های نمایشی
func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Transaction, error) {
	var out *domain.Transaction
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		h, err := loadHeader(ctx, tx, tenantID, id, false)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			SELECT t.code, t.title, w.name, COALESCE((SELECT name FROM warehouses WHERE id = x.destination_warehouse_id), ''),
			       COALESCE((SELECT name FROM tafsili_accounts WHERE id = x.counterparty_detail_id), ''),
			       COALESCE((SELECT name FROM tafsili_accounts WHERE id = x.project_detail_id), ''),
			       COALESCE((SELECT name FROM cost_centers WHERE id = x.cost_center_id), ''),
			       x.finalized_at, x.cancelled_at, COALESCE(x.cancel_reason, ''), x.created_at, x.created_by, x.updated_at
			  FROM inventory_transactions x JOIN inventory_transaction_types t ON t.id = x.transaction_type_id JOIN warehouses w ON w.id = x.warehouse_id
			 WHERE x.id = $1`, id).Scan(&h.TypeCode, &h.TypeTitle, &h.WarehouseName, &h.DestinationWarehouseName, &h.CounterpartyName, &h.ProjectName, &h.CostCenterName,
			&h.FinalizedAt, &h.CancelledAt, &h.CancelReason, &h.CreatedAt, &h.CreatedBy, &h.UpdatedAt); err != nil {
			return err
		}
		h.Lines, err = loadLines(ctx, tx, id)
		out = h
		return err
	})
	return out, wrap(err)
}

// List — فهرست سرصفحه‌ها (بدون ردیف)
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, f domain.TransactionFilter) ([]*domain.Transaction, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	rows, err := s.db.Query(ctx, `
		SELECT x.id, x.direction, x.transaction_number, x.document_date, x.status, x.description, x.total_quantity, x.total_cost,
		       x.voucher_id, t.code, t.title, w.name, x.warehouse_id, x.source_module IS NULL, count(*) OVER ()
		  FROM inventory_transactions x
		  JOIN inventory_transaction_types t ON t.id = x.transaction_type_id
		  JOIN warehouses w ON w.id = x.warehouse_id
		 WHERE x.tenant_id = $1 AND ($2::inv_direction IS NULL OR x.direction = $2) AND ($3::inv_tx_status IS NULL OR x.status = $3)
		   AND ($4::uuid IS NULL OR x.warehouse_id = $4) AND ($5::date IS NULL OR x.document_date >= $5) AND ($6::date IS NULL OR x.document_date <= $6)
		 ORDER BY x.document_date DESC, x.transaction_number DESC
		 LIMIT $7 OFFSET $8`, tenantID, f.Direction, f.Status, f.WarehouseID, f.From, f.To, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*domain.Transaction{}
	var total int64
	for rows.Next() {
		h := &domain.Transaction{TenantID: tenantID}
		if err := rows.Scan(&h.ID, &h.Direction, &h.Number, &h.DocumentDate, &h.Status, &h.Description, &h.TotalQuantity, &h.TotalCost,
			&h.VoucherID, &h.TypeCode, &h.TypeTitle, &h.WarehouseName, &h.WarehouseID, &h.IsManual, &total); err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, h)
	}
	return out, total, rows.Err()
}

// wrap — خطای پایگاه داده ← خطای عمومی؛ خطاهای کسب‌وکار و موتور ثبت دست‌نخورده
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

// TypeID — نوع عملیات فعال با کد (برای انبارگردانی و ورود از اکسل)
func (s *Service) TypeID(ctx context.Context, code string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.db.QueryRow(ctx, `SELECT id FROM inventory_transaction_types WHERE code = $1 AND is_active`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, bad("TRANSACTION_TYPE_NOT_FOUND", "نوع عملیات انبار «"+code+"» تعریف یا فعال نیست")
	}
	return id, wrap(err)
}

// TypeIDInTx reuses the caller's connection. A posting transaction must not
// wait for another pool connection while retrying requests hold row locks.
func (s *Service) TypeIDInTx(ctx context.Context, tx pgx.Tx, code string) (uuid.UUID, error) {
	if tx == nil {
		return s.TypeID(ctx, code)
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM inventory_transaction_types WHERE code=$1 AND is_active`, code).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, bad("TRANSACTION_TYPE_NOT_FOUND", "نوع عملیات انبار تعریف یا فعال نیست")
	}
	return id, wrap(err)
}

// FinalizeDraft — Finalize بدون نتیجه (برای فراخوان‌هایی که فقط موفقیت می‌خواهند)
func (s *Service) FinalizeDraft(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	_, err := s.Finalize(ctx, tenantID, userID, id)
	return err
}

// AvailableBatch — بچ با موجودی‌اش در یک انبار (برای انتخاب در حواله)
type AvailableBatch struct {
	ID             uuid.UUID       `json:"id"`
	BatchNumber    string          `json:"batch_number"`
	ProductionDate *time.Time      `json:"production_date"`
	ExpirationDate *time.Time      `json:"expiration_date"`
	Quantity       decimal.Decimal `json:"quantity"`
}

// AvailableBatches — بچ‌های دارای موجودی یک گونه در یک انبار؛ انقضای نزدیک‌تر اول
func (s *Service) AvailableBatches(ctx context.Context, tenantID, variantID, warehouseID uuid.UUID) ([]AvailableBatch, error) {
	rows, err := s.db.Query(ctx, `
		SELECT b.id, b.batch_number, b.production_date, b.expiration_date, SUM(m.quantity)
		  FROM inventory_batches b JOIN stock_movements m ON m.batch_id = b.id AND m.warehouse_id = $3
		 WHERE b.tenant_id = $1 AND b.variant_id = $2
		 GROUP BY b.id HAVING SUM(m.quantity) > 0
		 ORDER BY b.expiration_date NULLS LAST, b.batch_number`, tenantID, variantID, warehouseID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []AvailableBatch{}
	for rows.Next() {
		var b AvailableBatch
		if err := rows.Scan(&b.ID, &b.BatchNumber, &b.ProductionDate, &b.ExpirationDate, &b.Quantity); err != nil {
			return nil, wrap(err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// issueAverage — بهای میانگین برای خروج (سیاست هزینه‌یابی Inventory، از جمله موجودی منفی):
// مقدار غیرصفر ← ارزش ÷ مقدار (برای موجودی منفی هر دو منفی‌اند و آخرین میانگین می‌ماند)؛
// مقدار صفر ← آخرین میانگین ثبت‌شده‌ی همین کالا در همین انبار، وگرنه در هر انبار؛
// بدون هیچ سابقه‌ی بها ← صفر (بهایی برای استناد وجود ندارد).
func issueAverage(ctx context.Context, tx pgx.Tx, tenantID, warehouseID, variantID uuid.UUID, qty, value decimal.Decimal) (decimal.Decimal, error) {
	if !qty.IsZero() {
		if avg := value.Div(qty); !avg.IsNegative() {
			return avg, nil
		}
	}
	var avg decimal.Decimal
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(
		  (SELECT avg_cost_after FROM stock_movements WHERE tenant_id = $1 AND variant_id = $2 AND warehouse_id = $3 AND avg_cost_after > 0
		    ORDER BY created_at DESC, id DESC LIMIT 1),
		  (SELECT avg_cost_after FROM stock_movements WHERE tenant_id = $1 AND variant_id = $2 AND avg_cost_after > 0
		    ORDER BY created_at DESC, id DESC LIMIT 1), 0)`, tenantID, variantID, warehouseID).Scan(&avg)
	return avg, err
}

// sourceUnitCost — بهای واحد (به واحد اصلی) حرکت ردیف مرجع بها؛ ردیف مرجع باید از همین شرکت و همان کالا باشد
func sourceUnitCost(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, l *domain.TransactionLine) (decimal.Decimal, bool, error) {
	if l.CostSourceLineID == nil {
		return decimal.Zero, false, nil
	}
	var c decimal.Decimal
	err := tx.QueryRow(ctx, `SELECT m.unit_cost FROM stock_movements m WHERE m.transaction_line_id = $1 AND m.tenant_id = $2 AND m.variant_id = $3
	                         ORDER BY m.created_at LIMIT 1`, *l.CostSourceLineID, tenantID, l.VariantID).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		return decimal.Zero, false, apperror.New("COST_SOURCE_INVALID", fmt.Sprintf("ردیف %d: مرجع بهای کالا (حرکت سند اصلی) یافت نشد", l.LineNo), 400)
	}
	return c, err == nil, err
}
