package fixedassets

// اجرای استهلاک: پیش‌نمایش، ثبت گروهی (یک سند برای دوره)، ابطال آخرین اجرا

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type DepreciationLine struct {
	AssetID          uuid.UUID       `json:"asset_id"`
	AssetCode        string          `json:"asset_code"`
	Title            string          `json:"title"`
	CategoryName     string          `json:"category_name"`
	CostCenterName   string          `json:"cost_center_name"`
	From             time.Time       `json:"from"`
	To               time.Time       `json:"to"`
	OpeningBook      decimal.Decimal `json:"opening_book_value"`
	Amount           decimal.Decimal `json:"amount"`
	AccumulatedAfter decimal.Decimal `json:"accumulated_after"`
	ClosingBook      decimal.Decimal `json:"closing_book_value"`

	categoryDetail uuid.UUID
	costCenter     uuid.UUID
	prevThrough    *time.Time
	fully          bool
}

type DepreciationPreview struct {
	From       time.Time           `json:"from"`
	To         time.Time           `json:"to"`
	Lines      []*DepreciationLine `json:"lines"`
	Total      decimal.Decimal     `json:"total"`
	AssetCount int                 `json:"asset_count"`
}

type DepreciationFilter struct {
	CategoryID *uuid.UUID
	LocationID *uuid.UUID
	AssetIDs   []uuid.UUID
}

// openFiscalYear — سال مالی باز در بر گیرنده‌ی بازه (تقویم موازی نمی‌سازیم؛ سال مالی حسابداری)
func openFiscalYear(ctx context.Context, q querier, tenantID uuid.UUID, from, to time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	var status string
	err := q.QueryRow(ctx, `SELECT id, status::text FROM fiscal_years WHERE tenant_id = $1 AND start_date <= $2 AND end_date >= $3 ORDER BY start_date DESC LIMIT 1`,
		tenantID, from, to).Scan(&id, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, bad("NO_FISCAL_YEAR", "تاریخ (یا کل بازه) در یک سال مالی تعریف‌شده نیست")
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	if status != "open" {
		return uuid.Nil, bad("FISCAL_YEAR_CLOSED", "سال مالی این تاریخ بسته است")
	}
	return id, nil
}

// defaultCostCenter — مرکز هزینه‌ی پیش‌فرض برای دارایی بی‌مرکز (هزینه‌ی استهلاک تفصیلی مرکز هزینه می‌خواهد)
func defaultCostCenter(ctx context.Context, q querier, tenantID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `SELECT id FROM tafsili_accounts WHERE tenant_id = $1 AND type_id = 31 AND is_active ORDER BY code LIMIT 1`, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, bad("NO_COST_CENTER", "برای ثبت هزینه‌ی استهلاک، مرکز هزینه‌ی دارایی را تعیین کنید یا یک مرکز هزینه‌ی غیرتولیدی تعریف کنید")
	}
	return id, err
}

type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// computeRun — محاسبه‌ی استهلاک دارایی‌های واجد شرایط؛ lock=true در تراکنش ثبت (قفل ردیف دارایی‌ها)
func computeRun(ctx context.Context, q rowQuerier, tenantID uuid.UUID, from, to time.Time, f DepreciationFilter, lock bool) ([]*DepreciationLine, error) {
	sql := `SELECT a.id, a.asset_code, a.title, c.name, c.accounting_detail_id, a.cost_center_detail_id, COALESCE(cc.name, ''),
	               a.depreciation_method, a.declining_rate, a.useful_life_months, COALESCE(a.depreciation_start_date, a.in_service_date),
	               a.depreciated_through, a.cost, a.accumulated_depreciation, a.accumulated_impairment, a.salvage_value
	          FROM fa_assets a JOIN fa_categories c ON c.id = a.category_id
	          LEFT JOIN tafsili_accounts cc ON cc.id = a.cost_center_detail_id
	         WHERE a.tenant_id = $1 AND a.status = 'active' AND a.depreciation_method <> 'none'
	           AND COALESCE(a.depreciation_start_date, a.in_service_date) <= $2
	           AND (a.depreciated_through IS NULL OR a.depreciated_through < $2)
	           AND ($3::uuid IS NULL OR a.category_id = $3) AND ($4::uuid IS NULL OR a.location_id = $4)
	           AND (cardinality($5::uuid[]) = 0 OR a.id = ANY($5))
	         ORDER BY a.asset_code`
	if lock {
		sql += ` FOR UPDATE OF a`
	}
	ids := f.AssetIDs
	if ids == nil {
		ids = []uuid.UUID{}
	}
	rows, err := q.Query(ctx, sql, tenantID, to, f.CategoryID, f.LocationID, ids)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*DepreciationLine{}
	for rows.Next() {
		var l DepreciationLine
		var in DepreciationInput
		var cc *uuid.UUID
		if err := rows.Scan(&l.AssetID, &l.AssetCode, &l.Title, &l.CategoryName, &l.categoryDetail, &cc, &l.CostCenterName,
			&in.Method, &in.DecliningRate, &in.UsefulLifeMonths, &in.StartDate, &in.Through, &in.Cost, &in.AccumulatedDep, &in.Impairment, &in.Salvage); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		r, ok := Depreciate(in, from, to)
		if !ok {
			continue
		}
		if cc != nil {
			l.costCenter = *cc
		}
		l.prevThrough = in.Through
		l.From, l.To, l.OpeningBook, l.Amount, l.AccumulatedAfter, l.ClosingBook, l.fully = r.From, r.To, r.OpeningBook, r.Amount, r.AccumulatedAfter, r.ClosingBook, r.FullyDepreciated
		out = append(out, &l)
	}
	return out, rows.Err()
}

func validPeriod(from, to time.Time) error {
	if from.IsZero() || to.IsZero() || to.Before(from) {
		return bad("INVALID_PERIOD", "بازه‌ی استهلاک نامعتبر است")
	}
	return nil
}

// PreviewDepreciation — پیش‌نمایش بدون ذخیره
func (s *Service) PreviewDepreciation(ctx context.Context, tenantID uuid.UUID, from, to time.Time, f DepreciationFilter) (*DepreciationPreview, error) {
	from, to = dateOnly(from), dateOnly(to)
	if err := validPeriod(from, to); err != nil {
		return nil, err
	}
	lines, err := computeRun(ctx, s.db, tenantID, from, to, f, false)
	if err != nil {
		return nil, err
	}
	p := &DepreciationPreview{From: from, To: to, Lines: lines, AssetCount: len(lines)}
	for _, l := range lines {
		p.Total = p.Total.Add(l.Amount)
	}
	return p, nil
}

type DepreciationRun struct {
	ID             uuid.UUID       `json:"id"`
	RunNo          string          `json:"run_no"`
	PeriodFrom     time.Time       `json:"period_from"`
	PeriodTo       time.Time       `json:"period_to"`
	Status         string          `json:"status"`
	TotalAmount    decimal.Decimal `json:"total_amount"`
	AssetCount     int             `json:"asset_count"`
	JournalEntryID *uuid.UUID      `json:"journal_entry_id"`
	JournalNumber  *int64          `json:"journal_number"`
	JournalStatus  string          `json:"journal_status"`
	CreatedAt      time.Time       `json:"created_at"`
}

// PostDepreciation — ثبت گروهی: یک سند موقت برای دوره (هزینه به تفکیک مرکز هزینه، انباشته به تفکیک گروه)؛ اتمیک
func (s *Service) PostDepreciation(ctx context.Context, tenantID, userID uuid.UUID, from, to time.Time, f DepreciationFilter, notes string) (*DepreciationRun, error) {
	from, to = dateOnly(from), dateOnly(to)
	if err := validPeriod(from, to); err != nil {
		return nil, err
	}
	var runID uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		id, err := s.postRun(ctx, tx, tenantID, userID, from, to, f, notes)
		runID = id
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetRun(ctx, tenantID, runID)
}

// postRun — در تراکنش فراخوان (اجرای دوره یا استهلاک تا تاریخ واگذاری)
func (s *Service) postRun(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, from, to time.Time, f DepreciationFilter, notes string) (uuid.UUID, error) {
	fy, err := openFiscalYear(ctx, tx, tenantID, from, to)
	if err != nil {
		return uuid.Nil, err
	}
	lines, err := computeRun(ctx, tx, tenantID, from, to, f, true)
	if err != nil {
		return uuid.Nil, err
	}
	if len(lines) == 0 {
		return uuid.Nil, apperror.New("NOTHING_TO_DEPRECIATE", "در این بازه دارایی‌ای برای استهلاک نیست (یا پیش‌تر مستهلک شده است)", 409)
	}
	var fallback uuid.UUID
	for _, l := range lines {
		if l.costCenter == uuid.Nil {
			if fallback == uuid.Nil {
				if fallback, err = defaultCostCenter(ctx, tx, tenantID); err != nil {
					return uuid.Nil, err
				}
			}
			l.costCenter = fallback
		}
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "fa_dep_run:"+tenantID.String()); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	var n int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(substring(run_no FROM 5)::bigint), 0) + 1 FROM fa_depreciation_runs WHERE tenant_id = $1 AND run_no ~ '^DEP-[0-9]+$'`, tenantID).Scan(&n); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	runNo := fmt.Sprintf("DEP-%06d", n)
	total := decimal.Zero
	expense := map[uuid.UUID]decimal.Decimal{}
	accum := map[uuid.UUID]decimal.Decimal{}
	for _, l := range lines {
		total = total.Add(l.Amount)
		expense[l.costCenter] = expense[l.costCenter].Add(l.Amount)
		accum[l.categoryDetail] = accum[l.categoryDetail].Add(l.Amount)
	}
	var runID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO fa_depreciation_runs (tenant_id, run_no, fiscal_year_id, period_from, period_to, total_amount, asset_count, notes, created_by)
	                             VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9) RETURNING id`,
		tenantID, runNo, fy, from, to, total, len(lines), notes, userID).Scan(&runID); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	req := &pc.Request{DocumentTypeCode: "FA_DEPRECIATION", DocumentDate: to, SourceModule: moduleCode, SourceDocumentType: "DEPRECIATION_RUN",
		SourceDocumentID: runID.String(), SourceDocumentNumber: runNo,
		ExtraDescription: fmt.Sprintf("از %s تا %s", from.Format("2006-01-02"), to.Format("2006-01-02")),
		Splits:           map[string][]pc.Split{}}
	for cc, amt := range expense {
		req.Splits["FA_DEPR_EXPENSE"] = append(req.Splits["FA_DEPR_EXPENSE"], pc.Split{Amount: amt, Details: map[string]uuid.UUID{"COSTCENTER_TAFS": cc}})
	}
	for cat, amt := range accum {
		req.Splits["FA_DEPR_ACCUM"] = append(req.Splits["FA_DEPR_ACCUM"], pc.Split{Amount: amt, Details: map[string]uuid.UUID{"FA_CATEGORY_TAFS": cat}})
	}
	res, err := s.poster.Post(ctx, tx, tenantID, userID, req)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE fa_depreciation_runs SET journal_entry_id = $2 WHERE id = $1`, runID, res.VoucherID); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	for _, l := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO fa_depreciation_lines (tenant_id, run_id, asset_id, period_from, period_to, opening_book_value, amount,
		                            accumulated_after, closing_book_value, cost_center_detail_id, category_detail_id, prev_depreciated_through)
		                           VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			tenantID, runID, l.AssetID, l.From, l.To, l.OpeningBook, l.Amount, l.AccumulatedAfter, l.ClosingBook, l.costCenter, l.categoryDetail, l.prevThrough); err != nil {
			return uuid.Nil, uniqueErr(err, "استهلاک این دوره برای یکی از دارایی‌ها پیش‌تر ثبت شده است")
		}
		status := StatusActive
		if l.fully {
			status = StatusFullyDepreciated
		}
		if _, err := tx.Exec(ctx, `UPDATE fa_assets SET accumulated_depreciation = $2, depreciated_through = $3, status = $4, updated_at = NOW() WHERE id = $1`,
			l.AssetID, l.AccumulatedAfter, l.To, status); err != nil {
			return uuid.Nil, apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fa_asset_events (tenant_id, asset_id, event_type, event_date, acc_dep_delta, book_value_after,
		                            depreciation_run_id, journal_entry_id, description, created_by)
		                           VALUES ($1,$2,'depreciation',$3,$4,$5,$6,$7,$8,$9)`,
			tenantID, l.AssetID, l.To, l.Amount, l.ClosingBook, runID, res.VoucherID, "استهلاک "+runNo, userID); err != nil {
			return uuid.Nil, apperror.ErrInternal.Wrap(err)
		}
	}
	return runID, nil
}

const runCols = `r.id, r.run_no, r.period_from, r.period_to, r.status, r.total_amount, r.asset_count, r.journal_entry_id, j.document_number::bigint,
	COALESCE(j.status::text, ''), r.created_at`

func scanRun(row pgx.Row) (*DepreciationRun, error) {
	r := &DepreciationRun{}
	err := row.Scan(&r.ID, &r.RunNo, &r.PeriodFrom, &r.PeriodTo, &r.Status, &r.TotalAmount, &r.AssetCount, &r.JournalEntryID, &r.JournalNumber, &r.JournalStatus, &r.CreatedAt)
	return r, err
}

func (s *Service) GetRun(ctx context.Context, tenantID, id uuid.UUID) (*DepreciationRun, error) {
	r, err := scanRun(s.db.QueryRow(ctx, `SELECT `+runCols+` FROM fa_depreciation_runs r LEFT JOIN journal_entries j ON j.id = r.journal_entry_id
	                                       WHERE r.tenant_id = $1 AND r.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("اجرای استهلاک")
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r, nil
}

func (s *Service) ListRuns(ctx context.Context, tenantID uuid.UUID) ([]*DepreciationRun, error) {
	rows, err := s.db.Query(ctx, `SELECT `+runCols+` FROM fa_depreciation_runs r LEFT JOIN journal_entries j ON j.id = r.journal_entry_id
	                               WHERE r.tenant_id = $1 ORDER BY r.period_to DESC, r.created_at DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*DepreciationRun{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RunLines — ردیف‌های یک اجرا
func (s *Service) RunLines(ctx context.Context, tenantID, runID uuid.UUID) ([]*DepreciationLine, error) {
	rows, err := s.db.Query(ctx, `SELECT l.asset_id, a.asset_code, a.title, c.name, COALESCE(cc.name, ''), l.period_from, l.period_to,
	       l.opening_book_value, l.amount, l.accumulated_after, l.closing_book_value
	  FROM fa_depreciation_lines l JOIN fa_assets a ON a.id = l.asset_id JOIN fa_categories c ON c.id = a.category_id
	  LEFT JOIN tafsili_accounts cc ON cc.id = l.cost_center_detail_id
	 WHERE l.tenant_id = $1 AND l.run_id = $2 ORDER BY a.asset_code`, tenantID, runID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*DepreciationLine{}
	for rows.Next() {
		l := &DepreciationLine{}
		if err := rows.Scan(&l.AssetID, &l.AssetCode, &l.Title, &l.CategoryName, &l.CostCenterName, &l.From, &l.To, &l.OpeningBook, &l.Amount, &l.AccumulatedAfter, &l.ClosingBook); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CancelRun — ابطال اجرا: فقط اگر برای هیچ‌یک از دارایی‌هایش رویداد بعدی نیامده و سندش قطعی نشده (حسابداری منبع حقیقت)
func (s *Service) CancelRun(ctx context.Context, tenantID, runID uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var status string
		var created time.Time
		if err := tx.QueryRow(ctx, `SELECT status, created_at FROM fa_depreciation_runs WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, runID).Scan(&status, &created); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("اجرای استهلاک")
			}
			return apperror.ErrInternal.Wrap(err)
		}
		if status != "posted" {
			return apperror.New("RUN_CANCELLED", "این اجرا پیش‌تر ابطال شده است", 409)
		}
		var later bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_asset_events e JOIN fa_depreciation_lines l ON l.asset_id = e.asset_id
		                             WHERE l.run_id = $1 AND (e.depreciation_run_id IS DISTINCT FROM $1) AND e.created_at > $2)`, runID, created).Scan(&later); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if later {
			return apperror.New("RUN_NOT_LATEST", "پس از این اجرا برای برخی دارایی‌ها رویداد دیگری ثبت شده؛ ابتدا آن‌ها را ابطال کنید", 409)
		}
		if err := s.poster.Discard(ctx, tx, tenantID, moduleCode, "DEPRECIATION_RUN", runID.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE fa_assets a SET accumulated_depreciation = a.accumulated_depreciation - l.amount,
		                             depreciated_through = l.prev_depreciated_through,
		                             status = CASE WHEN a.status = 'fully_depreciated' THEN 'active' ELSE a.status END, updated_at = NOW()
		                            FROM fa_depreciation_lines l WHERE l.run_id = $1 AND l.asset_id = a.id AND l.is_active`, runID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		for _, q := range []string{`UPDATE fa_depreciation_lines SET is_active = FALSE WHERE run_id = $1`,
			`DELETE FROM fa_asset_events WHERE depreciation_run_id = $1`,
			`UPDATE fa_depreciation_runs SET status = 'cancelled', journal_entry_id = NULL WHERE id = $1`} {
			if _, err := tx.Exec(ctx, q, runID); err != nil {
				return apperror.ErrInternal.Wrap(err)
			}
		}
		return nil
	})
}
