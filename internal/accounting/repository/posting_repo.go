package repository

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type postingRepo struct{ db *pgxpool.Pool }

func NewPostingRepo(db *pgxpool.Pool) domain.PostingRepository { return &postingRepo{db: db} }

func (r *postingRepo) Begin(ctx context.Context) (pgx.Tx, error) { return r.db.Begin(ctx) }

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func isFKViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}

// ═══ زمان اجرا ═══════════════════════════════════════════════════════

const docTypeCols = `d.id, d.code, d.title, d.description_template, d.status, d.revision, d.created_at, d.updated_at,
	COALESCE(g.code, ''), COALESCE(g.title, ''), COALESCE(g.sort_order, 9999)`

// docTypeFrom — نوع سند و گروهش
const docTypeFrom = ` FROM posting_document_types d LEFT JOIN posting_document_groups g ON g.id = d.group_id`

func scanDocType(row pgx.Row, withInUse bool) (*domain.PostingDocumentType, error) {
	d := &domain.PostingDocumentType{}
	dest := []any{&d.ID, &d.Code, &d.Title, &d.DescriptionTemplate, &d.Status, &d.Revision, &d.CreatedAt, &d.UpdatedAt, &d.GroupCode, &d.GroupTitle, &d.GroupSort}
	if withInUse {
		dest = append(dest, &d.InUse)
	}
	return d, row.Scan(dest...)
}

const contractSelect = `
	SELECT c.id, c.document_type_id, f.id, f.key, f.field_type, f.title, f.description, f.is_active, c.is_required, c.sequence
	  FROM posting_contract_fields c
	  JOIN posting_field_definitions f ON f.id = c.field_id`

func collectContract(rows pgx.Rows) ([]*domain.PostingContractField, error) {
	defer rows.Close()
	out := []*domain.PostingContractField{}
	for rows.Next() {
		c := &domain.PostingContractField{}
		if err := rows.Scan(&c.ID, &c.DocumentTypeID, &c.FieldID, &c.FieldKey, &c.FieldType, &c.FieldTitle,
			&c.FieldDescription, &c.FieldActive, &c.IsRequired, &c.Sequence); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// lineSelect — ردیف قالب با نام حساب‌ها از کاتالوگ. inUse فقط برای مدیریت
// (در مسیر ثبت لازم نیست و هزینه دارد).
func lineSelect(inUse bool) string {
	use := "FALSE"
	if inUse {
		use = "EXISTS (SELECT 1 FROM journal_lines jl WHERE jl.template_line_id = l.id)"
	}
	return `
	SELECT l.id, l.document_type_id, l.sequence, l.title, l.amount_field_id, af.key, l.posting_side,
	       l.default_moen_code, COALESCE(m.name, ''), COALESCE(k.code, ''), COALESCE(k.name, ''),
	       l.detail_source, l.default_tafsili_id, COALESCE(t.code, ''), COALESCE(t.name, ''), COALESCE(t.moen_code, ''),
	       l.detail_field_id, COALESCE(df.key, ''), l.description_template, l.is_active, ` + use + `
	  FROM posting_template_lines l
	  JOIN posting_field_definitions af ON af.id = l.amount_field_id
	  LEFT JOIN coa_default_accounts m ON m.code = l.default_moen_code
	  LEFT JOIN coa_default_accounts k ON k.code = m.parent_code
	  LEFT JOIN coa_default_tafsilis t ON t.id = l.default_tafsili_id
	  LEFT JOIN posting_field_definitions df ON df.id = l.detail_field_id`
}

func collectLines(rows pgx.Rows) ([]*domain.PostingTemplateLine, error) {
	defer rows.Close()
	out := []*domain.PostingTemplateLine{}
	for rows.Next() {
		l := &domain.PostingTemplateLine{}
		if err := rows.Scan(&l.ID, &l.DocumentTypeID, &l.Sequence, &l.Title, &l.AmountFieldID, &l.AmountKey, &l.PostingSide,
			&l.DefaultMoenCode, &l.DefaultMoenName, &l.DefaultKolCode, &l.DefaultKolName,
			&l.DetailSource, &l.DefaultTafsiliID, &l.DefaultTafsiliCode, &l.DefaultTafsiliName, &l.DefaultTafsiliMoenCode,
			&l.DetailFieldID, &l.DetailKey, &l.DescriptionTemplate, &l.IsActive, &l.InUse); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *postingRepo) LoadTemplate(ctx context.Context, code string) (*domain.PostingDocumentType, []*domain.PostingContractField, []*domain.PostingTemplateLine, error) {
	return r.LoadTemplateInTx(ctx, nil, code)
}

func (r *postingRepo) LoadTemplateInTx(ctx context.Context, tx pgx.Tx, code string) (*domain.PostingDocumentType, []*domain.PostingContractField, []*domain.PostingTemplateLine, error) {
	q := r.querier(tx)
	d, err := scanDocType(q.QueryRow(ctx, `SELECT `+docTypeCols+docTypeFrom+` WHERE d.code = $1`, code), false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, apperror.New(pc.ErrDocumentTypeNotFound, "نوع سند «"+code+"» تعریف نشده است", 422)
	}
	if err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	rows, err := q.Query(ctx, contractSelect+` WHERE c.document_type_id = $1 ORDER BY c.sequence, f.key`, d.ID)
	if err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	contract, err := collectContract(rows)
	if err != nil {
		return nil, nil, nil, err
	}
	rows, err = q.Query(ctx, lineSelect(false)+` WHERE l.document_type_id = $1 AND l.is_active ORDER BY l.sequence`, d.ID)
	if err != nil {
		return nil, nil, nil, apperror.ErrInternal.Wrap(err)
	}
	lines, err := collectLines(rows)
	if err != nil {
		return nil, nil, nil, err
	}
	return d, contract, lines, nil
}

// LoadCompanyMapping — حساب مؤثر هر ردیف: override اگر هست، وگرنه معینِ
// هم‌کد در کدینگ همین شرکت. تفصیلی ثابت هم از روی کد: نوع‌دار مستقیم، و
// وابسته زیر معینِ هم‌کدِ خودش در همین شرکت. یک کوئری برای کل قالب.
func (r *postingRepo) LoadCompanyMapping(ctx context.Context, tenantID, documentTypeID uuid.UUID) (map[uuid.UUID]*domain.ResolvedLineAccount, error) {
	return r.LoadCompanyMappingInTx(ctx, nil, tenantID, documentTypeID)
}

func (r *postingRepo) LoadCompanyMappingInTx(ctx context.Context, tx pgx.Tx, tenantID, documentTypeID uuid.UUID) (map[uuid.UUID]*domain.ResolvedLineAccount, error) {
	q := r.querier(tx)
	rows, err := q.Query(ctx, `
		SELECT l.id,
		       COALESCE(o.moen_id, dm.id),
		       COALESCE(om.code, dm.code, ''), COALESCE(om.name, dm.name, ''),
		       CASE WHEN l.detail_source = 'fixed' THEN COALESCE(o.tafsili_id, dt.id) END,
		       (o.id IS NOT NULL)
		  FROM posting_template_lines l
		  LEFT JOIN company_posting_overrides o ON o.template_line_id = l.id AND o.tenant_id = $1
		  LEFT JOIN ledger_accounts om ON om.id = o.moen_id
		  LEFT JOIN ledger_accounts dm ON dm.tenant_id = $1 AND dm.code = l.default_moen_code
		  LEFT JOIN coa_default_tafsilis ct ON ct.id = l.default_tafsili_id
		  LEFT JOIN ledger_accounts tm ON tm.tenant_id = $1 AND tm.code = ct.moen_code
		  LEFT JOIN tafsili_accounts dt ON dt.tenant_id = $1 AND dt.code = ct.code AND dt.type_id = ct.type_id
		        AND ((ct.moen_code IS NULL AND dt.moen_id IS NULL) OR dt.moen_id = tm.id)
		 WHERE l.document_type_id = $2 AND l.is_active`, tenantID, documentTypeID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := map[uuid.UUID]*domain.ResolvedLineAccount{}
	for rows.Next() {
		m := &domain.ResolvedLineAccount{}
		if err := rows.Scan(&m.TemplateLineID, &m.MoenID, &m.MoenCode, &m.MoenName, &m.TafsiliID, &m.Overridden); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out[m.TemplateLineID] = m
	}
	return out, rows.Err()
}

func (r *postingRepo) LoadAccountsAndTafsilis(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, moenIDs, tafsiliIDs []uuid.UUID) (map[uuid.UUID]*domain.PostingAccountInfo, map[uuid.UUID]*domain.PostingTafsiliInfo, error) {
	q := r.querier(tx)
	accounts := map[uuid.UUID]*domain.PostingAccountInfo{}
	tafsilis := map[uuid.UUID]*domain.PostingTafsiliInfo{}
	if len(moenIDs) > 0 {
		rows, err := q.Query(ctx, `
			SELECT a.id, a.code, a.name, a.is_active, a.is_postable,
			       COALESCE(array_agg(mt.type_id) FILTER (WHERE mt.type_id IS NOT NULL), '{}')
			  FROM ledger_accounts a
			  LEFT JOIN moen_tafsili_types mt ON mt.moen_id = a.id
			 WHERE a.tenant_id = $1 AND a.id = ANY($2)
			 GROUP BY a.id`, tenantID, moenIDs)
		if err != nil {
			return nil, nil, apperror.ErrInternal.Wrap(err)
		}
		for rows.Next() {
			a := &domain.PostingAccountInfo{}
			if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.IsActive, &a.IsPostable, &a.TafsiliTypes); err != nil {
				rows.Close()
				return nil, nil, apperror.ErrInternal.Wrap(err)
			}
			accounts[a.ID] = a
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if len(tafsiliIDs) > 0 {
		rows, err := q.Query(ctx, `
			SELECT id, code, name, type_id, moen_id, is_active
			  FROM tafsili_accounts WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, tafsiliIDs)
		if err != nil {
			return nil, nil, apperror.ErrInternal.Wrap(err)
		}
		for rows.Next() {
			t := &domain.PostingTafsiliInfo{}
			if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.TypeID, &t.MoenID, &t.IsActive); err != nil {
				rows.Close()
				return nil, nil, apperror.ErrInternal.Wrap(err)
			}
			tafsilis[t.ID] = t
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, apperror.ErrInternal.Wrap(err)
		}
	}
	return accounts, tafsilis, nil
}

func (r *postingRepo) FindPeriod(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, date time.Time) (*domain.PostingPeriod, error) {
	q := r.querier(tx)
	p := &domain.PostingPeriod{}
	err := q.QueryRow(ctx, `
		SELECT id, status FROM fiscal_years
		 WHERE tenant_id = $1 AND $2::date BETWEEN start_date AND end_date`, tenantID, date).Scan(&p.ID, &p.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return p, nil
}

// PersistVoucher — درج یا به‌روزرسانی سند مدرک مبدأ، در تراکنش فراخوان.
//
// هم‌زمانی: ردیف موجود با FOR UPDATE قفل می‌شود؛ اگر نبود، درج با
// ON CONFLICT DO NOTHING روی قید یکتای مبدأ. اگر درخواست هم‌زمان دیگری زودتر
// درج کرده باشد، درج ما کاری نمی‌کند و مسیر به‌روزرسانی روی همان سند اجرا
// می‌شود — دو درخواست هم‌زمان هرگز دو سند نمی‌سازند.
func (r *postingRepo) PersistVoucher(ctx context.Context, tx pgx.Tx, h *domain.PostingVoucherHeader, lines []*domain.PostingVoucherLine) (*domain.PostingPersistResult, error) {
	if err := checkMergedSource(ctx, tx, h.TenantID, h.SourceModule, h.SourceDocumentType, h.SourceDocumentID); err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		var id, fyID uuid.UUID
		var status string
		var docNum int
		var rev *int64
		err := tx.QueryRow(ctx, `
			SELECT id, status, document_number, source_revision, fiscal_year_id
			  FROM journal_entries
			 WHERE tenant_id = $1 AND source_module = $2 AND source_document_type = $3
			   AND source_document_id = $4 AND deleted_at IS NULL AND status <> 'voided'
			 FOR UPDATE`,
			h.TenantID, h.SourceModule, h.SourceDocumentType, h.SourceDocumentID).Scan(&id, &status, &docNum, &rev, &fyID)
		switch {
		case err == nil:
			return r.updateVoucher(ctx, tx, h, lines, id, status, docNum, rev, fyID)
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, apperror.ErrInternal.Wrap(err)
		}

		docNum, err = allocateNextNumberTx(ctx, tx, h.TenantID, h.FiscalYearID, domain.SequenceDocument)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO journal_entries (
				tenant_id, fiscal_year_id, document_number, entry_date, description, status, source,
				total_debit, total_credit, created_by, posting_document_type_id,
				source_module, source_document_type, source_document_id, source_document_number, source_revision
			) VALUES ($1, $2, $3, $4, $5, 'temp', 'auto', $6, $7, $8, $9, $10, $11, $12, NULLIF($13, ''), NULLIF($14, 0))
			ON CONFLICT (tenant_id, source_module, source_document_type, source_document_id)
			   WHERE source_document_id IS NOT NULL AND deleted_at IS NULL AND status <> 'voided'
			DO NOTHING
			RETURNING id`,
			h.TenantID, h.FiscalYearID, docNum, h.EntryDate, h.Description,
			h.TotalDebit, h.TotalCredit, h.CreatedBy, h.DocumentTypeID,
			h.SourceModule, h.SourceDocumentType, h.SourceDocumentID, h.SourceDocumentNumber, h.SourceRevision,
		).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // درخواست هم‌زمان زودتر درج کرد؛ دور بعد مسیر به‌روزرسانی
		}
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(fmt.Errorf("insert voucher: %w", err))
		}
		if err := insertPostingLines(ctx, tx, id, lines); err != nil {
			return nil, err
		}
		return &domain.PostingPersistResult{VoucherID: id, DocumentNumber: docNum, Created: true}, nil
	}
	return nil, apperror.New("DUPLICATE_POSTING_CONFLICT", "ثبت هم‌زمان برای همین مدرک؛ دوباره تلاش کنید", 409)
}

func (r *postingRepo) updateVoucher(ctx context.Context, tx pgx.Tx, h *domain.PostingVoucherHeader, lines []*domain.PostingVoucherLine,
	id uuid.UUID, status string, docNum int, rev *int64, fyID uuid.UUID) (*domain.PostingPersistResult, error) {
	if status != string(domain.StatusDraft) && status != string(domain.StatusTemp) {
		return nil, apperror.New(pc.ErrVoucherLockedNeedReversal,
			fmt.Sprintf("سند حسابداری این مدرک (شماره %d) دائم شده و تغییر نمی‌کند؛ برای اصلاح، سند معکوس لازم است", docNum), 409)
	}
	if h.SourceRevision > 0 && rev != nil && *rev > h.SourceRevision {
		return nil, apperror.New(pc.ErrStaleSourceRevision,
			fmt.Sprintf("نسخه‌ی %d مدرک از نسخه‌ی ثبت‌شده (%d) قدیمی‌تر است", h.SourceRevision, *rev), 409)
	}
	// تاریخ به دوره‌ی دیگری رفته: شماره‌ی سند در دوره‌ی تازه
	if fyID != h.FiscalYearID {
		n, err := allocateNextNumberTx(ctx, tx, h.TenantID, h.FiscalYearID, domain.SequenceDocument)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		docNum = n
	}
	if _, err := tx.Exec(ctx, `
		UPDATE journal_entries
		   SET fiscal_year_id = $2, document_number = $3, entry_date = $4, description = $5, status = 'temp',
		       total_debit = $6, total_credit = $7, posting_document_type_id = $8,
		       source_document_number = NULLIF($9, ''), source_revision = NULLIF($10, 0),
		       updated_by = $11, updated_at = NOW()
		 WHERE id = $1`,
		id, h.FiscalYearID, docNum, h.EntryDate, h.Description, h.TotalDebit, h.TotalCredit, h.DocumentTypeID,
		h.SourceDocumentNumber, h.SourceRevision, h.CreatedBy); err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("update voucher: %w", err))
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journal_lines WHERE entry_id = $1`, id); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := insertPostingLines(ctx, tx, id, lines); err != nil {
		return nil, err
	}
	return &domain.PostingPersistResult{VoucherID: id, DocumentNumber: docNum, Created: false}, nil
}

// insertPostingLines — همه‌ی ردیف‌ها و تفصیلی‌هایشان با یک batch (یک رفت‌وبرگشت)
func insertPostingLines(ctx context.Context, tx pgx.Tx, entryID uuid.UUID, lines []*domain.PostingVoucherLine) error {
	b := &pgx.Batch{}
	for i, l := range lines {
		lineID := uuid.New()
		b.Queue(`INSERT INTO journal_lines (id, entry_id, line_no, account_id, description, debit, credit, template_line_id)
		         VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			lineID, entryID, i+1, l.MoenID, l.Description, l.Debit, l.Credit, l.TemplateLineID)
		if l.TafsiliID != nil {
			b.Queue(`INSERT INTO journal_line_tafsilis (line_id, tafsili_id, sort_order) VALUES ($1, $2, 0)`, lineID, *l.TafsiliID)
		}
	}
	br := tx.SendBatch(ctx, b)
	for i := 0; i < b.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return apperror.ErrInternal.Wrap(fmt.Errorf("insert posting lines: %w", err))
		}
	}
	if err := br.Close(); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ═══ مدیریت پلتفرم: فیلدهای ثبت ═══════════════════════════════════════

const fieldSelect = `
	SELECT f.id, f.key, f.field_type, f.title, f.description, f.is_active,
	       EXISTS (SELECT 1 FROM posting_contract_fields c WHERE c.field_id = f.id)
	         OR EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.amount_field_id = f.id OR l.detail_field_id = f.id),
	       f.created_at, f.updated_at
	  FROM posting_field_definitions f`

func scanField(row pgx.Row) (*domain.PostingField, error) {
	f := &domain.PostingField{}
	return f, row.Scan(&f.ID, &f.Key, &f.FieldType, &f.Title, &f.Description, &f.IsActive, &f.InUse, &f.CreatedAt, &f.UpdatedAt)
}

func (r *postingRepo) ListFields(ctx context.Context) ([]*domain.PostingField, error) {
	rows, err := r.db.Query(ctx, fieldSelect+` ORDER BY f.field_type, f.key`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.PostingField{}
	for rows.Next() {
		f, err := scanField(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *postingRepo) GetField(ctx context.Context, id uuid.UUID) (*domain.PostingField, error) {
	f, err := scanField(r.db.QueryRow(ctx, fieldSelect+` WHERE f.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return f, nil
}

func (r *postingRepo) CreateField(ctx context.Context, f *domain.PostingField) (*domain.PostingField, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		INSERT INTO posting_field_definitions (key, field_type, title, description, is_active)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, f.Key, f.FieldType, f.Title, f.Description, f.IsActive).Scan(&id)
	if isUniqueViolation(err) {
		return nil, apperror.New("POSTING_FIELD_KEY_TAKEN", "کلید «"+f.Key+"» قبلاً تعریف شده است", 409)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetField(ctx, id)
}

func (r *postingRepo) UpdateField(ctx context.Context, f *domain.PostingField) (*domain.PostingField, error) {
	_, err := r.db.Exec(ctx, `
		UPDATE posting_field_definitions SET key = $2, field_type = $3, title = $4, description = $5, is_active = $6, updated_at = NOW()
		 WHERE id = $1`, f.ID, f.Key, f.FieldType, f.Title, f.Description, f.IsActive)
	if isUniqueViolation(err) {
		return nil, apperror.New("POSTING_FIELD_KEY_TAKEN", "کلید «"+f.Key+"» قبلاً تعریف شده است", 409)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetField(ctx, f.ID)
}

func (r *postingRepo) DeleteField(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM posting_field_definitions WHERE id = $1`, id)
	if isFKViolation(err) {
		return apperror.New("POSTING_FIELD_IN_USE", "این فیلد استفاده شده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ═══ مدیریت پلتفرم: نوع سند ═══════════════════════════════════════════

const docTypeInUse = `, EXISTS (SELECT 1 FROM journal_entries je WHERE je.posting_document_type_id = d.id)`

func (r *postingRepo) ListDocumentTypes(ctx context.Context) ([]*domain.PostingDocumentType, error) {
	rows, err := r.db.Query(ctx, `SELECT `+docTypeCols+docTypeInUse+docTypeFrom+` ORDER BY COALESCE(g.sort_order, 9999), d.code`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.PostingDocumentType{}
	for rows.Next() {
		d, err := scanDocType(rows, true)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *postingRepo) GetDocumentType(ctx context.Context, id uuid.UUID) (*domain.PostingDocumentType, error) {
	d, err := scanDocType(r.db.QueryRow(ctx, `SELECT `+docTypeCols+docTypeInUse+docTypeFrom+` WHERE d.id = $1`, id), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (r *postingRepo) CreateDocumentType(ctx context.Context, d *domain.PostingDocumentType) (*domain.PostingDocumentType, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		INSERT INTO posting_document_types (code, title, description_template) VALUES ($1, $2, $3) RETURNING id`,
		d.Code, d.Title, d.DescriptionTemplate).Scan(&id)
	if isUniqueViolation(err) {
		return nil, apperror.New("POSTING_CODE_TAKEN", "کد «"+d.Code+"» قبلاً تعریف شده است", 409)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetDocumentType(ctx, id)
}

func (r *postingRepo) UpdateDocumentType(ctx context.Context, d *domain.PostingDocumentType) (*domain.PostingDocumentType, error) {
	_, err := r.db.Exec(ctx, `
		UPDATE posting_document_types
		   SET code = $2, title = $3, description_template = $4, revision = revision + 1, updated_at = NOW()
		 WHERE id = $1`, d.ID, d.Code, d.Title, d.DescriptionTemplate)
	if isUniqueViolation(err) {
		return nil, apperror.New("POSTING_CODE_TAKEN", "کد «"+d.Code+"» قبلاً تعریف شده است", 409)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetDocumentType(ctx, d.ID)
}

func (r *postingRepo) SetDocumentTypeStatus(ctx context.Context, id uuid.UUID, status domain.PostingTemplateStatus) error {
	_, err := r.db.Exec(ctx, `
		UPDATE posting_document_types SET status = $2, revision = revision + 1, updated_at = NOW() WHERE id = $1`, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *postingRepo) DeleteDocumentType(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM posting_document_types WHERE id = $1`, id)
	if isFKViolation(err) {
		return apperror.New("POSTING_TYPE_IN_USE", "با این نوع سند، سند ثبت شده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ═══ قرارداد ═════════════════════════════════════════════════════════

func (r *postingRepo) ListContract(ctx context.Context, documentTypeID uuid.UUID) ([]*domain.PostingContractField, error) {
	rows, err := r.db.Query(ctx, contractSelect+` WHERE c.document_type_id = $1 ORDER BY c.sequence, f.key`, documentTypeID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return collectContract(rows)
}

func (r *postingRepo) ReplaceContract(ctx context.Context, documentTypeID uuid.UUID, fields []*domain.PostingContractField) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM posting_contract_fields WHERE document_type_id = $1`, documentTypeID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, f := range fields {
		if _, err := tx.Exec(ctx, `
			INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) VALUES ($1, $2, $3, $4)`,
			documentTypeID, f.FieldID, f.IsRequired, f.Sequence); err != nil {
			if isUniqueViolation(err) {
				return apperror.New("DUPLICATE_CONTRACT_FIELD", "یک فیلد دو بار در قرارداد آمده است", 400)
			}
			return apperror.ErrInternal.Wrap(err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE posting_document_types SET revision = revision + 1, updated_at = NOW() WHERE id = $1`, documentTypeID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ═══ ردیف‌های قالب ═══════════════════════════════════════════════════

func (r *postingRepo) ListTemplateLines(ctx context.Context, documentTypeID uuid.UUID, includeInactive bool) ([]*domain.PostingTemplateLine, error) {
	cond := ""
	if !includeInactive {
		cond = " AND l.is_active"
	}
	rows, err := r.db.Query(ctx, lineSelect(true)+` WHERE l.document_type_id = $1`+cond+` ORDER BY l.sequence`, documentTypeID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return collectLines(rows)
}

func (r *postingRepo) GetTemplateLine(ctx context.Context, id uuid.UUID) (*domain.PostingTemplateLine, error) {
	rows, err := r.db.Query(ctx, lineSelect(true)+` WHERE l.id = $1`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	list, err := collectLines(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, apperror.ErrNotFound
	}
	return list[0], nil
}

func lineArgs(l *domain.PostingTemplateLine) []any {
	return []any{l.DocumentTypeID, l.Sequence, strings.TrimSpace(l.Title), l.AmountFieldID, l.PostingSide,
		l.DefaultMoenCode, l.DetailSource, l.DefaultTafsiliID, l.DetailFieldID, l.DescriptionTemplate, l.IsActive}
}

func (r *postingRepo) CreateTemplateLine(ctx context.Context, l *domain.PostingTemplateLine) (*domain.PostingTemplateLine, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side,
			default_moen_code, detail_source, default_tafsili_id, detail_field_id, description_template, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`, lineArgs(l)...).Scan(&id)
	if err != nil {
		return nil, templateLineErr(err)
	}
	if _, err := r.db.Exec(ctx, `UPDATE posting_document_types SET revision = revision + 1, updated_at = NOW() WHERE id = $1`, l.DocumentTypeID); err != nil {
		return nil, templateLineErr(err)
	}
	return r.GetTemplateLine(ctx, id)
}

func (r *postingRepo) UpdateTemplateLine(ctx context.Context, l *domain.PostingTemplateLine) (*domain.PostingTemplateLine, error) {
	args := append([]any{l.ID}, lineArgs(l)[1:]...)
	_, err := r.db.Exec(ctx, `
		UPDATE posting_template_lines
		   SET sequence = $2, title = $3, amount_field_id = $4, posting_side = $5, default_moen_code = $6,
		       detail_source = $7, default_tafsili_id = $8, detail_field_id = $9, description_template = $10,
		       is_active = $11, updated_at = NOW()
		 WHERE id = $1`, args...)
	if err != nil {
		return nil, templateLineErr(err)
	}
	if _, err := r.db.Exec(ctx, `UPDATE posting_document_types SET revision = revision + 1, updated_at = NOW() WHERE id = $1`, l.DocumentTypeID); err != nil {
		return nil, templateLineErr(err)
	}
	return r.GetTemplateLine(ctx, l.ID)
}

func (r *postingRepo) DeleteTemplateLine(ctx context.Context, id uuid.UUID) error {
	var docID uuid.UUID
	err := r.db.QueryRow(ctx, `DELETE FROM posting_template_lines WHERE id = $1 RETURNING document_type_id`, id).Scan(&docID)
	if isFKViolation(err) {
		return apperror.New("TEMPLATE_LINE_IN_USE", "این ردیف در سندی استفاده شده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrNotFound
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	_, _ = r.db.Exec(ctx, `UPDATE posting_document_types SET revision = revision + 1, updated_at = NOW() WHERE id = $1`, docID)
	return nil
}

func templateLineErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23514":
			return apperror.New(pc.ErrTemplateIncomplete, "قاعده‌ی تفصیلی ردیف ناقص است (منبع تفصیلی با فیلد یا تفصیلی ثابت نمی‌خواند)", 400)
		case "23503":
			switch pe.ConstraintName {
			case "posting_template_lines_default_moen_code_fkey":
				return apperror.New("INVALID_REFERENCE", "حساب انتخاب‌شده در کدینگ پیش‌فرض نیست", 400)
			case "posting_template_lines_default_tafsili_id_fkey":
				return apperror.New("INVALID_REFERENCE", "تفصیلی انتخاب‌شده در کدینگ پیش‌فرض نیست", 400)
			case "posting_template_lines_amount_field_id_fkey":
				return apperror.New("INVALID_REFERENCE", "فیلد مبلغ انتخاب‌شده وجود ندارد", 400)
			case "posting_template_lines_detail_field_id_fkey":
				return apperror.New("INVALID_REFERENCE", "کلید تفصیلی انتخاب‌شده وجود ندارد", 400)
			}
			return apperror.New("INVALID_REFERENCE", "حساب، تفصیلی یا فیلد انتخاب‌شده معتبر نیست", 400)
		case "22P02", "22001":
			return apperror.New("INVALID_TEMPLATE_LINE", "مقدار نامعتبر در ردیف قالب: "+pe.Message, 400)
		}
	}
	return apperror.ErrInternal.Wrap(err)
}

// ═══ کاتالوگ کدینگ پیش‌فرض ═══════════════════════════════════════════

func (r *postingRepo) ListDefaultChart(ctx context.Context) ([]*domain.DefaultChartAccount, []*domain.DefaultChartTafsili, error) {
	rows, err := r.db.Query(ctx, `SELECT code, parent_code, level, name FROM coa_default_accounts ORDER BY code`)
	if err != nil {
		return nil, nil, apperror.ErrInternal.Wrap(err)
	}
	accounts := []*domain.DefaultChartAccount{}
	for rows.Next() {
		a := &domain.DefaultChartAccount{}
		if err := rows.Scan(&a.Code, &a.ParentCode, &a.Level, &a.Name); err != nil {
			rows.Close()
			return nil, nil, apperror.ErrInternal.Wrap(err)
		}
		accounts = append(accounts, a)
	}
	rows.Close()
	rows, err = r.db.Query(ctx, `SELECT id, type_id, moen_code, code, name FROM coa_default_tafsilis ORDER BY type_id, moen_code NULLS FIRST, code`)
	if err != nil {
		return nil, nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	tafsilis := []*domain.DefaultChartTafsili{}
	for rows.Next() {
		t := &domain.DefaultChartTafsili{}
		if err := rows.Scan(&t.ID, &t.TypeID, &t.MoenCode, &t.Code, &t.Name); err != nil {
			return nil, nil, apperror.ErrInternal.Wrap(err)
		}
		tafsilis = append(tafsilis, t)
	}
	return accounts, tafsilis, rows.Err()
}

// ═══ override شرکت ═══════════════════════════════════════════════════

func (r *postingRepo) ListOverrides(ctx context.Context, tenantID uuid.UUID) ([]*domain.CompanyPostingOverride, error) {
	rows, err := r.db.Query(ctx, `
		SELECT tenant_id, template_line_id, moen_id, tafsili_id, updated_at, updated_by
		  FROM company_posting_overrides WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.CompanyPostingOverride{}
	for rows.Next() {
		o := &domain.CompanyPostingOverride{}
		if err := rows.Scan(&o.TenantID, &o.TemplateLineID, &o.MoenID, &o.TafsiliID, &o.UpdatedAt, &o.UpdatedBy); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *postingRepo) UpsertOverride(ctx context.Context, o *domain.CompanyPostingOverride) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO company_posting_overrides (tenant_id, template_line_id, moen_id, tafsili_id, updated_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tenant_id, template_line_id)
		DO UPDATE SET moen_id = EXCLUDED.moen_id, tafsili_id = EXCLUDED.tafsili_id,
		              updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		o.TenantID, o.TemplateLineID, o.MoenID, o.TafsiliID, o.UpdatedBy)
	if isFKViolation(err) {
		return apperror.New("INVALID_REFERENCE", "حساب یا ردیف قالب معتبر نیست", 400)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *postingRepo) DeleteOverride(ctx context.Context, tenantID, templateLineID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM company_posting_overrides WHERE tenant_id = $1 AND template_line_id = $2`,
		tenantID, templateLineID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// LogAdmin — ممیزی اقدام مدیر پلتفرم روی قالب‌ها
func (r *postingRepo) LogAdmin(ctx context.Context, adminID uuid.UUID, entityType string, entityID uuid.UUID, action string, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	_, _ = r.db.Exec(ctx, `INSERT INTO posting_admin_audit (admin_id, entity_type, entity_id, action, detail) VALUES ($1, $2, $3, $4, $5)`,
		adminID, entityType, entityID, action, detail)
}

func (r *postingRepo) FindVoucherBySource(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) (*domain.PostingVoucherRef, error) {
	q := r.querier(tx)
	v := &domain.PostingVoucherRef{}
	err := q.QueryRow(ctx, `
		SELECT id, document_number, status, entry_date FROM journal_entries
		 WHERE tenant_id = $1 AND source_module = $2 AND source_document_type = $3 AND source_document_id = $4
		   AND deleted_at IS NULL AND status <> 'voided'`, tenantID, module, documentType, documentID).Scan(&v.VoucherID, &v.DocumentNumber, &v.Status, &v.EntryDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return v, nil
}

// VoidSourceVoucher — سند خودکار مدرک مبدأ را باطل می‌کند، فقط اگر موقت
// (یا پیش‌نویس) باشد. سند قطعی دست نمی‌خورد و وضعیتش برگردانده می‌شود تا
// موتور خطای دقیق بدهد. ابطال (نه حذف): ردپای ممیزی می‌ماند.
func (r *postingRepo) VoidSourceVoucher(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID, reason string) (string, error) {
	if err := checkMergedSource(ctx, tx, tenantID, module, documentType, documentID); err != nil {
		return "", err
	}
	var id uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `
		SELECT id, status::text FROM journal_entries
		 WHERE tenant_id = $1 AND source_module = $2 AND source_document_type = $3 AND source_document_id = $4 AND status <> 'voided'
		   AND deleted_at IS NULL
		 FOR UPDATE`, tenantID, module, documentType, documentID).Scan(&id, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	if status == "final" {
		return status, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE journal_entries SET status = 'voided', voided_at = NOW(), voided_by = $2, void_reason = $3,
	                          updated_at = NOW(), updated_by = $2 WHERE id = $1`, id, userID, reason); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return status, nil
}

//go:embed posting_export.sql
var postingExportSQL string

// ExportConfig — تعریف‌های پلتفرم (فیلدها، انواع سند با قرارداد و ردیف قالب،
// انواع عملیات انبار با نگاشت) بر اساس کلیدهای کسب‌وکار، نه UUID؛ تا در هر
// دیتابیسی قابل بازسازی باشد. فقط‌خواندنی.
func (r *postingRepo) ExportConfig(ctx context.Context) ([]byte, error) {
	var out []byte
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, postingExportSQL).Scan(&out)
	})
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}

func (r *postingRepo) DiscardSourceVoucher(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) (string, error) {
	if err := checkMergedSource(ctx, tx, tenantID, module, documentType, documentID); err != nil {
		return "", err
	}
	var id uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `
		SELECT id, status::text FROM journal_entries
		 WHERE tenant_id = $1 AND source_module = $2 AND source_document_type = $3 AND source_document_id = $4
		   AND deleted_at IS NULL
		 FOR UPDATE`, tenantID, module, documentType, documentID).Scan(&id, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	if status == "final" {
		return status, nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journal_entries WHERE id = $1`, id); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return "", apperror.New("VOUCHER_REFERENCED", "سند حسابداری این مدرک در سند دیگری (مثلاً ادغام اسناد) به کار رفته و حذف نمی‌شود", 409)
		}
		return "", apperror.ErrInternal.Wrap(err)
	}
	return status, nil
}

// querier — خواندن داده‌ی شرکت در تراکنش فراخوان (اگر هست): ماژولی که در همان تراکنش
// تفصیلی، دوره یا سند می‌سازد/حذف می‌کند و سند ثبت می‌کند، باید همان وضعیت را ببیند.
func (r *postingRepo) querier(tx pgx.Tx) interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
} {
	if tx != nil {
		return tx
	}
	return r.db
}

// ReverseSourceVoucher — ابطال سند خودکار یک مدرک مبدأ در تراکنش فراخوان:
// سند موقت ← باطل (مانند VoidSourceVoucher)؛ سند قطعی ← سند معکوس (ردیف‌ها و تفصیلی‌ها با جابه‌جایی
// بدهکار/بستانکار، source='reversal'، source_ref = سند اصلی) در دوره‌ی باز تاریخ ابطال. سند اصلی دست نمی‌خورد.
func (r *postingRepo) ReverseSourceVoucher(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID string, date time.Time, reason string) (string, *uuid.UUID, error) {
	if err := checkMergedSource(ctx, tx, tenantID, module, documentType, documentID); err != nil {
		return "", nil, err
	}
	var id, fyID uuid.UUID
	var status string
	var docNum int
	var srcNumber *string
	err := tx.QueryRow(ctx, `SELECT id, status, document_number, fiscal_year_id, source_document_number FROM journal_entries
	                         WHERE tenant_id = $1 AND source_module = $2 AND source_document_type = $3 AND source_document_id = $4
	                           AND deleted_at IS NULL AND status <> 'voided' FOR UPDATE`,
		tenantID, module, documentType, documentID).Scan(&id, &status, &docNum, &fyID, &srcNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return "none", nil, nil
	}
	if err != nil {
		return "", nil, apperror.ErrInternal.Wrap(err)
	}
	if status != "final" {
		if _, err := r.VoidSourceVoucher(ctx, tx, tenantID, userID, module, documentType, documentID, reason); err != nil {
			return "", nil, err
		}
		return "voided", nil, nil
	}
	period, err := r.FindPeriod(ctx, tx, tenantID, date)
	if err != nil {
		return "", nil, err
	}
	if period == nil || period.Status != domain.FYOpen {
		return "", nil, apperror.New("ACCOUNTING_PERIOD_CLOSED", "برای تاریخ ابطال دوره‌ی مالی باز وجود ندارد؛ سند معکوس ثبت نشد", 422)
	}
	num, err := allocateNextNumberTx(ctx, tx, tenantID, period.ID, domain.SequenceDocument)
	if err != nil {
		return "", nil, apperror.ErrInternal.Wrap(err)
	}
	desc := fmt.Sprintf("معکوس سند شماره %d", docNum)
	if reason != "" {
		desc += " — " + reason
	}
	var rev uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO journal_entries (tenant_id, fiscal_year_id, document_number, entry_date, description, status, source, source_ref,
		       total_debit, total_credit, created_by, posting_document_type_id, source_module, source_document_type, source_document_id, source_document_number)
		SELECT tenant_id, $2, $3, $4, $5, 'temp', 'reversal', id, total_credit, total_debit, $6, posting_document_type_id,
		       source_module, source_document_type || '.REVERSAL', source_document_id, source_document_number
		  FROM journal_entries WHERE id = $1 RETURNING id`, id, period.ID, num, date, desc, userID).Scan(&rev); err != nil {
		return "", nil, apperror.ErrInternal.Wrap(fmt.Errorf("insert reversal: %w", err))
	}
	if _, err := tx.Exec(ctx, `
		WITH src AS (SELECT id, gen_random_uuid() AS nid, line_no, account_id, description, debit, credit, template_line_id
		               FROM journal_lines WHERE entry_id = $1),
		     ins AS (INSERT INTO journal_lines (id, entry_id, line_no, account_id, description, debit, credit, template_line_id)
		             SELECT nid, $2, line_no, account_id, 'معکوس: ' || COALESCE(description, ''), credit, debit, template_line_id FROM src RETURNING id)
		INSERT INTO journal_line_tafsilis (line_id, tafsili_id, sort_order)
		SELECT src.nid, t.tafsili_id, t.sort_order FROM src JOIN journal_line_tafsilis t ON t.line_id = src.id`, id, rev); err != nil {
		return "", nil, apperror.ErrInternal.Wrap(fmt.Errorf("insert reversal lines: %w", err))
	}
	return "reversed", &rev, nil
}

func checkMergedSource(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM journal_entries WHERE tenant_id=$1 AND source_module=$2 AND source_document_type=$3 AND source_document_id=$4 AND merged_into_entry_id IS NOT NULL)`, tenantID, module, documentType, documentID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return apperror.New("SOURCE_VOUCHER_MERGED", "سند حسابداری این مدرک ادغام شده است؛ ابتدا ادغام را بازگردانید", 409)
	}
	return nil
}
