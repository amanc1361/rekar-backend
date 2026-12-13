package moadian

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian/official"
	"github.com/shopspring/decimal"
)

// وضعیت‌های داخلی صف
const (
	StatusReady     = "ready"
	StatusSending   = "sending"
	StatusSubmitted = "submitted"
	StatusAccepted  = "accepted"
	StatusRejected  = "rejected"
	StatusSendError = "send_error"
	StatusWithdrawn = "withdrawn"
)

// sendable — فقط این وضعیت‌ها ارسال/تلاش مجدد می‌شوند (ارسال‌شده دوباره ارسال نمی‌شود)
var sendable = map[string]bool{StatusReady: true, StatusSendError: true, StatusRejected: true}

func pastOrdinarySubmissionWindow(sourceDate, now time.Time) bool {
	return now.Sub(issuedAt(sourceDate, time.Time{})) > ordinarySubmissionWindow
}

type Submission struct {
	ID                   uuid.UUID           `json:"id"`
	APIVersion           string              `json:"api_version"`
	SourceType           string              `json:"source_type"`
	SourceID             uuid.UUID           `json:"source_id"`
	SourceNumber         string              `json:"source_number"`
	SourceDate           time.Time           `json:"source_date"`
	PartyName            string              `json:"party_name"`
	TotalAmount          decimal.Decimal     `json:"total_amount"`
	TaxAmount            decimal.Decimal     `json:"tax_amount"`
	Status               string              `json:"status"`
	OfficialReference    string              `json:"official_reference"`
	OfficialUID          string              `json:"official_uid"`
	OfficialTaxID        string              `json:"official_tax_id"`
	OfficialStatus       string              `json:"official_status"`
	SubmittedAt          *time.Time          `json:"submitted_at"`
	LastInquiryAt        *time.Time          `json:"last_inquiry_at"`
	LastResponseCode     string              `json:"last_response_code"`
	LastResponseMessage  string              `json:"last_response_message"`
	RetryCount           int                 `json:"retry_count"`
	InvoiceType          int                 `json:"invoice_type"`
	InvoicePattern       int                 `json:"invoice_pattern"`
	InvoiceSubject       int                 `json:"invoice_subject"`
	InvoiceAdapter       string              `json:"invoice_adapter"`
	InvoiceSchemaVersion int                 `json:"invoice_schema_version"`
	OfficialErrors       json.RawMessage     `json:"official_errors"`
	OfficialWarnings     json.RawMessage     `json:"official_warnings"`
	WorkbenchData        json.RawMessage     `json:"workbench_data"`
	SendRule             string              `json:"send_rule"`
	RegisteredAt         *time.Time          `json:"registered_at"`
	Article9ConfirmedBy  *uuid.UUID          `json:"article9_confirmed_by"`
	Article9ConfirmedAt  *time.Time          `json:"article9_confirmed_at"`
	Document             *contract.Candidate `json:"document,omitempty"`
	Attempts             []Attempt           `json:"attempts,omitempty"`
}

type Attempt struct {
	Kind              string    `json:"kind"`
	AttemptedAt       time.Time `json:"attempted_at"`
	Result            string    `json:"result"`
	ResponseCode      string    `json:"response_code"`
	ResponseMessage   string    `json:"response_message"`
	TrackingReference string    `json:"tracking_reference"`
}

type Queue struct {
	db       *pgxpool.Pool
	gw       Gateway
	settings *Settings
}

func NewQueue(db *pgxpool.Pool, gw Gateway, settings *Settings) *Queue {
	return &Queue{db: db, gw: gw, settings: settings}
}

const subCols = `id, api_version, source_type, source_id, source_number, source_date, party_name, total_amount, tax_amount, status,
	COALESCE(official_reference, ''), COALESCE(official_uid::text, ''), COALESCE(official_tax_id, ''), COALESCE(official_status, ''), submitted_at, last_inquiry_at,
	COALESCE(last_response_code, ''), COALESCE(last_response_message, ''), retry_count,
	invoice_type, invoice_pattern, invoice_subject, invoice_adapter, invoice_schema_version, official_errors, official_warnings, workbench_data,
	send_rule, registered_at, article9_confirmed_by, article9_confirmed_at`

func scanSub(row pgx.Row) (*Submission, error) {
	s := &Submission{}
	err := row.Scan(&s.ID, &s.APIVersion, &s.SourceType, &s.SourceID, &s.SourceNumber, &s.SourceDate, &s.PartyName, &s.TotalAmount, &s.TaxAmount, &s.Status,
		&s.OfficialReference, &s.OfficialUID, &s.OfficialTaxID, &s.OfficialStatus, &s.SubmittedAt, &s.LastInquiryAt, &s.LastResponseCode, &s.LastResponseMessage, &s.RetryCount,
		&s.InvoiceType, &s.InvoicePattern, &s.InvoiceSubject, &s.InvoiceAdapter, &s.InvoiceSchemaVersion, &s.OfficialErrors, &s.OfficialWarnings, &s.WorkbenchData,
		&s.SendRule, &s.RegisteredAt, &s.Article9ConfirmedBy, &s.Article9ConfirmedAt)
	return s, err
}

var ListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"source_date":   {SQL: "source_date", Kind: listquery.Date},
		"source_type":   {SQL: "source_type", Kind: listquery.Enum},
		"source_number": {SQL: "source_number", Kind: listquery.Text, SortSQL: `substring(translate(source_number,'۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩','01234567890123456789') from '[0-9]+$')::numeric`},
		"party_name":    {SQL: "party_name", Kind: listquery.Text},
		"total_amount":  {SQL: "total_amount", Kind: listquery.Number},
		"tax_amount":    {SQL: "tax_amount", Kind: listquery.Number},
		"status":        {SQL: "status", Kind: listquery.Enum},
	},
	DefaultSort: "source_number",
	DefaultDesc: true,
	TieBreaker:  "source_number, id",
}

// List — صف (پیش‌فرض بدون خارج‌شده‌ها)
func (q *Queue) List(ctx context.Context, tenantID uuid.UUID, lq *listquery.Query, includeWithdrawn bool) ([]*Submission, int64, error) {
	conds, args := lq.Where(2)
	args = append([]any{tenantID}, args...)
	where := ` WHERE tenant_id = $1`
	if !includeWithdrawn {
		where += ` AND status <> 'withdrawn'`
	}
	for _, c := range conds {
		where += " AND " + c
	}
	var total int64
	if err := q.db.QueryRow(ctx, `SELECT count(*) FROM tax_submissions`+where, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	limit, largs := lq.LimitOffset(len(args) + 1)
	rows, err := q.db.Query(ctx, `SELECT `+subCols+` FROM tax_submissions`+where+lq.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Submission{}
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

// Get — جزئیات، نسخه‌ی عمومی سند و گزارش تلاش‌ها
func (q *Queue) Get(ctx context.Context, tenantID, id uuid.UUID) (*Submission, error) {
	var doc []byte
	s := &Submission{}
	err := q.db.QueryRow(ctx, `SELECT `+subCols+`, document FROM tax_submissions WHERE id = $1 AND tenant_id = $2`, id, tenantID).
		Scan(&s.ID, &s.APIVersion, &s.SourceType, &s.SourceID, &s.SourceNumber, &s.SourceDate, &s.PartyName, &s.TotalAmount, &s.TaxAmount, &s.Status,
			&s.OfficialReference, &s.OfficialUID, &s.OfficialTaxID, &s.OfficialStatus, &s.SubmittedAt, &s.LastInquiryAt, &s.LastResponseCode, &s.LastResponseMessage, &s.RetryCount,
			&s.InvoiceType, &s.InvoicePattern, &s.InvoiceSubject, &s.InvoiceAdapter, &s.InvoiceSchemaVersion, &s.OfficialErrors, &s.OfficialWarnings, &s.WorkbenchData,
			&s.SendRule, &s.RegisteredAt, &s.Article9ConfirmedBy, &s.Article9ConfirmedAt, &doc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TAX_SUBMISSION_NOT_FOUND", "صورتحساب یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	s.Document = &contract.Candidate{}
	if err := json.Unmarshal(doc, s.Document); err != nil {
		return nil, err
	}
	rows, err := q.db.Query(ctx, `SELECT kind, attempted_at, result, COALESCE(response_code, ''), COALESCE(response_message, ''), COALESCE(tracking_reference, '')
	                              FROM tax_submission_attempts WHERE submission_id = $1 ORDER BY attempted_at DESC LIMIT 50`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var a Attempt
		if err := rows.Scan(&a.Kind, &a.AttemptedAt, &a.Result, &a.ResponseCode, &a.ResponseMessage, &a.TrackingReference); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		s.Attempts = append(s.Attempts, a)
	}
	return s, nil
}

var (
	nationalIndividualRe = regexp.MustCompile(`^[0-9]{10}$`)
	nationalLegalRe      = regexp.MustCompile(`^[0-9]{11}$`)
	postalRe             = regexp.MustCompile(`^[0-9]{10}$`)
)

// validate — کامل بودن داده‌های لازم صورتحساب؛ هر ایراد با نشانی صورتحساب/ردیف
func (q *Queue) validate(ctx context.Context, tenantID uuid.UUID, d *contract.Candidate, settingsProblems []string) []string {
	ref := "صورتحساب " + d.SourceNumber
	var out []string
	for _, p := range settingsProblems {
		out = append(out, p)
	}
	if classifier, ok := q.gw.(InvoiceClassifier); ok {
		if _, err := classifier.ClassifyInvoice(d); err != nil {
			out = append(out, ref+": "+err.Error())
		}
	}
	p := d.Party
	if d.SourceDate.After(time.Now().Add(24 * time.Hour)) {
		out = append(out, ref+": تاریخ صدور صورتحساب نمی‌تواند در آینده باشد")
	}
	switch {
	case p.NationalID == "" && p.EconomicCode == "":
		// خریدار نهایی: صورتحساب نوع دوم؛ اطلاعات خریدار طبق V7.9 اختیاری است.
	case p.LegalKind == "legal" && !nationalLegalRe.MatchString(p.NationalID) && p.EconomicCode == "":
		out = append(out, ref+": شناسه‌ی ملی (۱۱ رقمی) یا کد اقتصادی خریدار حقوقی «"+p.Name+"» ثبت نشده است")
	case p.LegalKind != "legal" && !nationalIndividualRe.MatchString(p.NationalID):
		out = append(out, ref+": کد ملی (۱۰ رقمی) خریدار «"+p.Name+"» ثبت نشده یا نامعتبر است")
	}
	if p.PostalCode != "" && !postalRe.MatchString(p.PostalCode) {
		out = append(out, ref+": کد پستی خریدار باید ۱۰ رقم باشد")
	}
	items, units, err := lineCodes(ctx, q.db, tenantID)
	if err != nil {
		return append(out, "خواندن نگاشت‌های مالیاتی ناموفق بود")
	}
	if d.SettlementType == "mixed" {
		out = append(out, ref+": تسویه‌ی ترکیبی نیازمند سهم نقد و نسیه است که هنوز ثبت نمی‌شود (cap/insp)")
	}
	if p.NationalID == "" && p.EconomicCode == "" && d.SettlementType != "cash" {
		out = append(out, ref+": صورتحساب نوع دوم بدون مشخصات خریدار طبق V7.9 باید تماماً نقدی باشد")
	}
	if !d.Additions.IsZero() || !d.Deductions.IsZero() {
		out = append(out, ref+": اضافات/کسورات سرفاکتور باید با عنوان و ماهیت مالیاتی به ردیف‌های odam/olam نگاشت شوند؛ برای جلوگیری از ارسال مبلغ نادرست، این صورتحساب فعلاً ارسال نمی‌شود")
	}
	if d.SourceType == contract.SourceSaleReturn || d.SourceType == contract.SourceSaleVoid {
		if t, err := originalTaxID(ctx, q.db, tenantID, d); err != nil || t == "" {
			out = append(out, ref+": صورتحساب فروش اصلی ("+d.OriginalSourceNumber+") هنوز با شماره‌ی منحصربه‌فرد مالیاتی به سامانه ارسال نشده است")
		}
	}
	for i, l := range d.Lines {
		if items[l.LineType+":"+l.ItemID.String()] == "" {
			out = append(out, fmt.Sprintf("%s، ردیف %d («%s»): شناسه‌ی مالیاتی کالا/خدمت تعریف نشده است", ref, i+1, l.Name))
		}
		if resolveUnitCode(units, l.LineType, l.ItemID, l.Unit) == "" {
			out = append(out, fmt.Sprintf("%s، ردیف %d («%s»): کد واحد اندازه‌گیری سامانه برای واحد «%s» تعریف نشده است", ref, i+1, l.Name, l.Unit))
		}
	}
	return out
}

// Result — نتیجه‌ی هر سند در ارسال/استعلام گروهی
type Result struct {
	ID       uuid.UUID `json:"id"`
	Number   string    `json:"number"`
	Outcome  string    `json:"outcome"` // sent | pending | invalid | failed | skipped | inquired
	Status   string    `json:"status"`
	Messages []string  `json:"messages"`
}

func (q *Queue) logAttempt(ctx context.Context, id uuid.UUID, kind, result, code, msg, ref string, userID uuid.UUID) {
	_, _ = q.db.Exec(ctx, `INSERT INTO tax_submission_attempts (submission_id, kind, result, response_code, response_message, tracking_reference, user_id)
	                      VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7::text,'00000000-0000-0000-0000-000000000000')::uuid)`, id, kind, result, code, msg, ref, userID)
}

// SendSelected — فقط موارد انتخاب‌شده؛ نامعتبرها می‌مانند و بقیه ارسال می‌شوند؛ ارسال‌شده یا در حال
// ارسال دوباره ارسال نمی‌شود (قفل ردیف + وضعیت sending ← کلیک دوباره یا تکرار شبکه بی‌اثر).
// خطای ارسال فقط وضعیت همین رکورد را خطا می‌کند؛ فروش، انبار و حسابداری دست نمی‌خورند.
func (q *Queue) SendSelected(ctx context.Context, tenantID, userID uuid.UUID, ids []uuid.UUID) ([]Result, error) {
	// Compatibility for internal callers. HTTP clients always choose a rule.
	return q.SendSelectedWithRule(ctx, tenantID, userID, ids, "auto")
}

func (q *Queue) SendSelectedWithRule(ctx context.Context, tenantID, userID uuid.UUID, ids []uuid.UUID, sendRule string) ([]Result, error) {
	if len(ids) == 0 {
		return nil, apperror.New("TAX_NOTHING_SELECTED", "صورتحسابی انتخاب نشده است", 400)
	}
	if sendRule != "ordinary" && sendRule != "article9" && sendRule != "auto" {
		return nil, apperror.New("TAX_SEND_RULE_INVALID", "قاعده ارسال صورتحساب معتبر نیست", 400)
	}
	creds, settingsProblems := q.settings.credentials(ctx, tenantID)
	out := make([]Result, 0, len(ids))
	for _, id := range ids {
		res := Result{ID: id}
		var claimed *Submission
		err := pgx.BeginFunc(ctx, q.db, func(tx pgx.Tx) error {
			var doc []byte
			s := &Submission{}
			err := tx.QueryRow(ctx, `SELECT id, source_type, source_number, source_date, status, retry_count, document FROM tax_submissions
			                         WHERE id = $1 AND tenant_id = $2 FOR UPDATE SKIP LOCKED`,
				id, tenantID).Scan(&s.ID, &s.SourceType, &s.SourceNumber, &s.SourceDate, &s.Status, &s.RetryCount, &doc)
			if errors.Is(err, pgx.ErrNoRows) {
				res.Outcome, res.Messages = "skipped", []string{"یافت نشد یا هم‌اکنون در حال پردازش است"}
				return nil
			}
			if err != nil {
				return err
			}
			res.Number, res.Status = s.SourceNumber, s.Status
			if !sendable[s.Status] {
				res.Outcome, res.Messages = "skipped", []string{"در وضعیت فعلی (" + s.Status + ") ارسال نمی‌شود"}
				return nil
			}
			s.Document = &contract.Candidate{}
			if err := json.Unmarshal(doc, s.Document); err != nil {
				return err
			}
			if s.Document.OriginalSourceID != nil {
				var allowed bool
				err := tx.QueryRow(ctx, `SELECT invoice_subject<>3 AND status='accepted' AND COALESCE(official_tax_id,'')<>'' FROM tax_submissions WHERE tenant_id=$1 AND source_type=$2 AND source_id=$3 FOR UPDATE`, tenantID, s.Document.OriginalSourceType, *s.Document.OriginalSourceID).Scan(&allowed)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				var conflict bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tax_submissions WHERE tenant_id=$1 AND id<>$2 AND source_type<>'SALE_VOID_HISTORY' AND document->>'original_source_id'=$3 AND document->>'original_source_type'=$4 AND status IN ('sending','submitted','accepted','send_error'))`, tenantID, id, s.Document.OriginalSourceID.String(), s.Document.OriginalSourceType).Scan(&conflict); err != nil {
					return err
				}
				if !allowed || conflict {
					res.Outcome, res.Messages = "invalid", []string{"مرجع پذیرفته نشده یا سند ارجاعی دیگری دارد. ابتدا وضعیت آن را بررسی کنید."}
					return nil
				}
			}

			overdue := pastOrdinarySubmissionWindow(s.SourceDate, time.Now())
			effectiveRule := sendRule
			if effectiveRule == "auto" {
				if overdue {
					effectiveRule = "article9"
				} else {
					effectiveRule = "ordinary"
				}
			}
			if effectiveRule == "ordinary" && overdue {
				res.Outcome, res.Messages = "invalid", []string{"مهلت ارسال عادی این صورتحساب گذشته است؛ پس از بررسی آثار قانونی، آن را با قاعده ماده ۹ ارسال کنید"}
				return nil
			}
			if effectiveRule == "article9" && !overdue {
				res.Outcome, res.Messages = "invalid", []string{"این صورتحساب هنوز داخل مهلت ارسال عادی است و نباید با قاعده ماده ۹ ارسال شود"}
				return nil
			}
			if problems := q.validate(ctx, tenantID, s.Document, settingsProblems); len(problems) > 0 {
				res.Outcome, res.Messages = "invalid", problems
				_, err := tx.Exec(ctx, `UPDATE tax_submissions SET last_response_code = 'VALIDATION', last_response_message = $2, updated_at = NOW() WHERE id = $1`,
					id, strings.Join(problems, "\n"))
				return err
			}
			s.APIVersion = creds.APIVersion
			// The official SDK creates a fresh requestTraceId/UID for every
			// deliberate submission. Reusing the submission row ID makes the Tax
			// Administration treat a corrected rejected payload as the old request.
			u := uuid.New()
			requestUID := &u
			if _, err := tx.Exec(ctx, `UPDATE tax_submissions SET status='sending',api_version=$2,official_uid=$3,official_reference=NULL,official_status=NULL,
				official_errors='[]'::jsonb,official_warnings='[]'::jsonb,send_rule=$4::text,
				registered_at=CASE WHEN $4::text='article9' THEN COALESCE(registered_at,NOW()) ELSE NULL END,
				article9_confirmed_by=CASE WHEN $4::text='article9' THEN COALESCE(article9_confirmed_by,$5) ELSE NULL END,
				article9_confirmed_at=CASE WHEN $4::text='article9' THEN COALESCE(article9_confirmed_at,NOW()) ELSE NULL END,updated_at=NOW() WHERE id=$1`, id, creds.APIVersion, requestUID, effectiveRule, userID); err != nil {
				return err
			}
			s.OfficialUID = requestUID.String()
			claimed = s
			return nil
		})
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if res.Outcome == "invalid" {
			q.logAttempt(ctx, id, "validate", "invalid", "VALIDATION", strings.Join(res.Messages, "\n"), "", userID)
		}
		if claimed == nil {
			out = append(out, res)
			continue
		}
		sr, sendErr := q.gw.Send(ctx, creds, claimed)
		if sendErr != nil {
			var uncertain *official.DeliveryUncertainError
			if errors.As(sendErr, &uncertain) {
				res.Outcome, res.Status = "pending", StatusSubmitted
				res.Messages = []string{"پاسخ ارسال دریافت نشد؛ برای جلوگیری از ارسال تکراری، نتیجه با UID بازیابی خواهد شد"}
				_, _ = q.db.Exec(ctx, `UPDATE tax_submissions SET status='submitted',official_status='DELIVERY_UNKNOWN',submitted_at=NOW(),
					last_response_code='DELIVERY_UNKNOWN',last_response_message=$2,updated_at=NOW() WHERE id=$1`, id, sendErr.Error())
				q.logAttempt(ctx, id, "send", "unknown", "DELIVERY_UNKNOWN", sendErr.Error(), claimed.OfficialUID, userID)
			} else {
				res.Outcome, res.Status, res.Messages = "failed", StatusSendError, []string{sendErr.Error()}
				_, _ = q.db.Exec(ctx, `UPDATE tax_submissions SET status = 'send_error', retry_count = retry_count + 1, last_response_code = 'SEND_ERROR',
					last_response_message = $2, updated_at = NOW() WHERE id = $1`, id, sendErr.Error())
				q.logAttempt(ctx, id, "send", "error", "SEND_ERROR", sendErr.Error(), "", userID)
			}
		} else {
			res.Outcome, res.Status = "sent", StatusSubmitted
			var officialUID *uuid.UUID
			if parsed, err := uuid.Parse(sr.UID); err == nil {
				officialUID = &parsed
			}
			if _, err := q.db.Exec(ctx, `UPDATE tax_submissions SET status = 'submitted', official_reference = $2, official_tax_id = NULLIF($3, ''), official_status = NULLIF($4, ''),
			                      official_uid=COALESCE($7,official_uid), submitted_at = NOW(), last_response_code = NULLIF($5, ''), last_response_message = NULLIF($6, ''), updated_at = NOW() WHERE id = $1`,
				id, sr.Reference, sr.TaxID, sr.OfficialStatus, sr.ResponseCode, sr.Message, officialUID); err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
			q.logAttempt(ctx, id, "send", "submitted", sr.ResponseCode, sr.Message, sr.Reference, userID)
		}
		out = append(out, res)
	}
	return out, nil
}

// Inquire — استعلام وضعیت رسمی موارد ارسال‌شده (وضعیت فقط از پاسخ رسمی؛ حدس ممنوع)
func (q *Queue) Inquire(ctx context.Context, tenantID, userID uuid.UUID, ids []uuid.UUID) ([]Result, error) {
	creds, problems := q.settings.credentials(ctx, tenantID)
	out := make([]Result, 0, len(ids))
	for _, id := range ids {
		s, err := q.Get(ctx, tenantID, id)
		if err != nil {
			out = append(out, Result{ID: id, Outcome: "skipped", Messages: []string{"یافت نشد"}})
			continue
		}
		res := Result{ID: id, Number: s.SourceNumber, Status: s.Status}
		rowCreds := creds
		rowProblems := append([]string(nil), problems...)
		if creds != nil {
			copy := *creds
			copy.APIVersion = s.APIVersion
			rowCreds = &copy
			const certProblem = "گواهی امضای X.509 برای اتصال API نسخه ۲ تنظیم نشده است"
			if s.APIVersion == APIVersionV1 {
				filtered := rowProblems[:0]
				for _, p := range rowProblems {
					if p != certProblem {
						filtered = append(filtered, p)
					}
				}
				rowProblems = filtered
			} else if strings.TrimSpace(copy.Certificate) == "" {
				found := false
				for _, p := range rowProblems {
					if p == certProblem {
						found = true
					}
				}
				if !found {
					rowProblems = append(rowProblems, certProblem)
				}
			}
		}
		switch {
		case s.OfficialReference == "" && s.OfficialUID == "":
			res.Outcome, res.Messages = "skipped", []string{"هنوز به سامانه‌ی رسمی ارسال نشده است"}
		case len(rowProblems) > 0:
			res.Outcome, res.Messages = "failed", rowProblems
		default:
			var ir *InquiryResult
			var err error
			if s.OfficialReference != "" {
				ir, err = q.gw.Inquire(ctx, rowCreds, s.OfficialReference)
			} else if byUID, ok := q.gw.(UIDInquiryGateway); ok {
				ir, err = byUID.InquireUID(ctx, rowCreds, s.OfficialUID)
			} else {
				err = errors.New("درگاه امکان بازیابی صورتحساب با uid را ندارد")
			}
			_, _ = q.db.Exec(ctx, `UPDATE tax_submissions SET last_inquiry_at = NOW() WHERE id = $1`, id)
			if err != nil {
				res.Outcome, res.Messages = "failed", []string{err.Error()}
				q.logAttempt(ctx, id, "inquiry", "error", "INQUIRY_ERROR", err.Error(), s.OfficialReference, userID)
			} else {
				res.Outcome, res.Status = "inquired", ir.Status
				errorsJSON, _ := json.Marshal(ir.Errors)
				warningsJSON, _ := json.Marshal(ir.Warnings)
				if _, updateErr := q.db.Exec(ctx, `UPDATE tax_submissions SET status=$2::text,official_status=$3::text,last_response_code=NULLIF($4::text,''),last_response_message=NULLIF($5::text,''),
				                      official_uid=COALESCE(NULLIF($6::text,'')::uuid,official_uid), official_errors=$7::jsonb, official_warnings=$8::jsonb,
				                      official_reference=COALESCE(NULLIF($9::text,''),official_reference),
				                      official_received_at=CASE WHEN $3::text='SUCCESS' THEN NOW() ELSE official_received_at END, updated_at = NOW() WHERE id = $1`,
					id, ir.Status, ir.OfficialStatus, ir.ResponseCode, ir.Message, ir.UID, string(errorsJSON), string(warningsJSON), ir.Reference); updateErr != nil {
					return nil, apperror.ErrInternal.Wrap(updateErr)
				}
				q.logAttempt(ctx, id, "inquiry", ir.Status, ir.ResponseCode, ir.Message, s.OfficialReference, userID)
			}
		}
		out = append(out, res)
	}
	return out, nil
}

var taxCodeRe = regexp.MustCompile(`^[0-9]{13}$`)
var unitCodeRe = regexp.MustCompile(`^[0-9]{1,8}$`)

// normalizeTaxDigits accepts values copied or typed with Persian/Arabic
// keyboards, while storing the canonical ASCII representation required by the
// authority and the database constraints.
func normalizeTaxDigits(value string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		default:
			return r
		}
	}, strings.TrimSpace(value))
}

type itemCodeVerification struct {
	description string
	vatRate     decimal.Decimal
	runDate     int
}

func (q *Queue) verifyOfficialItemCode(ctx context.Context, code string) (*itemCodeVerification, error) {
	y, m, d := jalaliToday()
	today := y*10000 + m*100 + d
	var v itemCodeVerification
	err := q.db.QueryRow(ctx, `SELECT description,vat_rate,run_date FROM tax_official_items
		WHERE code=$1 AND present_in_latest AND run_date<=$2 AND (expiration_date IS NULL OR expiration_date>=$2)
		ORDER BY run_date DESC LIMIT 1`, code, today).Scan(&v.description, &v.vatRate, &v.runDate)
	if err == nil {
		return &v, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	var loaded bool
	if err := q.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tax_official_items WHERE code=$1)`, code).Scan(&loaded); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if loaded {
		return nil, bad("TAX_ITEM_CODE_NOT_ACTIVE", "این شناسه در کاتالوگ رسمی برای تاریخ جاری فعال نیست")
	}
	return nil, nil
}

// SetItemCode — شناسه‌ی مالیاتی ۱۳ رقمی کالا/خدمت (نگاشت در همین ماژول)
func (q *Queue) SetItemCode(ctx context.Context, tenantID uuid.UUID, itemType string, itemID uuid.UUID, code string) error {
	code = normalizeTaxDigits(code)
	if err := validateItemCode(itemType, code); err != nil {
		return err
	}
	v, err := q.verifyOfficialItemCode(ctx, code)
	if err != nil {
		return err
	}
	var description any
	var vatRate any
	var runDate any
	var verifiedAt any
	var source any
	if v != nil {
		description, vatRate, runDate, verifiedAt, source = v.description, v.vatRate, v.runDate, time.Now(), "official_catalog"
	}
	_, err = q.db.Exec(ctx, `INSERT INTO tax_item_codes (tenant_id,item_type,item_id,tax_item_code,official_description,official_vat_rate,official_run_date,verified_at,verification_source)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (tenant_id,item_type,item_id) DO UPDATE SET tax_item_code=EXCLUDED.tax_item_code,official_description=EXCLUDED.official_description,
			official_vat_rate=EXCLUDED.official_vat_rate,official_run_date=EXCLUDED.official_run_date,verified_at=EXCLUDED.verified_at,
			verification_source=EXCLUDED.verification_source,updated_at=NOW()`,
		tenantID, itemType, itemID, code, description, vatRate, runDate, verifiedAt, source)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (q *Queue) DeleteItemCode(ctx context.Context, tenantID uuid.UUID, itemType string, itemID uuid.UUID) error {
	if itemType != "goods" && itemType != "service" {
		return bad("TAX_ITEM_TYPE_INVALID", "نوع قلم باید کالا یا خدمت باشد")
	}
	if itemID == uuid.Nil {
		return apperror.ErrInvalidID
	}
	result, err := q.db.Exec(ctx, `DELETE FROM tax_item_codes WHERE tenant_id=$1 AND item_type=$2 AND item_id=$3`, tenantID, itemType, itemID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if result.RowsAffected() == 0 {
		return apperror.New("TAX_ITEM_CODE_NOT_FOUND", "نگاشت شناسه مالیاتی برای این قلم وجود ندارد", 404)
	}
	return nil
}

// ItemCodes — شناسه‌های تعریف‌شده برای اقلام یک صورتحساب
func (q *Queue) ItemCodes(ctx context.Context, tenantID uuid.UUID) (map[string]string, error) {
	rows, err := q.db.Query(ctx, `SELECT item_type || ':' || item_id, tax_item_code FROM tax_item_codes WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetUnitCode — کد واحد اندازه‌گیری سامانه (mu) برای نام واحد (جدول پیوست ۸ دستورالعمل صدور صورتحساب الکترونیکی)
func (q *Queue) SetUnitCode(ctx context.Context, tenantID uuid.UUID, unitName, code string) error {
	unitName, code = strings.TrimSpace(unitName), normalizeTaxDigits(code)
	if err := validateUnitCode(unitName, code); err != nil {
		return err
	}
	_, err := q.db.Exec(ctx, `INSERT INTO tax_unit_codes (tenant_id, unit_name, unit_code) VALUES ($1, $2, $3)
	                         ON CONFLICT (tenant_id, unit_name) DO UPDATE SET unit_code = EXCLUDED.unit_code, updated_at = NOW()`, tenantID, unitName, code)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func validateItemCode(itemType, code string) error {
	if itemType != "goods" && itemType != "service" {
		return bad("TAX_ITEM_TYPE_INVALID", "نوع قلم باید کالا یا خدمت باشد")
	}
	if !taxCodeRe.MatchString(code) {
		return bad("TAX_ITEM_CODE_INVALID", "شناسه‌ی مالیاتی کالا/خدمت باید ۱۳ رقم باشد")
	}
	return nil
}

func validateUnitCode(unitName, code string) error {
	if strings.TrimSpace(unitName) == "" || !unitCodeRe.MatchString(code) {
		return bad("TAX_UNIT_CODE_INVALID", "کد واحد اندازه‌گیری باید عدد (حداکثر ۸ رقم) باشد")
	}
	return nil
}

// SetLineCodes persists both mappings in one transaction. A line can never be
// left half-configured because one of two independent UI submissions failed.
func (q *Queue) SetLineCodes(ctx context.Context, tenantID uuid.UUID, itemType string, itemID uuid.UUID, itemCode, unitName, unitCode string) error {
	return q.SetLineCodesBulk(ctx, tenantID, itemType, []uuid.UUID{itemID}, itemCode, unitName, unitCode)
}

// SetLineCodesBulk applies one confirmed official identifier to all variants
// of a product and persists a unit mapping for each item in the same transaction.
func (q *Queue) SetLineCodesBulk(ctx context.Context, tenantID uuid.UUID, itemType string, itemIDs []uuid.UUID, itemCode, unitName, unitCode string) error {
	itemCode = normalizeTaxDigits(itemCode)
	unitName, unitCode = strings.TrimSpace(unitName), normalizeTaxDigits(unitCode)
	if len(itemIDs) == 0 || len(itemIDs) > 500 {
		return bad("TAX_ITEM_IDS_INVALID", "حداقل یک و حداکثر ۵۰۰ قلم برای نگاشت گروهی مجاز است")
	}
	seen := make(map[uuid.UUID]struct{}, len(itemIDs))
	for _, id := range itemIDs {
		if id == uuid.Nil {
			return bad("TAX_ITEM_IDS_INVALID", "شناسه قلم نامعتبر است")
		}
		if _, ok := seen[id]; ok {
			return bad("TAX_ITEM_IDS_INVALID", "شناسه‌های اقلام نگاشت گروهی نباید تکراری باشند")
		}
		seen[id] = struct{}{}
	}
	if err := validateItemCode(itemType, itemCode); err != nil {
		return err
	}
	if err := validateUnitCode(unitName, unitCode); err != nil {
		return err
	}
	v, err := q.verifyOfficialItemCode(ctx, itemCode)
	if err != nil {
		return err
	}
	var description any
	var vatRate any
	var runDate any
	var verifiedAt any
	var source any
	if v != nil {
		description, vatRate, runDate, verifiedAt, source = v.description, v.vatRate, v.runDate, time.Now(), "official_catalog"
	}
	if err := pgx.BeginFunc(ctx, q.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tax_item_codes (tenant_id,item_type,item_id,tax_item_code,official_description,official_vat_rate,official_run_date,verified_at,verification_source)
			SELECT $1,$2,id,$4,$5,$6,$7,$8,$9 FROM unnest($3::uuid[]) AS x(id)
			ON CONFLICT (tenant_id,item_type,item_id) DO UPDATE SET tax_item_code=EXCLUDED.tax_item_code,official_description=EXCLUDED.official_description,
				official_vat_rate=EXCLUDED.official_vat_rate,official_run_date=EXCLUDED.official_run_date,verified_at=EXCLUDED.verified_at,
				verification_source=EXCLUDED.verification_source,updated_at=NOW()`, tenantID, itemType, itemIDs, itemCode, description, vatRate, runDate, verifiedAt, source); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO tax_item_unit_codes (tenant_id,item_type,item_id,unit_name,unit_code)
			SELECT $1,$2,id,$4,$5 FROM unnest($3::uuid[]) AS x(id)
			ON CONFLICT (tenant_id,item_type,item_id,unit_name) DO UPDATE SET unit_code=EXCLUDED.unit_code,updated_at=NOW()`, tenantID, itemType, itemIDs, unitName, unitCode)
		return err
	}); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// UnitCodes returns legacy unit defaults and item-specific keys (type:id:unit).
func (q *Queue) UnitCodes(ctx context.Context, tenantID uuid.UUID) (map[string]string, error) {
	_, units, err := lineCodes(ctx, q.db, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return units, nil
}

// A separate source namespace preserves the accepted document and makes
// (tenant, SALE_VOID, source_id) unique across simultaneous requests.
func (q *Queue) createVoid(ctx context.Context, tenant, id uuid.UUID) (uuid.UUID, error) {
	var child uuid.UUID
	err := q.db.QueryRow(ctx, `
 INSERT INTO tax_submissions(tenant_id,source_type,source_id,source_number,source_date,party_name,total_amount,tax_amount,document,invoice_type,invoice_pattern,invoice_subject)
 SELECT tenant_id,'SALE_VOID',source_id,source_number,(now() AT TIME ZONE 'Asia/Tehran')::date,party_name,total_amount,tax_amount,
 document || jsonb_build_object('source_type','SALE_VOID','source_date',to_char(now() AT TIME ZONE 'Asia/Tehran','YYYY-MM-DD"T"HH24:MI:SS.MS')||'+03:30','invoice_subject',3,'original_source_id',source_id,'original_source_type',source_type,'original_source_number',source_number),
 invoice_type,invoice_pattern,3 FROM tax_submissions t
 WHERE tenant_id=$1 AND id=$2 AND source_type IN ('SALE_INVOICE','SALE_RETURN') AND invoice_subject IN (1,4)
 AND status='accepted' AND COALESCE(official_tax_id,'')<>'' AND source_date<=(now() AT TIME ZONE 'Asia/Tehran')::date
 AND NOT EXISTS(SELECT 1 FROM tax_submissions x WHERE x.tenant_id=t.tenant_id AND x.source_type<>'SALE_VOID_HISTORY' AND x.document->>'original_source_id'=t.source_id::text AND x.document->>'original_source_type'=t.source_type AND x.status NOT IN ('withdrawn','rejected'))
 ON CONFLICT DO NOTHING RETURNING id`, tenant, id).Scan(&child)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, bad("VOID_UNAVAILABLE", "مرجع باید پذیرفته شده باشد و سند ارجاعی فعال نداشته باشد. در صورت ثبت قبلی، ردیف ابطالی را بررسی کنید.")
	}
	return child, err
}
