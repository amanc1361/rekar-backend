package usecase

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/moadian/client"
	mcrypto "github.com/saas-accounting/backend/internal/moadian/crypto"
	"github.com/saas-accounting/backend/internal/moadian/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ConfigUseCase — مدیریت تنظیمات
type ConfigUseCase struct {
	repo domain.ConfigRepository
}

func NewConfigUseCase(r domain.ConfigRepository) *ConfigUseCase {
	return &ConfigUseCase{repo: r}
}

func (uc *ConfigUseCase) Get(ctx context.Context, tenantID uuid.UUID) (*domain.Config, error) {
	return uc.repo.Get(ctx, tenantID)
}

func (uc *ConfigUseCase) Save(ctx context.Context, c *domain.Config) error {
	if c.IsActive {
		if c.ClientID == "" {
			return apperror.New("INVALID_CONFIG", "client_id برای فعالسازی الزامی است", 400)
		}
		if c.TaxpayerID == "" {
			return apperror.New("INVALID_CONFIG", "شناسه مالیاتی فروشنده الزامی است", 400)
		}
		if c.MemoryID == "" {
			return apperror.New("INVALID_CONFIG", "شناسه حافظه الزامی است", 400)
		}
	}
	if c.Environment != domain.EnvSandbox && c.Environment != domain.EnvProduction {
		c.Environment = domain.EnvSandbox
	}
	if c.BaseURL == "" {
		c.BaseURL = "https://tp.tax.gov.ir"
	}
	return uc.repo.Upsert(ctx, c)
}

// SubmissionUseCase — منطق ارسال صورتحساب‌ها
type SubmissionUseCase struct {
	configRepo     domain.ConfigRepository
	submissionRepo domain.SubmissionRepository
	moadianClient  *client.Client
	db             *pgxpool.Pool // برای کوئری کردن sales documents
}

func NewSubmissionUseCase(
	configRepo domain.ConfigRepository,
	submissionRepo domain.SubmissionRepository,
	mClient *client.Client,
	db *pgxpool.Pool,
) *SubmissionUseCase {
	return &SubmissionUseCase{
		configRepo: configRepo, submissionRepo: submissionRepo,
		moadianClient: mClient, db: db,
	}
}

func (uc *SubmissionUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.Submission, error) {
	return uc.submissionRepo.GetByID(ctx, id, tenantID)
}

func (uc *SubmissionUseCase) GetBySalesDocument(ctx context.Context, salesDocID, tenantID uuid.UUID) (*domain.Submission, error) {
	return uc.submissionRepo.GetBySalesDocument(ctx, salesDocID, tenantID)
}

func (uc *SubmissionUseCase) List(
	ctx context.Context, tenantID uuid.UUID,
	status *domain.SubmissionStatus, page, perPage int,
) ([]*domain.Submission, int64, error) {
	return uc.submissionRepo.List(ctx, tenantID, status, page, perPage)
}

// SubmitSalesDocument — صورتحساب فروش را به سامانه می‌فرستد
// اول داده‌های sales doc + lines + customer رو لود می‌کنه، بعد packet می‌سازه و ارسال می‌کنه
func (uc *SubmissionUseCase) SubmitSalesDocument(
	ctx context.Context, tenantID, salesDocID, userID uuid.UUID,
) (*domain.Submission, error) {
	// 1. لود تنظیمات
	cfg, err := uc.configRepo.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if !cfg.IsActive {
		return nil, apperror.New("MOADIAN_DISABLED",
			"سامانه مؤدیان برای این شرکت فعال نیست — ابتدا از منوی تنظیمات فعالسازی کنید", 400)
	}

	// 2. بررسی اینکه آیا قبلاً submit شده
	if existing, err := uc.submissionRepo.GetBySalesDocument(ctx, salesDocID, tenantID); err == nil && existing != nil {
		if existing.Status == domain.SubmissionAccepted || existing.Status == domain.SubmissionSubmitted {
			return existing, apperror.New("ALREADY_SUBMITTED",
				"این صورتحساب قبلاً به سامانه ارسال شده است", 409)
		}
	}

	// 3. کوئری سند فروش
	header, lines, buyer, err := uc.loadSalesData(ctx, tenantID, salesDocID)
	if err != nil {
		return nil, err
	}

	// 4. ساخت packet
	// شناسه‌ی داخلی برای ردیابی
	ino, err := mcrypto.GenerateINO()
	if err != nil {
		ino = client.GenerateINO(cfg.MemoryID) // fallback
	}
	// شناسه‌ی یکتای مالیاتی ۲۲ کاراکتری استاندارد (با رقم کنترلی)
	serial, err := uc.submissionRepo.NextSerial(ctx, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	taxID := mcrypto.GenerateTaxID(cfg.MemoryID, serial, header.DocumentDate)
	packet := uc.buildPacket(cfg, taxID, header, lines, buyer)

	// 5. ساخت رکورد submission اولیه
	now := time.Now()
	sub := &domain.Submission{
		ID:              uuid.New(),
		TenantID:        tenantID,
		SalesDocumentID: salesDocID,
		INO:             ino,
		Status:          domain.SubmissionPending,
		InvoiceType:     1,
		InvoiceSubtype:  1,
		CreatedBy:       &userID,
	}
	if err := uc.submissionRepo.Create(ctx, sub); err != nil {
		return nil, err
	}

	// 6. گرفتن توکن دسترسی
	token, err := uc.moadianClient.GetOrRefreshToken(ctx, cfg,
		func(t string, exp time.Time) error {
			return uc.configRepo.UpdateToken(ctx, tenantID, t, exp)
		},
	)
	if err != nil {
		uc.markError(ctx, sub.ID, "AUTH_FAILED", err.Error())
		return nil, apperror.New("AUTH_FAILED", "خطا در احراز هویت سامانه: "+err.Error(), 502)
	}

	// 7. ارسال
	resp, reqBytes, respBytes, err := uc.moadianClient.SubmitInvoice(ctx, cfg, token, packet)
	if err != nil {
		uc.markError(ctx, sub.ID, "SUBMIT_FAILED", err.Error())
		return nil, apperror.New("SUBMIT_FAILED", err.Error(), 502)
	}

	// 8. به‌روزرسانی وضعیت
	updateFields := map[string]any{
		"request_payload":  reqBytes,
		"response_payload": respBytes,
		"submitted_at":     now,
	}
	if resp.ReferenceNumber != "" {
		updateFields["reference_number"] = resp.ReferenceNumber
	}
	if len(resp.Errors) > 0 {
		errBytes, _ := json.Marshal(resp.Errors)
		updateFields["error_message"] = string(errBytes)
		if err := uc.submissionRepo.UpdateStatus(ctx, sub.ID, domain.SubmissionRejected, updateFields); err != nil {
			return nil, err
		}
		return uc.submissionRepo.GetByID(ctx, sub.ID, tenantID)
	}
	if err := uc.submissionRepo.UpdateStatus(ctx, sub.ID, domain.SubmissionSubmitted, updateFields); err != nil {
		return nil, err
	}
	return uc.submissionRepo.GetByID(ctx, sub.ID, tenantID)
}

// InquireStatus — وضعیت ارسال یک submission را از سامانه استعلام می‌کند
func (uc *SubmissionUseCase) InquireStatus(
	ctx context.Context, tenantID, submissionID uuid.UUID,
) (*domain.Submission, error) {
	sub, err := uc.submissionRepo.GetByID(ctx, submissionID, tenantID)
	if err != nil {
		return nil, err
	}
	if sub.ReferenceNumber == "" {
		return sub, apperror.New("NO_REFERENCE", "شماره مرجع برای این ارسال موجود نیست", 400)
	}

	cfg, err := uc.configRepo.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	token, err := uc.moadianClient.GetOrRefreshToken(ctx, cfg,
		func(t string, exp time.Time) error {
			return uc.configRepo.UpdateToken(ctx, tenantID, t, exp)
		},
	)
	if err != nil {
		return nil, apperror.New("AUTH_FAILED", err.Error(), 502)
	}

	resp, err := uc.moadianClient.InquireStatus(ctx, cfg, token, sub.ReferenceNumber)
	if err != nil {
		return nil, apperror.New("INQUIRE_FAILED", err.Error(), 502)
	}

	// اگر نتیجه آمد، یعنی پذیرفته شده
	updateFields := map[string]any{}
	if len(resp.Result) > 0 && resp.Result[0].Uid != "" {
		updateFields["irtaxid"] = resp.Result[0].Uid
		updateFields["confirmed_at"] = time.Now()
		if err := uc.submissionRepo.UpdateStatus(ctx, sub.ID, domain.SubmissionAccepted, updateFields); err != nil {
			return nil, err
		}
	}
	return uc.submissionRepo.GetByID(ctx, sub.ID, tenantID)
}

// markError — کمک‌متد
func (uc *SubmissionUseCase) markError(ctx context.Context, id uuid.UUID, code, msg string) {
	_ = uc.submissionRepo.UpdateStatus(ctx, id, domain.SubmissionError, map[string]any{
		"error_code":    code,
		"error_message": msg,
	})
}

// salesDataHeader — اطلاعات سرسند فروش
type salesDataHeader struct {
	DocumentDate   time.Time
	Subtotal       decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxAmount      decimal.Decimal
	TotalAmount    decimal.Decimal
}

type salesDataLine struct {
	LineNo      int
	ProductName string
	ProductCode string // shenase kala
	UnitName    string
	Quantity    decimal.Decimal
	UnitPrice   decimal.Decimal
	DiscountAmt decimal.Decimal
	TaxRate     decimal.Decimal
	TaxAmount   decimal.Decimal
	LineTotal   decimal.Decimal
}

type salesDataBuyer struct {
	Name       string
	NationalID string
	TaxID      string
	EcoCode    string
	IsLegal    bool // شخص حقوقی
}

func (uc *SubmissionUseCase) loadSalesData(
	ctx context.Context, tenantID, salesDocID uuid.UUID,
) (*salesDataHeader, []*salesDataLine, *salesDataBuyer, error) {
	h := &salesDataHeader{}
	b := &salesDataBuyer{}

	// لود سند + مشتری
	err := uc.db.QueryRow(ctx, `
		SELECT d.document_date, d.subtotal, d.discount_amount, d.tax_amount, d.total_amount,
		       COALESCE(c.name,''), COALESCE(c.national_id,''), COALESCE(c.tax_id,''),
		       COALESCE(c.economic_code,''), c.customer_type = 'company'
		FROM sales_documents d
		JOIN customers c ON c.id = d.customer_id
		WHERE d.id = $1 AND d.tenant_id = $2`,
		salesDocID, tenantID,
	).Scan(
		&h.DocumentDate, &h.Subtotal, &h.DiscountAmount, &h.TaxAmount, &h.TotalAmount,
		&b.Name, &b.NationalID, &b.TaxID, &b.EcoCode, &b.IsLegal,
	)
	if err != nil {
		return nil, nil, nil, apperror.Wrap(err, "DB_ERROR", "خطا در لود سند فروش")
	}

	// لود ردیف‌ها
	rows, err := uc.db.Query(ctx, `
		SELECT l.line_no, p.name, COALESCE(NULLIF(p.code,''), COALESCE(p.sku,'')),
		       COALESCE(NULLIF(p.base_unit,''), 'عدد'),
		       l.quantity, l.unit_price, l.discount_amount,
		       l.tax_rate, l.tax_amount, l.line_total
		FROM sales_document_lines l
		JOIN products p ON p.id = l.product_id
		WHERE l.document_id = $1
		ORDER BY l.line_no`, salesDocID)
	if err != nil {
		return nil, nil, nil, apperror.Wrap(err, "DB_ERROR", "خطا در لود ردیف‌ها")
	}
	defer rows.Close()

	var lines []*salesDataLine
	for rows.Next() {
		l := &salesDataLine{}
		if err := rows.Scan(
			&l.LineNo, &l.ProductName, &l.ProductCode, &l.UnitName,
			&l.Quantity, &l.UnitPrice, &l.DiscountAmt,
			&l.TaxRate, &l.TaxAmount, &l.LineTotal,
		); err != nil {
			return nil, nil, nil, apperror.Wrap(err, "DB_ERROR", "خطا در scan ردیف")
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return nil, nil, nil, apperror.New("EMPTY_INVOICE", "صورتحساب ردیف ندارد", 400)
	}

	return h, lines, b, nil
}

func (uc *SubmissionUseCase) buildPacket(
	cfg *domain.Config, ino string,
	h *salesDataHeader, lines []*salesDataLine, b *salesDataBuyer,
) *domain.InvoicePacket {
	// تعیین نوع خریدار (tob): 1=حقوقی، 2=حقیقی، 3=مصرف‌کننده نهایی، 4=صادراتی
	tob := 2
	if b.IsLegal {
		tob = 1
	}
	if b.NationalID == "" && b.TaxID == "" {
		tob = 3 // مصرف‌کننده نهایی
	}

	header := domain.InvoiceHeader{
		Taxid:   ino,
		Indati2: h.DocumentDate.UnixMilli(),
		Tins:    cfg.TaxpayerID,
		Tob:     tob,
		Intype:  1, // فروش
		Inp:     1, // الگوی استاندارد
		Tprdis:  h.DiscountAmount.StringFixed(0),
		Tinv:    h.Subtotal.StringFixed(0),
		Tvat:    h.TaxAmount.StringFixed(0),
		Tinstot: h.TotalAmount.StringFixed(0),
	}
	if b.TaxID != "" {
		header.Tinb = b.TaxID
	}
	if b.NationalID != "" {
		header.Bid = b.NationalID
	}
	if b.EcoCode != "" {
		header.Bno = b.EcoCode
	}
	if b.Name != "" {
		header.Buynm = b.Name
	}

	body := make([]domain.InvoiceLine, 0, len(lines))
	for _, l := range lines {
		il := domain.InvoiceLine{
			Sstid:   l.ProductCode,
			Sstt:    l.ProductName,
			Mu:      l.UnitName,
			Am:      l.Quantity.StringFixed(0),
			Fee:     l.UnitPrice.StringFixed(0),
			Prdis:   l.DiscountAmt.StringFixed(0),
			Vatr:    l.TaxRate.StringFixed(2),
			Vatamnt: l.TaxAmount.StringFixed(0),
			Ts:      l.LineTotal.StringFixed(0),
		}
		body = append(body, il)
	}

	return &domain.InvoicePacket{
		Header:   header,
		Body:     body,
		Payments: []domain.InvoicePayment{}, // می‌توان از sales_payments پر کرد
	}
}
