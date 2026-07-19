package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type journalRepo struct{ db *pgxpool.Pool }

func NewJournalRepo(db *pgxpool.Pool) domain.JournalRepository {
	return &journalRepo{db: db}
}

const entrySelectCols = `
	je.id, je.tenant_id, je.fiscal_year_id,
	je.document_number, je.journal_number, COALESCE(je.reference_number,''),
	je.entry_date, je.description, je.status, je.source, je.source_ref,
	je.total_debit, je.total_credit,
	je.created_at, je.created_by, je.updated_at, je.updated_by,
	je.posted_at, je.posted_by, je.voided_at, je.voided_by,
	COALESCE(je.void_reason,''), je.locked,
	je.deleted_at, je.deleted_by, COALESCE(je.delete_reason,'')
`

func scanEntry(row pgx.Row) (*domain.JournalEntry, error) {
	e := &domain.JournalEntry{}
	var totalDebit, totalCredit decimal.Decimal
	err := row.Scan(
		&e.ID, &e.TenantID, &e.FiscalYearID,
		&e.DocumentNumber, &e.JournalNumber, &e.ReferenceNumber,
		&e.EntryDate, &e.Description, &e.Status, &e.Source, &e.SourceRef,
		&totalDebit, &totalCredit,
		&e.CreatedAt, &e.CreatedBy, &e.UpdatedAt, &e.UpdatedBy,
		&e.PostedAt, &e.PostedBy, &e.VoidedAt, &e.VoidedBy,
		&e.VoidReason, &e.Locked,
		&e.DeletedAt, &e.DeletedBy, &e.DeleteReason,
	)
	if err != nil {
		return nil, err
	}
	e.TotalDebit = totalDebit
	e.TotalCredit = totalCredit
	e.Metadata = map[string]any{}
	return e, nil
}

// allocateNextNumberTx در transaction شماره بعدی را به صورت atomic allocate می‌کند
// از SELECT FOR UPDATE استفاده می‌کند تا race condition نداشته باشیم
func allocateNextNumberTx(
	ctx context.Context, tx pgx.Tx,
	tenantID, fyID uuid.UUID, seqType domain.SequenceType,
) (int, error) {
	// upsert با on conflict — اگر ندارد، ایجاد کن، در غیر این صورت قفل کن
	_, err := tx.Exec(ctx, `
		INSERT INTO journal_sequences (tenant_id, fiscal_year_id, sequence_type, next_number)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, fiscal_year_id, sequence_type) DO NOTHING`,
		tenantID, fyID, seqType)
	if err != nil {
		return 0, fmt.Errorf("init sequence: %w", err)
	}

	// قفل ردیف و خواندن next_number
	var current int
	err = tx.QueryRow(ctx, `
		SELECT next_number FROM journal_sequences
		WHERE tenant_id=$1 AND fiscal_year_id=$2 AND sequence_type=$3
		FOR UPDATE`,
		tenantID, fyID, seqType).Scan(&current)
	if err != nil {
		return 0, fmt.Errorf("lock sequence: %w", err)
	}

	// به‌روزرسانی برای دفعه‌ی بعد
	_, err = tx.Exec(ctx, `
		UPDATE journal_sequences SET next_number=$1, updated_at=NOW()
		WHERE tenant_id=$2 AND fiscal_year_id=$3 AND sequence_type=$4`,
		current+1, tenantID, fyID, seqType)
	if err != nil {
		return 0, fmt.Errorf("update sequence: %w", err)
	}

	return current, nil
}

// AllocateNextNumber پیاده‌سازی public از interface
func (r *journalRepo) AllocateNextNumber(ctx context.Context, txWrap domain.Tx, tenantID, fyID uuid.UUID, seqType domain.SequenceType) (int, error) {
	t, ok := txWrap.(*pgTx)
	if !ok {
		return 0, fmt.Errorf("نوع تراکنش نامعتبر است")
	}
	return allocateNextNumberTx(ctx, t.tx, tenantID, fyID, seqType)
}

// Create یک سند draft می‌سازد
func (r *journalRepo) Create(ctx context.Context, in *domain.CreateJournalInput, createdBy uuid.UUID) (*domain.JournalEntry, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// allocate document number
	docNum, err := allocateNextNumberTx(ctx, tx, in.TenantID, in.FiscalYearID, domain.SequenceDocument)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// محاسبه totals
	totalDebit, totalCredit := computeTotals(in.Lines)

	// insert entry
	var entryID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO journal_entries (
			tenant_id, fiscal_year_id, document_number, reference_number,
			entry_date, description, status, source, source_ref,
			total_debit, total_credit, created_by
		) VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,'draft',$7,$8,$9,$10,$11)
		RETURNING id`,
		in.TenantID, in.FiscalYearID, docNum, in.ReferenceNumber,
		in.EntryDate, in.Description, in.Source, in.SourceRef,
		totalDebit, totalCredit, createdBy,
	).Scan(&entryID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("insert entry: %w", err))
	}

	// insert lines + dimensions
	if err := insertLinesTx(ctx, tx, entryID, in.Lines); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	return r.GetByID(ctx, in.TenantID, entryID)
}

// computeTotals
func computeTotals(lines []domain.CreateLineInput) (decimal.Decimal, decimal.Decimal) {
	td := decimal.Zero
	tc := decimal.Zero
	for _, l := range lines {
		td = td.Add(l.Debit)
		tc = tc.Add(l.Credit)
	}
	return td, tc
}

// insertLinesTx ثبت ردیف‌ها در transaction
func insertLinesTx(ctx context.Context, tx pgx.Tx, entryID uuid.UUID, lines []domain.CreateLineInput) error {
	for idx, l := range lines {
		var lineID uuid.UUID
		var fcAmt, exRate any
		var ccode any
		if l.CurrencyCode != "" {
			ccode = l.CurrencyCode
			fcAmt = l.FCAmount
			exRate = l.ExchangeRate
		}
		err := tx.QueryRow(ctx, `
			INSERT INTO journal_lines (
				entry_id, line_no, account_id, description,
				debit, credit, currency_code, fc_amount, exchange_rate
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			RETURNING id`,
			entryID, idx+1, l.AccountID, l.Description,
			l.Debit, l.Credit, ccode, fcAmt, exRate,
		).Scan(&lineID)
		if err != nil {
			return apperror.ErrInternal.Wrap(fmt.Errorf("insert line %d: %w", idx+1, err))
		}

		// dimensions
		for _, d := range l.Dimensions {
			_, err := tx.Exec(ctx, `
				INSERT INTO journal_line_dimensions (line_id, dimension_type_id, floating_sub_id)
				VALUES ($1,$2,$3)`,
				lineID, d.DimensionTypeID, d.FloatingSubID)
			if err != nil {
				return apperror.ErrInternal.Wrap(fmt.Errorf("insert dim line %d: %w", idx+1, err))
			}
		}
	}
	return nil
}

// loadLines خواندن ردیف‌های سند با dimensions
func (r *journalRepo) loadLines(ctx context.Context, entryID uuid.UUID) ([]*domain.JournalLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, entry_id, line_no, account_id, COALESCE(description,''),
		       debit, credit, COALESCE(currency_code,''), fc_amount, exchange_rate
		FROM journal_lines WHERE entry_id=$1 ORDER BY line_no`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	lines := []*domain.JournalLine{}
	lineMap := map[uuid.UUID]*domain.JournalLine{}
	for rows.Next() {
		l := &domain.JournalLine{}
		var fcAmt, exRate *decimal.Decimal
		err := rows.Scan(
			&l.ID, &l.EntryID, &l.LineNo, &l.AccountID, &l.Description,
			&l.Debit, &l.Credit, &l.CurrencyCode, &fcAmt, &exRate,
		)
		if err != nil {
			return nil, err
		}
		if fcAmt != nil {
			l.FCAmount = *fcAmt
		}
		if exRate != nil {
			l.ExchangeRate = *exRate
		}
		l.Dimensions = []*domain.LineDimension{}
		lines = append(lines, l)
		lineMap[l.ID] = l
	}

	// load dimensions
	if len(lines) == 0 {
		return lines, nil
	}
	lineIDs := make([]uuid.UUID, 0, len(lines))
	for _, l := range lines {
		lineIDs = append(lineIDs, l.ID)
	}

	dimRows, err := r.db.Query(ctx, `
		SELECT jld.id, jld.line_id, jld.dimension_type_id, dt.code, dt.name,
		       jld.floating_sub_id, fs.code, fs.name
		FROM journal_line_dimensions jld
		JOIN dimension_types dt ON dt.id = jld.dimension_type_id
		JOIN floating_subs fs ON fs.id = jld.floating_sub_id
		WHERE jld.line_id = ANY($1)`, lineIDs)
	if err != nil {
		return nil, err
	}
	defer dimRows.Close()

	for dimRows.Next() {
		d := &domain.LineDimension{}
		var dtName string
		err := dimRows.Scan(
			&d.ID, &d.LineID, &d.DimensionTypeID, &d.DimensionTypeCode, &dtName,
			&d.FloatingSubID, &d.FloatingSubCode, &d.FloatingSubName,
		)
		if err != nil {
			return nil, err
		}
		if l, ok := lineMap[d.LineID]; ok {
			l.Dimensions = append(l.Dimensions, d)
		}
	}

	return lines, nil
}

func (r *journalRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.JournalEntry, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+entrySelectCols+` FROM journal_entries je
		 WHERE je.id=$1 AND je.tenant_id=$2`, id, tenantID)
	e, err := scanEntry(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ENTRY_NOT_FOUND", "سند حسابداری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	lines, err := r.loadLines(ctx, e.ID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	e.Lines = lines
	return e, nil
}

func (r *journalRepo) GetByDocumentNumber(ctx context.Context, tenantID, fyID uuid.UUID, docNum int) (*domain.JournalEntry, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+entrySelectCols+` FROM journal_entries je
		 WHERE je.tenant_id=$1 AND je.fiscal_year_id=$2 AND je.document_number=$3 AND je.deleted_at IS NULL`,
		tenantID, fyID, docNum)
	e, err := scanEntry(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ENTRY_NOT_FOUND", "سند حسابداری یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	lines, err := r.loadLines(ctx, e.ID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	e.Lines = lines
	return e, nil
}

// Update پاک کردن ردیف‌های قبلی و insert جدید
func (r *journalRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CreateJournalInput, updatedBy uuid.UUID) (*domain.JournalEntry, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// چک: status باید editable باشد
	var status string
	err = tx.QueryRow(ctx,
		`SELECT status FROM journal_entries WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL FOR UPDATE`,
		id, tenantID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ENTRY_NOT_FOUND", "سند یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if status != "draft" && status != "temp" {
		return nil, apperror.New("ENTRY_NOT_EDITABLE", "entry not editable in status: "+status, 400)
	}

	// محاسبه totals
	totalDebit, totalCredit := computeTotals(in.Lines)

	_, err = tx.Exec(ctx, `
		UPDATE journal_entries SET
			entry_date=$1, description=$2, reference_number=NULLIF($3,''),
			total_debit=$4, total_credit=$5,
			updated_by=$6, updated_at=NOW()
		WHERE id=$7 AND tenant_id=$8`,
		in.EntryDate, in.Description, in.ReferenceNumber,
		totalDebit, totalCredit, updatedBy, id, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// حذف ردیف‌های قبلی (cascade dimensions را پاک می‌کند)
	_, err = tx.Exec(ctx, `DELETE FROM journal_lines WHERE entry_id=$1`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// insert جدید
	if err := insertLinesTx(ctx, tx, id, in.Lines); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	return r.GetByID(ctx, tenantID, id)
}

func (r *journalRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM journal_entries WHERE id=$1 AND tenant_id=$2 AND status='draft' AND deleted_at IS NULL`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ENTRY_NOT_FOUND_OR_NOT_DRAFT",
			"سند یافت نشد یا در وضعیت پیش‌نویس نیست", 400)
	}
	return nil
}

func (r *journalRepo) PromoteToTemp(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE journal_entries SET status='temp', updated_by=$1, updated_at=NOW()
		WHERE id=$2 AND tenant_id=$3 AND status='draft' AND deleted_at IS NULL`,
		by, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("INVALID_TRANSITION", "سند در وضعیت پیش‌نویس نیست", 400)
	}
	return nil
}

func (r *journalRepo) PostFinal(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// چک status و گرفتن fiscal_year_id برای allocate
	var fyID uuid.UUID
	var status string
	err = tx.QueryRow(ctx,
		`SELECT fiscal_year_id, status FROM journal_entries
		 WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL FOR UPDATE`, id, tenantID).Scan(&fyID, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("ENTRY_NOT_FOUND", "سند یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if status != "temp" {
		return apperror.New("INVALID_TRANSITION", "entry not in temp status (current: "+status+")", 400)
	}

	// allocate journal_number
	jnum, err := allocateNextNumberTx(ctx, tx, tenantID, fyID, domain.SequenceJournal)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	_, err = tx.Exec(ctx, `
		UPDATE journal_entries SET
			status='final', journal_number=$1, locked=true,
			posted_at=NOW(), posted_by=$2, updated_by=$2, updated_at=NOW()
		WHERE id=$3 AND tenant_id=$4`,
		jnum, by, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	// TODO: به‌روزرسانی account_balances (در فاز ۳ کامل می‌شود)

	return tx.Commit(ctx)
}

func (r *journalRepo) DowngradeToDraft(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE journal_entries SET status='draft', journal_number=NULL, locked=false,
		       updated_by=$1, updated_at=NOW()
		WHERE id=$2 AND tenant_id=$3 AND status IN ('temp','final') AND deleted_at IS NULL`,
		by, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("INVALID_TRANSITION", "سند در وضعیت موقت/نهایی نیست", 400)
	}
	return nil
}

func (r *journalRepo) Void(ctx context.Context, tenantID, id uuid.UUID, by uuid.UUID, reason string) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE journal_entries SET status='voided', voided_by=$1, voided_at=NOW(),
		       void_reason=$2, updated_at=NOW()
		WHERE id=$3 AND tenant_id=$4 AND status IN ('draft','temp') AND deleted_at IS NULL`,
		by, reason, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("INVALID_TRANSITION",
			"این سند قابل ابطال نیست (باید پیش‌نویس یا موقت باشد)", 400)
	}
	return nil
}

func (r *journalRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.JournalFilter, page, perPage int) ([]*domain.JournalEntry, int64, error) {
	args := []any{tenantID}
	where := []string{"je.tenant_id = $1", "je.deleted_at IS NULL"}
	i := 2
	if filter.FiscalYearID != nil {
		where = append(where, fmt.Sprintf("je.fiscal_year_id = $%d", i))
		args = append(args, *filter.FiscalYearID)
		i++
	}
	if filter.Status != nil {
		where = append(where, fmt.Sprintf("je.status = $%d", i))
		args = append(args, *filter.Status)
		i++
	}
	if filter.Source != nil {
		where = append(where, fmt.Sprintf("je.source = $%d", i))
		args = append(args, *filter.Source)
		i++
	}
	if filter.FromDate != nil {
		where = append(where, fmt.Sprintf("je.entry_date >= $%d", i))
		args = append(args, *filter.FromDate)
		i++
	}
	if filter.ToDate != nil {
		where = append(where, fmt.Sprintf("je.entry_date <= $%d", i))
		args = append(args, *filter.ToDate)
		i++
	}
	if filter.SearchQuery != "" {
		// جستجو در: شرح سند، عطف، شماره سند، و شرح ردیف‌ها
		q := filter.SearchQuery
		searchConds := []string{
			fmt.Sprintf("je.description ILIKE $%d", i),
			fmt.Sprintf("je.reference_number ILIKE $%d", i),
			fmt.Sprintf("EXISTS (SELECT 1 FROM journal_lines jl WHERE jl.entry_id=je.id AND jl.description ILIKE $%d)", i),
		}
		args = append(args, "%"+q+"%")
		i++
		// اگر عبارت جستجو عدد باشد، روی شماره سند هم تطبیق بده
		if n, err := strconv.Atoi(strings.TrimSpace(q)); err == nil {
			searchConds = append(searchConds, fmt.Sprintf("je.document_number = $%d", i))
			args = append(args, n)
			i++
		}
		where = append(where, "("+strings.Join(searchConds, " OR ")+")")
	}
	if filter.AccountID != nil {
		where = append(where, fmt.Sprintf("EXISTS (SELECT 1 FROM journal_lines jl WHERE jl.entry_id=je.id AND jl.account_id=$%d)", i))
		args = append(args, *filter.AccountID)
		i++
	}

	whereClause := strings.Join(where, " AND ")
	var total int64
	err := r.db.QueryRow(ctx,
		"SELECT COUNT(*) FROM journal_entries je WHERE "+whereClause, args...).Scan(&total)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, perPage, (page-1)*perPage)

	// مرتب‌سازی امن (whitelist) — پیش‌فرض: شماره سند صعودی (از ۱)
	sortCol := "je.document_number"
	if filter.SortBy == "entry_date" {
		sortCol = "je.entry_date"
	}
	sortDir := "ASC"
	if strings.EqualFold(filter.SortDir, "desc") {
		sortDir = "DESC"
	}
	// مرتب‌سازی ثانویه برای ثبات نتایج
	secondary := "je.document_number " + sortDir
	if sortCol == "je.document_number" {
		secondary = "je.entry_date " + sortDir
	}
	q := "SELECT " + entrySelectCols + " FROM journal_entries je WHERE " + whereClause +
		fmt.Sprintf(" ORDER BY %s %s, %s LIMIT $%d OFFSET $%d", sortCol, sortDir, secondary, i, i+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	entries := []*domain.JournalEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		entries = append(entries, e)
	}

	return entries, total, nil
}

// silence unused import
var _ = time.Now

// ════════════════════════════════════════════════════════════════════
// Soft Delete Methods
// ════════════════════════════════════════════════════════════════════

// SoftDelete یک سند را نرم‌حذف می‌کند (روی draft/temp/final/voided)
func (r *journalRepo) SoftDelete(ctx context.Context, tenantID, id, by uuid.UUID, reason string) error {
	cmd, err := r.db.Exec(ctx, `
		UPDATE journal_entries
		SET deleted_at = NOW(), deleted_by = $3, delete_reason = $4, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
		id, tenantID, by, reason)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ENTRY_NOT_FOUND_OR_ALREADY_DELETED",
			"سند یافت نشد یا قبلاً حذف شده است", 404)
	}
	return nil
}

// Restore سند نرم‌حذف‌شده را بازیابی می‌کند
func (r *journalRepo) Restore(ctx context.Context, tenantID, id, by uuid.UUID) (int, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, false, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1) قفل و خواندن سندِ حذف‌شده
	var fyID uuid.UUID
	var docNum int
	err = tx.QueryRow(ctx, `
		SELECT fiscal_year_id, document_number
		FROM journal_entries
		WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NOT NULL
		FOR UPDATE`,
		id, tenantID).Scan(&fyID, &docNum)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, apperror.New("ENTRY_NOT_DELETED",
				"سند یافت نشد یا حذف شده نیست", 404)
		}
		return 0, false, apperror.ErrInternal.Wrap(err)
	}

	// 2) آیا شماره سندِ اصلی توسط سند فعالِ دیگری اشغال شده؟
	var taken bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM journal_entries
			WHERE tenant_id = $1 AND fiscal_year_id = $2
			  AND document_number = $3 AND deleted_at IS NULL
		)`,
		tenantID, fyID, docNum).Scan(&taken)
	if err != nil {
		return 0, false, apperror.ErrInternal.Wrap(err)
	}

	newNum := docNum
	renumbered := false
	if taken {
		newNum, err = allocateNextNumberTx(ctx, tx, tenantID, fyID, domain.SequenceDocument)
		if err != nil {
			return 0, false, apperror.ErrInternal.Wrap(err)
		}
		renumbered = true
	}

	// 3) بازیابی (با شماره‌ی جدید در صورت تداخل)
	cmd, err := tx.Exec(ctx, `
		UPDATE journal_entries
		SET deleted_at = NULL, deleted_by = NULL, delete_reason = NULL,
		    document_number = $4, updated_at = NOW(), updated_by = $3
		WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NOT NULL`,
		id, tenantID, by, newNum)
	if err != nil {
		return 0, false, apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return 0, false, apperror.New("ENTRY_NOT_DELETED",
			"سند یافت نشد یا حذف شده نیست", 404)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, false, apperror.ErrInternal.Wrap(err)
	}
	return newNum, renumbered, nil
}

// ListDeleted لیست سندهای نرم‌حذف‌شده را برمی‌گرداند
func (r *journalRepo) ListDeleted(
	ctx context.Context, tenantID uuid.UUID, fyID *uuid.UUID, page, perPage int,
) ([]*domain.JournalEntry, int64, error) {
	args := []any{tenantID}
	where := []string{"je.tenant_id = $1", "je.deleted_at IS NOT NULL"}
	i := 2
	if fyID != nil {
		where = append(where, fmt.Sprintf("je.fiscal_year_id = $%d", i))
		args = append(args, *fyID)
		i++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		"SELECT COUNT(*) FROM journal_entries je WHERE "+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, perPage, (page-1)*perPage)
	q := "SELECT " + entrySelectCols + " FROM journal_entries je WHERE " + whereClause +
		fmt.Sprintf(" ORDER BY je.deleted_at DESC LIMIT $%d OFFSET $%d", i, i+1)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	entries := []*domain.JournalEntry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		entries = append(entries, e)
	}
	return entries, total, nil
}

// ListDocumentNumbers — شماره سندهای فعال (غیر حذف‌شده) در یک FY
// خروجی sorted است برای محاسبه گپ‌ها در سطح frontend
func (r *journalRepo) ListDocumentNumbers(
	ctx context.Context, tenantID, fyID uuid.UUID,
) ([]int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT document_number
		FROM journal_entries
		WHERE tenant_id = $1 AND fiscal_year_id = $2 AND deleted_at IS NULL
		ORDER BY document_number`,
		tenantID, fyID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	numbers := []int{}
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		numbers = append(numbers, n)
	}
	return numbers, nil
}

// RenumberDocument — تغییر شماره document یک سند (پیش‌نویس یا موقت)
// اسناد دائم (final) و باطل‌شده (voided) قابل شماره‌گذاری مجدد نیستند.
// در یک transaction باید فراخوانی شود
func (r *journalRepo) RenumberDocument(
	ctx context.Context, txWrap domain.Tx, tenantID, id uuid.UUID, newNumber int,
) error {
	t, ok := txWrap.(*pgTx)
	if !ok {
		return fmt.Errorf("نوع تراکنش نامعتبر است")
	}
	cmd, err := t.tx.Exec(ctx, `
		UPDATE journal_entries
		SET document_number = $3, updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND status IN ('draft', 'temp') AND deleted_at IS NULL`,
		id, tenantID, newNumber)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("RENUMBER_NOT_ALLOWED",
			"تنها سندهای پیش‌نویس و موقت قابل شماره‌گذاری مجدد هستند", 400)
	}
	return nil
}

// reserveBlockTx — یک بلوکِ پیوسته از count شماره را به‌صورت atomic رزرو می‌کند
// و اولین شماره‌ی بلوک را برمی‌گرداند (start .. start+count-1).
// با یک SELECT FOR UPDATE به‌جای count قفلِ جداگانه.
func reserveBlockTx(
	ctx context.Context, tx pgx.Tx,
	tenantID, fyID uuid.UUID, seqType domain.SequenceType, count int,
) (int, error) {
	if count <= 0 {
		return 0, nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO journal_sequences (tenant_id, fiscal_year_id, sequence_type, next_number)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, fiscal_year_id, sequence_type) DO NOTHING`,
		tenantID, fyID, seqType)
	if err != nil {
		return 0, fmt.Errorf("init sequence: %w", err)
	}
	var start int
	err = tx.QueryRow(ctx, `
		SELECT next_number FROM journal_sequences
		WHERE tenant_id=$1 AND fiscal_year_id=$2 AND sequence_type=$3
		FOR UPDATE`,
		tenantID, fyID, seqType).Scan(&start)
	if err != nil {
		return 0, fmt.Errorf("lock sequence: %w", err)
	}
	_, err = tx.Exec(ctx, `
		UPDATE journal_sequences SET next_number=$1, updated_at=NOW()
		WHERE tenant_id=$2 AND fiscal_year_id=$3 AND sequence_type=$4`,
		start+count, tenantID, fyID, seqType)
	if err != nil {
		return 0, fmt.Errorf("update sequence: %w", err)
	}
	return start, nil
}

// BulkCreateVouchers چند سند را در یک transaction می‌سازد (ایمپورت سریع).
func (r *journalRepo) BulkCreateVouchers(
	ctx context.Context,
	tenantID, fiscalYearID, batchID uuid.UUID,
	entries []*domain.CreateJournalInput,
	targetStatus domain.JournalStatus,
	createdBy uuid.UUID,
) ([]uuid.UUID, error) {
	n := len(entries)
	if n == 0 {
		return []uuid.UUID{}, nil
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// رزرو بلوکِ شماره سند (یک قفل برای کل دسته)
	startDoc, err := reserveBlockTx(ctx, tx, tenantID, fiscalYearID, domain.SequenceDocument, n)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// برای final، بلوکِ شماره روزنامه هم رزرو می‌شود
	status := domain.StatusDraft
	switch targetStatus {
	case domain.StatusTemp:
		status = domain.StatusTemp
	case domain.StatusFinal:
		status = domain.StatusFinal
	}
	startJournal := 0
	isFinal := status == domain.StatusFinal
	if isFinal {
		startJournal, err = reserveBlockTx(ctx, tx, tenantID, fiscalYearID, domain.SequenceJournal, n)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}

	now := time.Now()
	ids := make([]uuid.UUID, n)
	batch := &pgx.Batch{}

	for i, in := range entries {
		entryID := uuid.New()
		ids[i] = entryID
		docNum := startDoc + i
		totalDebit, totalCredit := computeTotals(in.Lines)

		var journalNum *int
		var postedBy *uuid.UUID
		var postedAt *time.Time
		locked := false
		if isFinal {
			j := startJournal + i
			journalNum = &j
			postedBy = &createdBy
			postedAt = &now
			locked = true
		}

		batch.Queue(`
			INSERT INTO journal_entries (
				id, tenant_id, fiscal_year_id, document_number, journal_number,
				reference_number, entry_date, description, status, source, source_ref,
				import_batch_id, total_debit, total_credit, created_by,
				posted_by, posted_at, locked
			) VALUES (
				$1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18
			)`,
			entryID, tenantID, fiscalYearID, docNum, journalNum,
			in.ReferenceNumber, in.EntryDate, in.Description, string(status), string(in.Source), in.SourceRef,
			batchID, totalDebit, totalCredit, createdBy,
			postedBy, postedAt, locked,
		)

		for li, l := range in.Lines {
			lineID := uuid.New()
			var ccode, fcAmt, exRate any
			if l.CurrencyCode != "" {
				ccode = l.CurrencyCode
				fcAmt = l.FCAmount
				exRate = l.ExchangeRate
			}
			batch.Queue(`
				INSERT INTO journal_lines (
					id, entry_id, line_no, account_id, description,
					debit, credit, currency_code, fc_amount, exchange_rate
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
				lineID, entryID, li+1, l.AccountID, l.Description,
				l.Debit, l.Credit, ccode, fcAmt, exRate,
			)
			for _, d := range l.Dimensions {
				batch.Queue(`
					INSERT INTO journal_line_dimensions (line_id, dimension_type_id, floating_sub_id)
					VALUES ($1,$2,$3)`,
					lineID, d.DimensionTypeID, d.FloatingSubID)
			}
		}
	}

	br := tx.SendBatch(ctx, batch)
	total := batch.Len()
	for i := 0; i < total; i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return nil, apperror.ErrInternal.Wrap(fmt.Errorf("bulk insert: %w", err))
		}
	}
	if err := br.Close(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return ids, nil
}

// ListImportBatches خلاصه‌ی دسته‌های ایمپورت را برمی‌گرداند
func (r *journalRepo) ListImportBatches(
	ctx context.Context, tenantID uuid.UUID, fyID *uuid.UUID,
) ([]domain.ImportBatchSummary, error) {
	args := []any{tenantID}
	where := []string{"tenant_id = $1", "import_batch_id IS NOT NULL", "deleted_at IS NULL"}
	if fyID != nil {
		where = append(where, "fiscal_year_id = $2")
		args = append(args, *fyID)
	}
	q := `
		SELECT import_batch_id, fiscal_year_id, MIN(created_at), COUNT(*),
		       COUNT(*) FILTER (WHERE status='draft'),
		       COUNT(*) FILTER (WHERE status='temp'),
		       COUNT(*) FILTER (WHERE status='final'),
		       COUNT(*) FILTER (WHERE status='voided'),
		       COALESCE(MIN(document_number),0), COALESCE(MAX(document_number),0)
		FROM journal_entries
		WHERE ` + strings.Join(where, " AND ") + `
		GROUP BY import_batch_id, fiscal_year_id
		ORDER BY MIN(created_at) DESC
		LIMIT 100`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.ImportBatchSummary{}
	for rows.Next() {
		var s domain.ImportBatchSummary
		if err := rows.Scan(
			&s.BatchID, &s.FiscalYearID, &s.CreatedAt, &s.Total,
			&s.Draft, &s.Temp, &s.Final, &s.Voided,
			&s.MinDocumentNumber, &s.MaxDocumentNumber,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, nil
}

// SoftDeleteBatch سندهای draft/temp یک دسته را نرم‌حذف می‌کند؛ final ها دست‌نخورده می‌مانند
func (r *journalRepo) SoftDeleteBatch(
	ctx context.Context, tenantID, batchID, by uuid.UUID, reason string,
) (int, int, error) {
	cmd, err := r.db.Exec(ctx, `
		UPDATE journal_entries
		SET deleted_at = NOW(), deleted_by = $3, delete_reason = $4, updated_at = NOW()
		WHERE tenant_id = $1 AND import_batch_id = $2
		  AND deleted_at IS NULL AND status IN ('draft','temp')`,
		tenantID, batchID, by, reason)
	if err != nil {
		return 0, 0, apperror.ErrInternal.Wrap(err)
	}
	deleted := int(cmd.RowsAffected())

	var skippedFinal int
	if err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM journal_entries
		WHERE tenant_id = $1 AND import_batch_id = $2
		  AND deleted_at IS NULL AND status = 'final'`,
		tenantID, batchID).Scan(&skippedFinal); err != nil {
		return deleted, 0, apperror.ErrInternal.Wrap(err)
	}
	return deleted, skippedFinal, nil
}

// ResetSequence — تنظیم مقدار next_number به یک عدد خاص
func (r *journalRepo) ResetSequence(
	ctx context.Context, txWrap domain.Tx,
	tenantID, fyID uuid.UUID, seqType domain.SequenceType, newNext int,
) error {
	t, ok := txWrap.(*pgTx)
	if !ok {
		return fmt.Errorf("نوع تراکنش نامعتبر است")
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO journal_sequences (tenant_id, fiscal_year_id, sequence_type, next_number)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, fiscal_year_id, sequence_type) DO UPDATE
		SET next_number = EXCLUDED.next_number, updated_at = NOW()`,
		tenantID, fyID, seqType, newNext)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
