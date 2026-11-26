package moadian

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/shopspring/decimal"
)

const maxOfficialCatalogZIP = 512 << 20

type OfficialCatalog struct{ db *pgxpool.Pool }

func NewOfficialCatalog(db *pgxpool.Pool) *OfficialCatalog { return &OfficialCatalog{db: db} }

type OfficialCatalogItem struct {
	Code               string          `json:"code"`
	Description        string          `json:"description"`
	VATRate            decimal.Decimal `json:"vat_rate"`
	Taxable            bool            `json:"taxable"`
	TaxableLabel       string          `json:"taxable_label"`
	RunDate            int             `json:"run_date"`
	ExpirationDate     *int            `json:"expiration_date"`
	IdentifierType     string          `json:"identifier_type"`
	PricingDescription string          `json:"pricing_description"`
}

type OfficialCatalogSearchResult struct {
	Items      []OfficialCatalogItem `json:"items"`
	HasMore    bool                  `json:"has_more"`
	NextOffset int                   `json:"next_offset"`
}

type OfficialUnit struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	DocumentVersion string `json:"document_version"`
	DocumentDate    int    `json:"document_date"`
	Active          bool   `json:"active"`
}

type CatalogImportResult struct {
	FullSnapshot    bool       `json:"full_snapshot"`
	ID              uuid.UUID  `json:"id"`
	SourceFile      string     `json:"source_file"`
	SourceSHA256    string     `json:"source_sha256"`
	SourceTimestamp *time.Time `json:"source_timestamp"`
	Status          string     `json:"status"`
	RowCount        int64      `json:"row_count"`
	RejectedCount   int64      `json:"rejected_count"`
	CreatedAt       time.Time  `json:"created_at"`
	CompletedAt     *time.Time `json:"completed_at"`
}

type CatalogStatus struct {
	CurrentRows int64                `json:"current_rows"`
	Codes       int64                `json:"codes"`
	LastImport  *CatalogImportResult `json:"last_import"`
}

var catalogTimestampRE = regexp.MustCompile(`product_all_(\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2})`)

func normalizeOfficialText(value string) string {
	value = strings.TrimSpace(strings.TrimPrefix(value, "\ufeff"))
	value = strings.Map(func(r rune) rune {
		switch r {
		case 'ي', 'ى':
			return 'ی'
		case 'ك':
			return 'ک'
		case '\u200c', '-', '_', '/', '\\', '(', ')', '[', ']', '{', '}', '،', ',', '.', ':', ';', '%':
			return ' '
		}
		if unicode.IsSpace(r) {
			return ' '
		}
		return unicode.ToLower(r)
	}, value)
	return strings.Join(strings.Fields(value), " ")
}

func parseJalaliInt(value string, required bool) (*int, error) {
	value = normalizeTaxDigits(value)
	if value == "" {
		if required {
			return nil, errors.New("تاریخ الزامی خالی است")
		}
		return nil, nil
	}
	digits := strings.NewReplacer("-", "", "/", "").Replace(value)
	if len(digits) != 8 {
		return nil, fmt.Errorf("تاریخ شمسی نامعتبر %q", value)
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < 13000101 || n > 16001230 {
		return nil, fmt.Errorf("تاریخ شمسی نامعتبر %q", value)
	}
	return &n, nil
}

func sourceTimestamp(name string) *time.Time {
	m := catalogTimestampRE.FindStringSubmatch(name)
	if len(m) != 2 {
		return nil
	}
	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02T15-04-05", m[1], location)
	if err != nil {
		return nil
	}
	return &t
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type catalogCSVSource struct {
	r          *csv.Reader
	values     []any
	err        error
	row        int64
	header     bool
	rejections []catalogRejection
}

type catalogRejection struct {
	row    int64
	code   string
	reason string
	record []string
}

const maxCatalogRejections = 1000

func newCatalogCSVSource(r io.Reader) *catalogCSVSource {
	c := csv.NewReader(r)
	c.ReuseRecord = true
	c.FieldsPerRecord = 10
	c.LazyQuotes = true
	return &catalogCSVSource{r: c}
}

func (s *catalogCSVSource) Next() bool {
	for {
		record, err := s.r.Read()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				s.err = fmt.Errorf("ردیف %d فایل CSV: %w", s.row+2, err)
			}
			return false
		}
		if !s.header {
			s.header = true
			if strings.TrimPrefix(record[0], "\ufeff") != "ID" || record[1] != "DescriptionOfID" || record[2] != "Vat" {
				s.err = fmt.Errorf("ستون‌های فایل کاتالوگ رسمی شناخته نشد")
				return false
			}
			continue
		}
		s.row++
		code := normalizeTaxDigits(record[0])
		if !taxCodeRe.MatchString(code) {
			if len(s.rejections) >= maxCatalogRejections {
				s.err = fmt.Errorf("تعداد شناسه‌های نامعتبر فایل از حد مجاز %d بیشتر است", maxCatalogRejections)
				return false
			}
			s.rejections = append(s.rejections, catalogRejection{
				row: s.row + 1, code: record[0], reason: "شناسه کالا/خدمت باید دقیقاً ۱۳ رقم باشد",
				record: append([]string(nil), record...),
			})
			continue
		}
		description := strings.TrimSpace(record[1])
		vat, err := decimal.NewFromString(normalizeTaxDigits(record[2]))
		if err != nil || vat.IsNegative() || vat.GreaterThan(decimal.NewFromInt(100)) {
			s.err = fmt.Errorf("ردیف %d: نرخ مالیات %q معتبر نیست", s.row+1, record[2])
			return false
		}
		runDate, err := parseJalaliInt(record[4], true)
		if err != nil {
			s.err = fmt.Errorf("ردیف %d: %w", s.row+1, err)
			return false
		}
		expires, err := parseJalaliInt(record[5], false)
		if err != nil {
			s.err = fmt.Errorf("ردیف %d: %w", s.row+1, err)
			return false
		}
		created, err := parseJalaliInt(record[6], false)
		if err != nil {
			s.err = fmt.Errorf("ردیف %d: %w", s.row+1, err)
			return false
		}
		edited, err := parseJalaliInt(record[7], false)
		if err != nil {
			s.err = fmt.Errorf("ردیف %d: %w", s.row+1, err)
			return false
		}
		taxableLabel := strings.TrimSpace(record[3])
		taxable := strings.Contains(taxableLabel, "مشمول") && !strings.Contains(taxableLabel, "معاف")
		s.values = []any{code, *runDate, description, normalizeOfficialText(description), vat, taxable, taxableLabel, expires, created, edited,
			strings.TrimSpace(record[8]), strings.TrimSpace(record[9]), true, s.row + 1}
		return true
	}
}

func (s *catalogCSVSource) Values() ([]any, error) { return s.values, nil }
func (s *catalogCSVSource) Err() error             { return s.err }

func openCatalogCSV(path string) (*zip.ReadCloser, io.Reader, string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, nil, "", fmt.Errorf("فایل باید ZIP معتبر باشد: %w", err)
	}
	for _, f := range z.File {
		if f.FileInfo().IsDir() || !strings.EqualFold(filepath.Ext(f.Name), ".csv") {
			continue
		}
		if f.UncompressedSize64 > 4<<30 {
			z.Close()
			return nil, nil, "", errors.New("حجم CSV از حد مجاز ۴ گیگابایت بیشتر است")
		}
		r, err := f.Open()
		if err != nil {
			z.Close()
			return nil, nil, "", err
		}
		return z, r, f.Name, nil
	}
	z.Close()
	return nil, nil, "", errors.New("فایل CSV داخل ZIP یافت نشد")
}

// ImportZIP atomically merges a complete official snapshot. CSV is streamed
// directly to PostgreSQL COPY, so million-row files are never held in memory.
func (c *OfficialCatalog) ImportZIP(ctx context.Context, path, displayName string) (*CatalogImportResult, error) {
	return c.importZIP(ctx, path, displayName, true)
}

func (c *OfficialCatalog) ImportSupplementZIP(ctx context.Context, path, displayName string) (*CatalogImportResult, error) {
	return c.importZIP(ctx, path, displayName, false)
}

func (c *OfficialCatalog) importZIP(ctx context.Context, path, displayName string, fullSnapshot bool) (*CatalogImportResult, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxOfficialCatalogZIP {
		return nil, bad("TAX_CATALOG_TOO_LARGE", "حجم فایل ZIP کاتالوگ بیش از ۵۱۲ مگابایت است")
	}
	sha, err := fileSHA256(path)
	if err != nil {
		return nil, err
	}
	if displayName == "" {
		displayName = filepath.Base(path)
	}
	// A full snapshot changes the global "latest" marker. Serialize imports so
	// two administrators cannot race and leave a mixed current snapshot.
	lockConn, err := c.db.Acquire(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer lockConn.Release()
	if _, err := lockConn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('rekar_tax_official_catalog_import'))`); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtext('rekar_tax_official_catalog_import'))`)
	}()

	old, oldErr := importByHash(ctx, lockConn, sha)
	if oldErr == nil && old.Status == "completed" && (old.FullSnapshot || !fullSnapshot) {
		return old, nil
	}
	if oldErr != nil && !errors.Is(oldErr, pgx.ErrNoRows) {
		return nil, catalogImportError("خواندن سابقه فایل", oldErr)
	}
	z, csvReader, csvName, err := openCatalogCSV(path)
	if err != nil {
		return nil, bad("TAX_CATALOG_ZIP_INVALID", err.Error())
	}
	defer z.Close()
	if closer, ok := csvReader.(io.Closer); ok {
		defer closer.Close()
	}
	importID := uuid.New()
	ts := sourceTimestamp(csvName)
	if oldErr == nil {
		// A process may have stopped after recording a running/failed import.
		// Reuse its audit identity and make the same file safely retryable.
		importID = old.ID
		if _, err := lockConn.Exec(ctx, `UPDATE tax_official_catalog_imports
			SET source_file=$2,source_timestamp=$3,full_snapshot=$4,status='running',row_count=0,rejected_count=0,error_message=NULL,created_at=NOW(),completed_at=NULL
			WHERE id=$1`, importID, displayName, ts, fullSnapshot); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	} else if _, err := lockConn.Exec(ctx, `INSERT INTO tax_official_catalog_imports(id,source_file,source_sha256,source_timestamp,full_snapshot) VALUES($1,$2,$3,$4,$5)`, importID, displayName, sha, ts, fullSnapshot); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	var tx pgx.Tx
	stage := "آغاز پردازش"
	fail := func(cause error) (*CatalogImportResult, error) {
		auditCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if tx != nil {
			_ = tx.Rollback(auditCtx)
		}
		_, _ = lockConn.Exec(auditCtx, `UPDATE tax_official_catalog_imports SET status='failed',error_message=$2,completed_at=NOW() WHERE id=$1`, importID, cause.Error())
		return nil, catalogImportError(stage, cause)
	}
	tx, err = lockConn.Begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	stage = "آماده‌سازی ردیف‌های فایل"
	// Do not use LIKE here: it would copy the NOT NULL constraint of
	// last_seen_import_id although that value is only attached while merging
	// the staged snapshot below.
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE tax_official_items_stage ON COMMIT DROP AS
		SELECT code,run_date,description,search_text,vat_rate,taxable,taxable_label,
			expiration_date,create_date,last_edit_date,identifier_type,pricing_description,present_in_latest,
			0::bigint AS source_row
		FROM tax_official_items WITH NO DATA`); err != nil {
		return fail(err)
	}
	source := newCatalogCSVSource(csvReader)
	columns := []string{"code", "run_date", "description", "search_text", "vat_rate", "taxable", "taxable_label", "expiration_date", "create_date", "last_edit_date", "identifier_type", "pricing_description", "present_in_latest", "source_row"}
	count, err := tx.CopyFrom(ctx, pgx.Identifier{"tax_official_items_stage"}, columns, source)
	if err == nil {
		err = source.Err()
	}
	if err != nil {
		return fail(bad("TAX_CATALOG_CSV_INVALID", err.Error()))
	}
	if count == 0 {
		return fail(bad("TAX_CATALOG_EMPTY", "فایل کاتالوگ هیچ ردیفی ندارد"))
	}
	stage = "بررسی ردیف‌های تکراری و نامعتبر"
	if _, err = tx.Exec(ctx, `DELETE FROM tax_official_catalog_rejections WHERE import_id=$1`, importID); err != nil {
		return fail(err)
	}
	if len(source.rejections) > 0 {
		rows := make([][]any, 0, len(source.rejections))
		for _, rejected := range source.rejections {
			rows = append(rows, []any{importID, rejected.row, rejected.code, rejected.reason, rejected.record})
		}
		if _, err = tx.CopyFrom(ctx, pgx.Identifier{"tax_official_catalog_rejections"},
			[]string{"import_id", "row_number", "raw_code", "reason", "raw_record"}, pgx.CopyFromRows(rows)); err != nil {
			return fail(err)
		}
	}
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE tax_official_items_unique ON COMMIT DROP AS
		SELECT DISTINCT ON(code,run_date) * FROM tax_official_items_stage
		ORDER BY code,run_date,source_row DESC`); err != nil {
		return fail(err)
	}
	if _, err = tx.Exec(ctx, `CREATE UNIQUE INDEX ON tax_official_items_unique(code,run_date)`); err != nil {
		return fail(err)
	}
	duplicateTag, err := tx.Exec(ctx, `
		INSERT INTO tax_official_catalog_rejections(import_id,row_number,raw_code,reason,raw_record)
		SELECT $1,s.source_row,s.code,'ترکیب شناسه و تاریخ اجرا در همین فایل تکراری است',
			ARRAY[s.code,s.description,s.vat_rate::text,s.taxable_label,s.run_date::text,COALESCE(s.expiration_date::text,''),
			COALESCE(s.create_date::text,''),COALESCE(s.last_edit_date::text,''),s.identifier_type,s.pricing_description]
		FROM tax_official_items_stage s
		JOIN tax_official_items_unique u USING(code,run_date)
		WHERE s.source_row<>u.source_row`, importID)
	if err != nil {
		return fail(err)
	}
	var importedCount int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tax_official_items_unique`).Scan(&importedCount); err != nil {
		return fail(err)
	}
	stage = "ثبت شناسه‌ها"
	if _, err = tx.Exec(ctx, `
		INSERT INTO tax_official_items(code,run_date,description,search_text,vat_rate,taxable,taxable_label,expiration_date,create_date,last_edit_date,identifier_type,pricing_description,present_in_latest,last_seen_import_id)
		SELECT code,run_date,description,search_text,vat_rate,taxable,taxable_label,expiration_date,create_date,last_edit_date,identifier_type,pricing_description,TRUE,$1
		FROM tax_official_items_unique
		ON CONFLICT(code,run_date) DO UPDATE SET description=EXCLUDED.description,search_text=EXCLUDED.search_text,vat_rate=EXCLUDED.vat_rate,
			taxable=EXCLUDED.taxable,taxable_label=EXCLUDED.taxable_label,expiration_date=EXCLUDED.expiration_date,create_date=EXCLUDED.create_date,
			last_edit_date=EXCLUDED.last_edit_date,identifier_type=EXCLUDED.identifier_type,pricing_description=EXCLUDED.pricing_description,
			present_in_latest=TRUE,last_seen_import_id=$1,updated_at=NOW()`, importID); err != nil {
		return fail(err)
	}
	if fullSnapshot {
		stage = "غیرفعال‌کردن ردیف‌های غایب در نسخه کامل"
		if _, err = tx.Exec(ctx, `UPDATE tax_official_items SET present_in_latest=FALSE,updated_at=NOW() WHERE last_seen_import_id<>$1 AND present_in_latest`, importID); err != nil {
			return fail(err)
		}
	}
	stage = "تکمیل ورود کاتالوگ"
	rejectedCount := int64(len(source.rejections)) + duplicateTag.RowsAffected()
	if _, err = tx.Exec(ctx, `UPDATE tax_official_catalog_imports SET status='completed',row_count=$2,rejected_count=$3,completed_at=NOW() WHERE id=$1`, importID, importedCount, rejectedCount); err != nil {
		return fail(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fail(err)
	}
	result, err := importByHash(ctx, lockConn, sha)
	if err != nil {
		return nil, catalogImportError("بازخوانی نتیجه ورود", err)
	}
	return result, nil
}

func catalogImportError(stage string, cause error) error {
	if _, ok := apperror.IsAppError(cause); ok {
		return cause
	}
	message := "ورود کاتالوگ در مرحلهٔ «" + stage + "» ناموفق بود"
	var pgErr *pgconn.PgError
	if errors.As(cause, &pgErr) {
		message += " (SQLSTATE " + pgErr.Code + ")"
	}
	return apperror.Wrap(cause, "TAX_CATALOG_IMPORT_FAILED", message)
}

func scanImport(row pgx.Row) (*CatalogImportResult, error) {
	var x CatalogImportResult
	err := row.Scan(&x.ID, &x.SourceFile, &x.SourceSHA256, &x.SourceTimestamp, &x.Status, &x.RowCount, &x.RejectedCount, &x.CreatedAt, &x.CompletedAt, &x.FullSnapshot)
	return &x, err
}

func importByHash(ctx context.Context, conn *pgxpool.Conn, sha string) (*CatalogImportResult, error) {
	return scanImport(conn.QueryRow(ctx, `SELECT id,source_file,source_sha256,source_timestamp,status,row_count,rejected_count,created_at,completed_at,full_snapshot FROM tax_official_catalog_imports WHERE source_sha256=$1`, sha))
}

func (c *OfficialCatalog) Status(ctx context.Context) (*CatalogStatus, error) {
	var out CatalogStatus
	if err := c.db.QueryRow(ctx, `SELECT count(*),count(DISTINCT code) FROM tax_official_items WHERE present_in_latest`).Scan(&out.CurrentRows, &out.Codes); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	last, err := scanImport(c.db.QueryRow(ctx, `SELECT id,source_file,source_sha256,source_timestamp,status,row_count,rejected_count,created_at,completed_at,full_snapshot FROM tax_official_catalog_imports ORDER BY created_at DESC LIMIT 1`))
	if err == nil {
		out.LastImport = last
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &out, nil
}

func (c *OfficialCatalog) Search(ctx context.Context, query string, atJalali, limit, offset int) (*OfficialCatalogSearchResult, error) {
	rawQuery := normalizeTaxDigits(query)
	query = normalizeOfficialText(rawQuery)
	if len([]rune(query)) < 2 {
		return nil, bad("TAX_CATALOG_QUERY_SHORT", "برای جست‌وجو حداقل دو حرف یا رقم وارد کنید")
	}
	if len([]rune(query)) > 120 {
		return nil, bad("TAX_CATALOG_QUERY_LONG", "عبارت جست‌وجو حداکثر ۱۲۰ نویسه است")
	}
	if atJalali == 0 {
		y, m, d := jalaliToday()
		atJalali = y*10000 + m*100 + d
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 || offset > 10_000 {
		return nil, bad("TAX_CATALOG_OFFSET_INVALID", "موقعیت صفحه جست‌وجو معتبر نیست")
	}

	args := []any{query, atJalali}
	match := "(code=$1 OR code LIKE $1||'%')"
	rank := "CASE WHEN i.code=$1 THEN 0 ELSE 1 END, i.code"
	indexedFilter, indexedRank := "", ""
	if strings.Trim(query, "0123456789") != "" {
		name, volume := catalogQueryVolume(rawQuery)
		terms := strings.Fields(normalizeOfficialText(name))
		conditions := []string{}
		if volume != "" {
			args = append(args, volume)
			conditions = append(conditions, `volumes_ml <> '{}' AND volumes_ml @> ARRAY[$3::text::numeric]`)
		}
		var earlyTerms []string
		var nameMatch string
		indexedConditions := append([]string(nil), conditions...)
		for _, term := range terms {
			args = append(args, term)
			param := fmt.Sprintf("$%d", len(args))
			condition := "search_text LIKE '%'||" + param + "||'%'"
			conditions = append(conditions, condition)
			if nameMatch == "" {
				nameMatch = "split_part(search_text,' ',1)=" + param
				indexedConditions = append(indexedConditions, nameMatch)
			} else {
				indexedConditions = append(indexedConditions, condition)
			}
			earlyTerms = append(earlyTerms, "CASE WHEN "+param+" = ANY ((string_to_array(i.search_text,' '))[1:5]) THEN 1 ELSE 0 END")
		}
		match = strings.Join(conditions, " AND ")
		rank = "CASE WHEN i.search_text=$1 THEN 0 ELSE 1 END, i.code"
		if len(terms) > 0 {
			args = append(args, strings.Join(terms, " "))
			titleParam := fmt.Sprintf("$%d", len(args))
			prefixRank := "CASE WHEN i.search_text=$1 OR i.search_text LIKE $1||' %' THEN 0 ELSE 1 END, "
			titleRank := "CASE WHEN trim(translate(lower(split_part(split_part(i.description, '،', 1), ',', 1)), 'يىك‌', 'ییک '))=" + titleParam + " THEN 0 ELSE 1 END, "
			tieBreak := "CASE WHEN ' '||i.search_text||' ' LIKE '% '||$1||' %' THEN 0 ELSE 1 END, length(i.description),i.code"
			rank = "CASE WHEN " + nameMatch + " THEN 0 ELSE 1 END, " + prefixRank + "(" + strings.Join(earlyTerms, "+") + ") DESC, " + titleRank + tieBreak
			indexedFilter = strings.Join(indexedConditions, " AND ")
			indexedRank = prefixRank
			// The first word matches every row on this path, so only score the remaining terms.
			if len(earlyTerms) > 1 {
				indexedRank += "(" + strings.Join(earlyTerms[1:], "+") + ") DESC, "
			}
			indexedRank += titleRank + tieBreak
		}
	}
	args = append(args, limit+1, offset)
	page := fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	buildQuery := func(filter, order string) string {
		return `SELECT i.code,i.description,i.vat_rate,i.taxable,i.taxable_label,i.run_date,i.expiration_date,i.identifier_type,i.pricing_description
			FROM tax_official_items i
			WHERE i.present_in_latest AND i.run_date <= $2 AND (i.expiration_date IS NULL OR i.expiration_date >= $2)
				AND ` + filter + `
				AND NOT EXISTS (
					SELECT FROM tax_official_items newer
					WHERE newer.code=i.code AND newer.present_in_latest
					  AND newer.run_date>i.run_date AND newer.run_date <= $2
					  AND (newer.expiration_date IS NULL OR newer.expiration_date >= $2))
			ORDER BY ` + order + page
	}
	// Most first pages can be answered entirely from the indexed name group.
	// Fall back to the full ranking if that group cannot fill this page.
	if indexedFilter != "" {
		first, err := c.catalogPage(ctx, buildQuery(indexedFilter, indexedRank), args, limit, offset)
		if err != nil || first.HasMore {
			return first, err
		}
	}
	return c.catalogPage(ctx, buildQuery(match, rank), args, limit, offset)
}

func (c *OfficialCatalog) catalogPage(ctx context.Context, sql string, args []any, limit, offset int) (*OfficialCatalogSearchResult, error) {
	rows, err := c.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]OfficialCatalogItem, 0, limit+1)
	for rows.Next() {
		var x OfficialCatalogItem
		if err := rows.Scan(&x.Code, &x.Description, &x.VATRate, &x.Taxable, &x.TaxableLabel, &x.RunDate, &x.ExpirationDate, &x.IdentifierType, &x.PricingDescription); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return &OfficialCatalogSearchResult{Items: out, HasMore: hasMore, NextOffset: offset + len(out)}, nil
}

func jalaliToday() (int, int, int) {
	return jalali.FromGregorian(time.Now())
}

func (c *OfficialCatalog) Units(ctx context.Context) ([]OfficialUnit, error) {
	rows, err := c.db.Query(ctx, `SELECT code,name,document_version,document_date,is_active FROM tax_official_units ORDER BY name,code`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []OfficialUnit{}
	for rows.Next() {
		var x OfficialUnit
		if err := rows.Scan(&x.Code, &x.Name, &x.DocumentVersion, &x.DocumentDate, &x.Active); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
