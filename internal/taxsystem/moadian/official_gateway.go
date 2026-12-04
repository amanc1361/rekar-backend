package moadian

import (
	"context"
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

// OfficialGateway — اتصال مستقیم به API رسمی سامانه مودیان طبق دستورالعمل RC_TICS.IS_V01 (مسیر self-tsp).
type OfficialGateway struct {
	db    *pgxpool.Pool
	c     *official.Client
	taxid official.TaxIDGenerator
	base  string

	mu       sync.Mutex
	server   *official.ServerKey
	serverAt time.Time
	tokens   map[string]token // کلید: شناسه‌ی حافظه
}

type token struct {
	value string
	exp   time.Time
}

func tokenKey(c *Credentials) string {
	return c.TenantID.String() + ":" + c.MemoryID + ":" + c.KeyFingerprint
}

// InvalidateCredentials drops cached authentication after credentials change.
func (g *OfficialGateway) InvalidateCredentials(tenantID uuid.UUID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	prefix := tenantID.String() + ":"
	for k := range g.tokens {
		if strings.HasPrefix(k, prefix) {
			delete(g.tokens, k)
		}
	}
}

func NewOfficialGateway(db *pgxpool.Pool, c *official.Client, base string, taxid official.TaxIDGenerator) *OfficialGateway {
	return &OfficialGateway{db: db, c: c, taxid: taxid, base: base, tokens: map[string]token{}}
}

var _ Gateway = (*OfficialGateway)(nil)

func (g *OfficialGateway) Status() string {
	s := "اتصال مستقیم به سامانه مودیان (دستورالعمل RC_TICS.IS_V01) — " + g.base
	if _, ok := g.taxid.(official.PendingTaxID); ok {
		s += "؛ ارسال صورتحساب منتظر قالب رسمی شماره‌ی منحصربه‌فرد مالیاتی"
	}
	return s
}

// serverKey — کلید عمومی سازمان (GET_SERVER_INFORMATION)، یک ساعت نگه‌داری
func (g *OfficialGateway) serverKey(ctx context.Context) (*official.ServerKey, error) {
	g.mu.Lock()
	if g.server != nil && time.Since(g.serverAt) < time.Hour {
		k := g.server
		g.mu.Unlock()
		return k, nil
	}
	g.mu.Unlock()
	_, k, err := g.c.ServerInformation(ctx)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	g.server, g.serverAt = k, time.Now()
	g.mu.Unlock()
	return k, nil
}

// tokenFor — توکن JWT حافظه، تا یک دقیقه پیش از انقضا
func (g *OfficialGateway) tokenFor(ctx context.Context, c *Credentials) (string, error) {
	g.mu.Lock()
	k := tokenKey(c)
	if t, ok := g.tokens[k]; ok && time.Until(t.exp) > time.Minute {
		g.mu.Unlock()
		return t.value, nil
	}
	g.mu.Unlock()
	v, exp, err := g.c.GetToken(ctx, c.MemoryID, c.PrivateKey)
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.tokens[k] = token{v, exp}
	g.mu.Unlock()
	return v, nil
}

// Check — تست ارتباط واقعی: اطلاعات سرور، توکن، اطلاعات حافظه (بدون ساخت صورتحساب)
func (g *OfficialGateway) Check(ctx context.Context, c *Credentials) (string, error) {
	if _, err := g.serverKey(ctx); err != nil {
		return "", fmt.Errorf("دریافت اطلاعات سرور ناموفق: %w", err)
	}
	tok, err := g.tokenFor(ctx, c)
	if err != nil {
		return "", fmt.Errorf("دریافت توکن ناموفق (شناسه‌ی حافظه یا کلید): %w", err)
	}
	fi, err := g.c.FiscalInformation(ctx, c.MemoryID, tok, c.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("استعلام حافظه‌ی مالیاتی ناموفق: %w", err)
	}
	msg := fmt.Sprintf("اتصال برقرار شد — حافظه «%s»، وضعیت %s، شماره اقتصادی %s، حد مجاز فروش %.0f٪", fi.NameTrade, fi.FiscalStatus, fi.EconomicCode, fi.SaleThreshold)
	if fi.EconomicCode != "" && fi.EconomicCode != c.EconomicCode {
		msg += " — هشدار: با کد اقتصادی تنظیمات یکی نیست"
	}
	return msg, nil
}

// lineCodes — شناسه‌ی کالا/خدمت و کد واحد اندازه‌گیری هر ردیف از نگاشت‌های ماژول مالیاتی
func lineCodes(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, tenantID uuid.UUID) (items, units map[string]string, err error) {
	items, units = map[string]string{}, map[string]string{}
	for _, x := range []struct {
		sql string
		m   map[string]string
	}{
		{`SELECT item_type || ':' || item_id, tax_item_code FROM tax_item_codes WHERE tenant_id = $1`, items},
		{`SELECT unit_name, unit_code FROM tax_unit_codes WHERE tenant_id = $1
          UNION ALL
          SELECT item_type || ':' || item_id || ':' || unit_name, unit_code FROM tax_item_unit_codes WHERE tenant_id = $1`, units},
	} {
		rows, err := q.Query(ctx, x.sql, tenantID)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				rows.Close()
				return nil, nil, err
			}
			x.m[k] = v
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rows.Close()
	}
	return items, units, nil
}

// originalTaxID — شماره‌ی منحصربه‌فرد مالیاتی صورتحساب اصلی (برگشت از فروش، irtaxid)
func originalTaxID(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID, d *contract.Candidate) (string, error) {
	if d.OriginalSourceID == nil {
		return "", nil
	}
	var t *string
	err := db.QueryRow(ctx, `SELECT official_tax_id FROM tax_submissions WHERE tenant_id = $1 AND source_type = $2 AND source_id = $3`,
		tenantID, d.OriginalSourceType, *d.OriginalSourceID).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (t == nil || *t == "")) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return *t, nil
}

func (g *OfficialGateway) Send(ctx context.Context, c *Credentials, s *Submission) (*SendResult, error) {
	d := s.Document
	adapter, identity, err := DefaultInvoiceAdapterRegistry().ResolveAdapter(d)
	if err != nil {
		return nil, err
	}
	items, units, err := lineCodes(ctx, g.db, c.TenantID)
	if err != nil {
		return nil, err
	}
	// سریال صورتحساب: یک بار برای هر رکورد (تلاش مجدد همان taxid را می‌فرستد)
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
		        WHERE id = $2 RETURNING invoice_serial, created_at, registered_at, send_rule`,
			c.TenantID, s.ID, s.Status == StatusRejected).Scan(&serial, &created, &registered, &sendRule)
	}); err != nil {
		return nil, err
	}
	taxID, inno, err := g.taxid.Generate(c.MemoryID, d.SourceDate, serial)
	if err != nil {
		return nil, err
	}
	referenceTaxID := ""
	if identity.Subject == 3 || identity.Subject == 4 {
		if referenceTaxID, err = originalTaxID(ctx, g.db, c.TenantID, d); err != nil {
			return nil, err
		}
	}
	registeredAt, rule := time.Time{}, 0
	if registered != nil && sendRule == "article9" {
		registeredAt, rule = *registered, 1
	}
	payload, err := adapter.Build(AdapterBuildContext{TaxID: taxID, Serial: inno, SellerEconomicCode: c.EconomicCode, ReferenceTaxID: referenceTaxID, VATCalled: c.VATCalled, SendRule: rule,
		Issued: issuedAt(d.SourceDate, created), Registered: registeredAt, SendingAt: time.Now(), ItemCodes: items, UnitCodes: units}, d, identity)
	if err != nil {
		return nil, err
	}
	if _, err = g.db.Exec(ctx, `UPDATE tax_submissions SET invoice_type=$2,invoice_pattern=$3,invoice_subject=$4,invoice_adapter=$5,invoice_schema_version=$6 WHERE id=$1`,
		s.ID, identity.Type, identity.Pattern, identity.Subject, adapter.Key(), adapter.SchemaVersion()); err != nil {
		return nil, err
	}
	sk, err := g.serverKey(ctx)
	if err != nil {
		return nil, err
	}
	tok, err := g.tokenFor(ctx, c)
	if err != nil {
		return nil, err
	}
	requestUID := strings.TrimSpace(s.OfficialUID)
	if _, parseErr := uuid.Parse(requestUID); parseErr != nil {
		requestUID = uuid.NewString()
	}
	// retry is only for retransmitting the exact same packet after uncertain
	// delivery. A rejected/corrected invoice is a new request with a fresh UID.
	ref, err := g.c.SendInvoice(ctx, c.MemoryID, tok, c.PrivateKey, sk, requestUID, payload, false)
	if err != nil {
		return nil, err
	}
	return &SendResult{UID: requestUID, Reference: ref, TaxID: taxID, OfficialStatus: "QUEUED"}, nil
}

// Inquire — INQUIRY_BY_REFERENCE_NUMBER؛ SUCCESS ← پذیرفته، FAILED ← رد شده، PENDING ← ارسال‌شده
func (g *OfficialGateway) Inquire(ctx context.Context, c *Credentials, reference string) (*InquiryResult, error) {
	tok, err := g.tokenFor(ctx, c)
	if err != nil {
		return nil, err
	}
	items, err := g.c.InquiryByReference(ctx, c.MemoryID, tok, c.PrivateKey, []string{reference})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.ReferenceNumber != reference && len(items) > 1 {
			continue
		}
		message := strings.TrimSpace(it.Data.TaxResult)
		if message == "" && it.Status == "FAILED" {
			message = "پاسخ خام استعلام سامانه: " + it.RawResponse
		}
		r := &InquiryResult{OfficialStatus: it.Status, Message: message, ResponseCode: it.PacketType}
		switch it.Status {
		case "SUCCESS":
			r.Status = StatusAccepted
		case "FAILED":
			r.Status = StatusRejected
		default:
			r.Status = StatusSubmitted
		}
		return r, nil
	}
	return nil, errors.New("نتیجه‌ای برای این رسید در پاسخ استعلام نیست")
}
