package moadian

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian/official"
)

// V2Gateway implements the certificate based requestsmanager API v2. The
// current source system sends invoices in taxpayer-direct mode, therefore
// clientId and fiscalId are both the configured fiscal memory id.
type V2Gateway struct {
	db       *pgxpool.Pool
	c        *official.V2Client
	taxid    official.TaxIDGenerator
	base     string
	adapters *InvoiceAdapterRegistry

	mu       sync.Mutex
	server   *official.ServerKey
	serverAt time.Time
}

func NewV2Gateway(db *pgxpool.Pool, c *official.V2Client, base string, taxid official.TaxIDGenerator) *V2Gateway {
	return &V2Gateway{db: db, c: c, base: base, taxid: taxid, adapters: DefaultInvoiceAdapterRegistry()}
}

var _ Gateway = (*V2Gateway)(nil)
var _ ExtendedGateway = (*V2Gateway)(nil)

func (*V2Gateway) RequiresCertificate() bool       { return true }
func (*V2Gateway) InvalidateCredentials(uuid.UUID) {}
func (g *V2Gateway) Status() string {
	return "اتصال گواهی‌محور API v2 سامانه مودیان (RC_TICS.IS v1.6) — " + g.base
}

func (g *V2Gateway) InvoiceCatalog() InvoiceCatalog { return g.adapters.FullCatalog() }
func (g *V2Gateway) ClassifyInvoice(candidate *contract.Candidate) (InvoiceIdentity, error) {
	return g.adapters.Resolve(candidate)
}

func (g *V2Gateway) identity(c *Credentials) (*official.V2Certificate, error) {
	return official.ParseV2Certificate(c.PrivateKey, c.Certificate)
}

func issuedAt(source, registered time.Time) time.Time {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		loc = time.FixedZone("Asia/Tehran", 3*60*60+30*60)
	}
	y, m, d := source.Date()
	issued := time.Date(y, m, d, 12, 0, 0, 0, loc)
	if !registered.IsZero() {
		ry, rm, rd := registered.In(loc).Date()
		if y == ry && m == rm && d == rd {
			// Source documents currently retain a date, not an explicit issue
			// time. Their immutable registration timestamp is the best exact
			// issue time when both belong to the same calendar day.
			issued = registered
		}
	}
	now := time.Now()
	ny, nm, nd := now.In(loc).Date()
	if y == ny && m == nm && d == nd && issued.After(now) {
		return now
	}
	return issued
}

func (g *V2Gateway) serverKey(ctx context.Context, c *Credentials, identity *official.V2Certificate) (*official.ServerKey, error) {
	g.mu.Lock()
	if g.server != nil && time.Since(g.serverAt) < time.Hour {
		key := g.server
		g.mu.Unlock()
		return key, nil
	}
	g.mu.Unlock()
	_, keys, err := g.c.ServerInformationV2(ctx, c.MemoryID, identity)
	if err != nil {
		return nil, err
	}
	key := keys[0]
	g.mu.Lock()
	g.server, g.serverAt = key, time.Now()
	g.mu.Unlock()
	return key, nil
}

func (g *V2Gateway) Check(ctx context.Context, c *Credentials) (string, error) {
	identity, err := g.identity(c)
	if err != nil {
		return "", err
	}
	if _, err = g.serverKey(ctx, c, identity); err != nil {
		return "", fmt.Errorf("دریافت اطلاعات و کلید عمومی سامانه ناموفق: %w", err)
	}
	fi, err := g.c.FiscalInformationV2(ctx, c.MemoryID, c.MemoryID, identity)
	if err != nil {
		return "", fmt.Errorf("استعلام حافظه مالیاتی ناموفق: %w", err)
	}
	if fi.NationalID != "" {
		certIdentity := strings.TrimSpace(identity.Chain[0].Subject.SerialNumber)
		if certIdentity != "" && certIdentity != fi.NationalID {
			return "", fmt.Errorf("شناسه ملی گواهی امضا (%s) با صاحب حافظه مالیاتی (%s) تطابق ندارد", certIdentity, fi.NationalID)
		}
	}
	msg := fmt.Sprintf("اتصال API v2 برقرار شد — حافظه «%s»، وضعیت %s، کد اقتصادی %s", fi.NameTrade, fi.FiscalStatus, fi.EconomicCode)
	if fi.EconomicCode != "" && fi.EconomicCode != c.EconomicCode {
		msg += " — هشدار: کد اقتصادی حافظه با تنظیمات یکسان نیست"
	}
	return msg, nil
}

func (g *V2Gateway) buildInvoice(ctx context.Context, c *Credentials, s *Submission) ([]byte, string, error) {
	d := s.Document
	adapter, identity, err := g.adapters.ResolveAdapter(d)
	if err != nil {
		return nil, "", err
	}
	items, units, err := lineCodes(ctx, g.db, c.TenantID)
	if err != nil {
		return nil, "", err
	}
	var serial int64
	var created time.Time
	var registered *time.Time
	var sendRule string
	if err := pgx.BeginFunc(ctx, g.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('tax_serial:' || $1::text))`, c.TenantID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE tax_submissions SET invoice_serial = CASE WHEN $3 THEN
			(SELECT COALESCE(MAX(invoice_serial), 0) + 1 FROM tax_submissions WHERE tenant_id = $1)
			ELSE COALESCE(invoice_serial, (SELECT COALESCE(MAX(invoice_serial), 0) + 1 FROM tax_submissions WHERE tenant_id = $1)) END
			WHERE id = $2 RETURNING invoice_serial, created_at, registered_at, send_rule`, c.TenantID, s.ID, s.Status == StatusRejected).Scan(&serial, &created, &registered, &sendRule)
	}); err != nil {
		return nil, "", err
	}
	taxID, inno, err := g.taxid.Generate(c.MemoryID, d.SourceDate, serial)
	if err != nil {
		return nil, "", err
	}
	referenceTaxID := ""
	if identity.Subject == 3 || identity.Subject == 4 {
		if referenceTaxID, err = originalTaxID(ctx, g.db, c.TenantID, d); err != nil {
			return nil, "", err
		}
	}
	registeredAt, rule := time.Time{}, 0
	if registered != nil && sendRule == "article9" {
		registeredAt, rule = *registered, 1
	}
	payload, err := adapter.Build(AdapterBuildContext{TaxID: taxID, Serial: inno, SellerEconomicCode: c.EconomicCode, ReferenceTaxID: referenceTaxID, VATCalled: c.VATCalled, SendRule: rule,
		Issued: issuedAt(d.SourceDate, created), Registered: registeredAt, SendingAt: time.Now(), ItemCodes: items, UnitCodes: units}, d, identity)
	if err == nil {
		_, err = g.db.Exec(ctx, `UPDATE tax_submissions SET invoice_type=$2,invoice_pattern=$3,invoice_subject=$4,invoice_adapter=$5,invoice_schema_version=$6 WHERE id=$1`,
			s.ID, identity.Type, identity.Pattern, identity.Subject, adapter.Key(), adapter.SchemaVersion())
	}
	return payload, taxID, err
}

func (g *V2Gateway) Send(ctx context.Context, c *Credentials, s *Submission) (*SendResult, error) {
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	payload, taxID, err := g.buildInvoice(ctx, c, s)
	if err != nil {
		return nil, err
	}
	server, err := g.serverKey(ctx, c, identity)
	if err != nil {
		return nil, err
	}
	jwe, err := g.c.EncryptInvoice(payload, identity, server)
	if err != nil {
		return nil, fmt.Errorf("امضا یا رمزگذاری صورتحساب ناموفق: %w", err)
	}
	packet := official.V2InvoicePacket{Payload: jwe}
	requestUID := s.ID
	if parsed, parseErr := uuid.Parse(strings.TrimSpace(s.OfficialUID)); parseErr == nil {
		requestUID = parsed
	}
	packet.Header.RequestTraceID, packet.Header.FiscalID = requestUID.String(), c.MemoryID
	results, err := g.c.SendInvoices(ctx, c.MemoryID, identity, []official.V2InvoicePacket{packet})
	if err != nil {
		return nil, err
	}
	if len(results) == 0 || strings.TrimSpace(results[0].ReferenceNumber) == "" {
		raw, _ := json.Marshal(results)
		return nil, fmt.Errorf("سامانه برای صورتحساب رسید پیگیری برنگرداند: %s", string(raw))
	}
	uid, err := uuid.Parse(strings.TrimSpace(results[0].UID))
	if err != nil || uid != requestUID {
		return nil, fmt.Errorf("uid پاسخ سامانه با requestTraceId صورتحساب تطابق ندارد: %q", results[0].UID)
	}
	return &SendResult{UID: uid.String(), Reference: results[0].ReferenceNumber, TaxID: taxID, OfficialStatus: "IN_PROGRESS", ResponseCode: results[0].PacketType}, nil
}

func inquiryMessage(in *official.V2InquiryResult) (string, string) {
	parts, code := []string{}, ""
	for _, item := range append(in.Data.Error, in.Data.Warning...) {
		if code == "" {
			code = item.Code
		}
		text := strings.TrimSpace(strings.Join([]string{item.Code, item.Message, item.ErrorType}, " "))
		if text != "" {
			parts = append(parts, text)
		}
	}
	return code, strings.Join(parts, "؛ ")
}

func (g *V2Gateway) Inquire(ctx context.Context, c *Credentials, reference string) (*InquiryResult, error) {
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	items, err := g.c.InquiryByReferenceV2(ctx, c.MemoryID, identity, []string{reference}, time.Now().AddDate(0, 0, -7), time.Now())
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.ReferenceNumber != "" && item.ReferenceNumber != reference {
			continue
		}
		return g.mapInquiry(ctx, c, identity, &item, reference, "")
	}
	return nil, errors.New("نتیجه‌ای برای این شماره پیگیری در پاسخ سامانه نیست")
}

func (g *V2Gateway) InquireUID(ctx context.Context, c *Credentials, uid string) (*InquiryResult, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(uid))
	if err != nil {
		return nil, errors.New("uid صورتحساب معتبر نیست")
	}
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	items, err := g.c.InquiryByUIDV2(ctx, c.MemoryID, identity, []string{parsed.String()}, c.MemoryID, time.Now().AddDate(0, 0, -7), time.Now())
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.UID != "" && item.UID != parsed.String() {
			continue
		}
		return g.mapInquiry(ctx, c, identity, &item, item.ReferenceNumber, parsed.String())
	}
	return nil, errors.New("نتیجه‌ای برای uid صورتحساب در پاسخ سامانه نیست")
}

func (g *V2Gateway) mapInquiry(ctx context.Context, c *Credentials, identity *official.V2Certificate, item *official.V2InquiryResult, reference, uid string) (*InquiryResult, error) {
	if uid != "" && item.UID != "" && item.UID != uid {
		return nil, errors.New("uid پاسخ استعلام با درخواست تطابق ندارد")
	}
	if item.Status == "SUCCESS" {
		if strings.TrimSpace(item.Sign) == "" {
			return nil, errors.New("پاسخ موفق سامانه فاقد امضای تایید است")
		}
		server, err := g.serverKey(ctx, c, identity)
		if err != nil {
			return nil, err
		}
		confirmation, err := official.VerifyV2Confirmation(item.Sign, server)
		if err != nil {
			return nil, err
		}
		if confirmation.ReferenceNumber != reference || confirmation.ClientID != c.MemoryID {
			return nil, errors.New("محتوای امضاشده پاسخ استعلام با درخواست یا حافظه مالیاتی تطابق ندارد")
		}
	}
	code, message := inquiryMessage(item)
	out := &InquiryResult{Reference: item.ReferenceNumber, OfficialStatus: item.Status, ResponseCode: code, Message: message, UID: item.UID}
	for _, x := range item.Data.Error {
		out.Errors = append(out.Errors, OfficialMessage{Code: x.Code, Message: x.Message, Type: x.ErrorType})
	}
	for _, x := range item.Data.Warning {
		out.Warnings = append(out.Warnings, OfficialMessage{Code: x.Code, Message: x.Message, Type: x.ErrorType})
	}
	switch item.Status {
	case "SUCCESS":
		out.Status = StatusAccepted
	case "FAILED":
		out.Status = StatusRejected
	case "IN_PROGRESS", "TIMEOUT":
		out.Status = StatusSubmitted
	case "NOT_FOUND":
		return nil, errors.New("سامانه نتیجه‌ای برای این درخواست پیدا نکرد")
	default:
		out.Status = StatusSubmitted
	}
	return out, nil
}

func (g *V2Gateway) Taxpayer(ctx context.Context, c *Credentials, economicCode string) (*TaxpayerResult, error) {
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	out, err := g.c.TaxpayerInformation(ctx, c.MemoryID, identity, economicCode)
	if err != nil {
		return nil, err
	}
	return &TaxpayerResult{Name: out.NameTrade, Status: out.TaxpayerStatus, NationalID: out.NationalID}, nil
}

func (g *V2Gateway) InvoiceStatuses(ctx context.Context, c *Credentials, taxIDs []string) ([]InvoiceStatusResult, error) {
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	items, err := g.c.InvoiceStatuses(ctx, c.MemoryID, identity, taxIDs)
	if err != nil {
		return nil, err
	}
	out := make([]InvoiceStatusResult, 0, len(items))
	for _, item := range items {
		errText := ""
		if item.Error != nil {
			errText = *item.Error
		}
		out = append(out, InvoiceStatusResult{TaxID: item.TaxID, Status: item.InvoiceStatus, Article6Status: item.Article6Status, Error: errText})
	}
	return out, nil
}

func (g *V2Gateway) Pay(ctx context.Context, c *Credentials, p *PaymentInput) (*PaymentResult, error) {
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	out, err := g.c.SendPayment(ctx, c.MemoryID, identity, &official.V2PaymentRequest{TaxID: p.TaxID,
		PaidAmount: json.Number(p.Amount.String()), PaymentDate: p.Date.UnixMilli(), PaymentMethod: p.Method,
		TerminalNumber: p.TerminalNumber, ReferenceNumber: p.ReferenceNumber})
	if err != nil {
		return nil, err
	}
	code, message := "", ""
	if len(out.Error) > 0 {
		code, message = out.Error[0].Code, out.Error[0].Message
	}
	return &PaymentResult{Status: out.RequestStatus, Code: code, Message: message}, nil
}

func (g *V2Gateway) SearchInquiries(ctx context.Context, c *Credentials, f InquiryFilter) ([]OfficialInquiry, error) {
	identity, err := g.identity(c)
	if err != nil {
		return nil, err
	}
	var items []official.V2InquiryResult
	if len(f.UIDs) > 0 {
		items, err = g.c.InquiryByUIDV2(ctx, c.MemoryID, identity, f.UIDs, c.MemoryID, f.Start, f.End)
	} else {
		items, err = g.c.InquiryRangeV2(ctx, c.MemoryID, identity, f.Start, f.End, f.Page, f.Size, f.Status)
	}
	if err != nil {
		return nil, err
	}
	out := make([]OfficialInquiry, 0, len(items))
	for _, item := range items {
		x := OfficialInquiry{Reference: item.ReferenceNumber, UID: item.UID, Status: item.Status, FiscalID: item.FiscalID}
		for _, m := range item.Data.Error {
			x.Errors = append(x.Errors, OfficialMessage{Code: m.Code, Message: m.Message, Type: m.ErrorType})
		}
		for _, m := range item.Data.Warning {
			x.Warnings = append(x.Warnings, OfficialMessage{Code: m.Code, Message: m.Message, Type: m.ErrorType})
		}
		out = append(out, x)
	}
	return out, nil
}
