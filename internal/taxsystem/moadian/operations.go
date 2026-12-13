package moadian

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type ReportBucket struct {
	Status    string          `json:"status"`
	Count     int64           `json:"count"`
	Amount    decimal.Decimal `json:"amount"`
	TaxAmount decimal.Decimal `json:"tax_amount"`
}
type MoadianReport struct {
	Total                 int64           `json:"total"`
	NeedsAction           int64           `json:"needs_action"`
	PendingOver24Hours    int64           `json:"pending_over_24_hours"`
	Amount                decimal.Decimal `json:"amount"`
	TaxAmount             decimal.Decimal `json:"tax_amount"`
	ByStatus              []ReportBucket  `json:"by_status"`
	LastSuccessfulInquiry *time.Time      `json:"last_successful_inquiry"`
}

func (q *Queue) InvoiceCatalog() InvoiceCatalog {
	if provider, ok := q.gw.(InvoiceCatalogProvider); ok {
		return provider.InvoiceCatalog()
	}
	return DefaultInvoiceAdapterRegistry().FullCatalog()
}

func (q *Queue) Report(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (*MoadianReport, error) {
	if from.IsZero() {
		from = time.Now().AddDate(0, -1, 0)
	}
	if to.IsZero() {
		to = time.Now()
	}
	r := &MoadianReport{ByStatus: []ReportBucket{}}
	rows, err := q.db.Query(ctx, `SELECT status, count(*), COALESCE(sum(total_amount),0), COALESCE(sum(tax_amount),0)
		FROM tax_submissions WHERE tenant_id=$1 AND source_date >= $2 AND source_date <= $3 AND status <> 'withdrawn'
		GROUP BY status ORDER BY status`, tenantID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var b ReportBucket
		if err := rows.Scan(&b.Status, &b.Count, &b.Amount, &b.TaxAmount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		r.ByStatus = append(r.ByStatus, b)
		r.Total += b.Count
		r.Amount = r.Amount.Add(b.Amount)
		r.TaxAmount = r.TaxAmount.Add(b.TaxAmount)
		if b.Status == StatusRejected || b.Status == StatusSendError {
			r.NeedsAction += b.Count
		}
	}
	if err := q.db.QueryRow(ctx, `SELECT count(*) FROM tax_submissions WHERE tenant_id=$1 AND status='submitted' AND submitted_at < NOW()-INTERVAL '24 hours' AND source_date >= $2 AND source_date <= $3`, tenantID, from, to).Scan(&r.PendingOver24Hours); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	_ = q.db.QueryRow(ctx, `SELECT max(last_inquiry_at) FROM tax_submissions WHERE tenant_id=$1 AND last_inquiry_at IS NOT NULL`, tenantID).Scan(&r.LastSuccessfulInquiry)
	return r, rows.Err()
}

func (q *Queue) Taxpayer(ctx context.Context, tenantID uuid.UUID, economicCode string) (*TaxpayerResult, error) {
	creds, problems := q.settings.credentials(ctx, tenantID)
	if len(problems) > 0 {
		return nil, bad("TAX_SETTINGS_INCOMPLETE", strings.Join(problems, "؛ "))
	}
	extended, ok := q.gw.(ExtendedGateway)
	if !ok {
		return nil, apperror.New("TAX_V2_REQUIRED", "این عملیات فقط در اتصال API نسخه ۲ پشتیبانی می‌شود", 409)
	}
	return extended.Taxpayer(ctx, creds, strings.TrimSpace(economicCode))
}

func (q *Queue) SearchInquiries(ctx context.Context, tenantID uuid.UUID, f InquiryFilter) ([]OfficialInquiry, error) {
	creds, problems := q.settings.credentials(ctx, tenantID)
	if len(problems) > 0 {
		return nil, bad("TAX_SETTINGS_INCOMPLETE", strings.Join(problems, "؛ "))
	}
	extended, ok := q.gw.(ExtendedGateway)
	if !ok {
		return nil, apperror.New("TAX_V2_REQUIRED", "جستجوی استعلام فقط در API نسخه ۲ پشتیبانی می‌شود", 409)
	}
	return extended.SearchInquiries(ctx, creds, f)
}

func (q *Queue) RefreshInvoiceStatuses(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]InvoiceStatusResult, error) {
	if len(ids) == 0 {
		return nil, bad("TAX_NOTHING_SELECTED", "صورتحسابی انتخاب نشده است")
	}
	creds, problems := q.settings.credentials(ctx, tenantID)
	if len(problems) > 0 {
		return nil, bad("TAX_SETTINGS_INCOMPLETE", strings.Join(problems, "؛ "))
	}
	extended, ok := q.gw.(ExtendedGateway)
	if !ok {
		return nil, apperror.New("TAX_V2_REQUIRED", "استعلام وضعیت کارپوشه فقط در API نسخه ۲ پشتیبانی می‌شود", 409)
	}
	rows, err := q.db.Query(ctx, `SELECT official_tax_id FROM tax_submissions WHERE tenant_id=$1 AND id=ANY($2) AND official_tax_id IS NOT NULL`, tenantID, ids)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	var taxIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		taxIDs = append(taxIDs, id)
	}
	rows.Close()
	if len(taxIDs) == 0 {
		return nil, bad("TAX_NO_OFFICIAL_IDS", "هیچ شماره مالیاتی رسمی برای استعلام وجود ندارد")
	}
	items, err := extended.InvoiceStatuses(ctx, creds, taxIDs)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		_, _ = q.db.Exec(ctx, `UPDATE tax_submissions SET workbench_data=jsonb_build_object('invoice_status',$3,'article6_status',$4,'error',$5,'checked_at',NOW()), updated_at=NOW()
			WHERE tenant_id=$1 AND official_tax_id=$2`, tenantID, item.TaxID, item.Status, item.Article6Status, item.Error)
	}
	return items, nil
}

var paymentMethods = map[string]bool{"CHEQUE": true, "BARTER": true, "CASH": true, "POS": true, "INTERNET": true, "CARD": true, "TRANSFER": true, "OTHER": true}

type PaymentRecord struct {
	ID           uuid.UUID `json:"id"`
	SubmissionID uuid.UUID `json:"submission_id"`
	PaymentInput
	RequestStatus   string    `json:"request_status"`
	ResponseCode    string    `json:"response_code"`
	ResponseMessage string    `json:"response_message"`
	CreatedAt       time.Time `json:"created_at"`
}

func (q *Queue) Payments(ctx context.Context, tenantID, submissionID uuid.UUID) ([]PaymentRecord, error) {
	rows, err := q.db.Query(ctx, `SELECT p.id,p.submission_id,p.amount,p.payment_date,p.payment_method,
		COALESCE(p.terminal_number,''),COALESCE(p.reference_number,''),p.request_status,
		COALESCE(p.response_code,''),COALESCE(p.response_message,''),p.created_at
		FROM tax_moadian_payments p JOIN tax_submissions s ON s.id=p.submission_id
		WHERE p.tenant_id=$1 AND p.submission_id=$2 AND s.tenant_id=$1 ORDER BY p.created_at DESC`, tenantID, submissionID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []PaymentRecord{}
	for rows.Next() {
		var p PaymentRecord
		if err := rows.Scan(&p.ID, &p.SubmissionID, &p.Amount, &p.Date, &p.Method, &p.TerminalNumber, &p.ReferenceNumber,
			&p.RequestStatus, &p.ResponseCode, &p.ResponseMessage, &p.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queue) Pay(ctx context.Context, tenantID, userID, submissionID uuid.UUID, p *PaymentInput) (*PaymentResult, error) {
	s, err := q.Get(ctx, tenantID, submissionID)
	if err != nil {
		return nil, err
	}
	if s.OfficialTaxID == "" {
		return nil, bad("TAX_INVOICE_NOT_SUBMITTED", "صورتحساب هنوز شماره مالیاتی رسمی ندارد")
	}
	var voided bool
	if err := q.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tax_submissions WHERE tenant_id=$1 AND source_type<>'SALE_VOID_HISTORY' AND document->>'original_source_id'=$2 AND invoice_subject=3 AND status IN ('sending','submitted','accepted','send_error'))`, tenantID, s.SourceID.String()).Scan(&voided); err != nil {
		return nil, err
	}
	if voided || s.SourceType == "SALE_VOIDED" || s.InvoiceSubject == 3 {
		return nil, bad("VOID_PAYMENT", "ثبت پرداخت برای سند ابطالی یا مرجع آن مجاز نیست")
	}
	if s.Document == nil || (s.Document.SettlementType != "credit" && s.Document.SettlementType != "mixed") {
		return nil, bad("TAX_PAYMENT_SETTLEMENT_INVALID", "ثبت پرداخت رسمی فقط برای صورتحساب نسیه یا نقد/نسیه مجاز است")
	}
	p.Method = strings.ToUpper(strings.TrimSpace(p.Method))
	p.TerminalNumber = strings.TrimSpace(p.TerminalNumber)
	p.ReferenceNumber = strings.TrimSpace(p.ReferenceNumber)
	p.TaxID = s.OfficialTaxID
	if !p.Amount.IsPositive() || !paymentMethods[p.Method] || p.Date.IsZero() || p.Date.After(time.Now().Add(5*time.Minute)) {
		return nil, bad("TAX_PAYMENT_INVALID", "مبلغ، تاریخ و روش پرداخت معتبر الزامی است")
	}
	if s.Document != nil {
		loc, err := time.LoadLocation("Asia/Tehran")
		if err != nil {
			loc = time.FixedZone("Asia/Tehran", 3*60*60+30*60)
		}
		if p.Date.In(loc).Format("2006-01-02") < s.Document.SourceDate.In(loc).Format("2006-01-02") {
			return nil, bad("TAX_PAYMENT_DATE_INVALID", "تاریخ پرداخت نمی‌تواند قبل از تاریخ صورتحساب باشد")
		}
	}
	var paid decimal.Decimal
	if err := q.db.QueryRow(ctx, `SELECT COALESCE(sum(amount),0) FROM tax_moadian_payments
		WHERE tenant_id=$1 AND submission_id=$2 AND request_status <> 'failed'`, tenantID, submissionID).Scan(&paid); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if paid.Add(p.Amount).GreaterThan(s.TotalAmount) {
		return nil, bad("TAX_PAYMENT_EXCEEDS_INVOICE", "مجموع پرداخت‌های اعلامی نمی‌تواند از مبلغ صورتحساب بیشتر باشد")
	}
	creds, problems := q.settings.credentials(ctx, tenantID)
	if len(problems) > 0 {
		return nil, bad("TAX_SETTINGS_INCOMPLETE", strings.Join(problems, "؛ "))
	}
	extended, ok := q.gw.(ExtendedGateway)
	if !ok {
		return nil, apperror.New("TAX_V2_REQUIRED", "ثبت پرداخت فقط در API نسخه ۲ پشتیبانی می‌شود", 409)
	}
	var paymentID uuid.UUID
	err = q.db.QueryRow(ctx, `INSERT INTO tax_moadian_payments(tenant_id,submission_id,amount,payment_date,payment_method,terminal_number,reference_number,created_by)
		VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),$8) ON CONFLICT DO NOTHING RETURNING id`, tenantID, submissionID, p.Amount, p.Date, p.Method, p.TerminalNumber, p.ReferenceNumber, userID).Scan(&paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TAX_PAYMENT_DUPLICATE", "این پرداخت قبلاً ثبت یا ارسال شده است", 409)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	result, callErr := extended.Pay(ctx, creds, p)
	if callErr != nil {
		_, _ = q.db.Exec(ctx, `UPDATE tax_moadian_payments SET request_status='failed',response_message=$2 WHERE id=$1`, paymentID, callErr.Error())
		return nil, callErr
	}
	_, _ = q.db.Exec(ctx, `UPDATE tax_moadian_payments SET request_status=$2,response_code=NULLIF($3,''),response_message=NULLIF($4,''),submitted_at=NOW() WHERE id=$1`, paymentID, strings.ToLower(result.Status), result.Code, result.Message)
	return result, nil
}
