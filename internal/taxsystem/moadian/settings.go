package moadian

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/utils"
)

// SettingsView — تنظیمات قابل نمایش (کلید خصوصی هرگز برنمی‌گردد؛ فقط اثرانگشت کلید عمومی)
type SettingsView struct {
	MemoryID              string `json:"memory_id"`
	EconomicCode          string `json:"economic_code"`
	KeyConfigured         bool   `json:"key_configured"`
	KeyFingerprint        string `json:"key_fingerprint"`
	CertificateConfigured bool   `json:"certificate_configured"`
	IsActive              bool   `json:"is_active"`
	OfficialConnection    string `json:"official_connection"` // وضعیت اتصال رسمی (از پیکربندی سرور)
}

// SettingsInput — PrivateKeyPEM خالی = کلید قبلی بماند
type SettingsInput struct {
	MemoryID       string `json:"memory_id"`
	EconomicCode   string `json:"economic_code"`
	PrivateKeyPEM  string `json:"private_key_pem"`
	CertificatePEM string `json:"certificate_pem"`
	IsActive       bool   `json:"is_active"`
}

// Credentials — اعتبارنامه‌ی رمزگشایی‌شده فقط برای درگاه رسمی (هرگز لاگ یا پاسخ نمی‌شود)
type Credentials struct {
	TenantID     uuid.UUID
	MemoryID     string
	EconomicCode string
	PrivateKey   crypto.Signer
	Certificate  string
}

var (
	memoryRe   = regexp.MustCompile(`^[A-Za-z0-9]{1,20}$`)
	economicRe = regexp.MustCompile(`^[0-9]{11,14}$`)
)

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

// parsePrivateKey — PEM کلید خصوصی RSA یا EC (PKCS#1، PKCS#8 یا SEC1)؛ متن خطا شامل محتوای کلید نیست
func parsePrivateKey(p string) (crypto.Signer, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(p)))
	if block == nil {
		return nil, bad("TAX_KEY_INVALID", "کلید خصوصی باید در قالب PEM باشد")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if s, ok := k.(crypto.Signer); ok {
			return s, nil
		}
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	if k, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	return nil, bad("TAX_KEY_INVALID", "کلید خصوصی خوانده نشد (PEM از نوع RSA یا EC لازم است)")
}

func fingerprint(k crypto.Signer) string {
	der, _ := x509.MarshalPKIXPublicKey(k.Public())
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

type Settings struct {
	db *pgxpool.Pool
	gw Gateway
}

func NewSettings(db *pgxpool.Pool, gw Gateway) *Settings { return &Settings{db: db, gw: gw} }

func (s *Settings) Get(ctx context.Context, tenantID uuid.UUID) (*SettingsView, error) {
	v := &SettingsView{OfficialConnection: s.gw.Status()}
	var fp, cert *string
	err := s.db.QueryRow(ctx, `SELECT memory_id, economic_code, private_key_enc IS NOT NULL, key_fingerprint, certificate_pem, is_active
	                           FROM tax_moadian_settings WHERE tenant_id = $1`, tenantID).Scan(&v.MemoryID, &v.EconomicCode, &v.KeyConfigured, &fp, &cert, &v.IsActive)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if fp != nil {
		v.KeyFingerprint = *fp
	}
	v.CertificateConfigured = cert != nil && *cert != ""
	return v, nil
}

func (s *Settings) Save(ctx context.Context, tenantID, userID uuid.UUID, in *SettingsInput) (*SettingsView, error) {
	in.MemoryID, in.EconomicCode = strings.TrimSpace(in.MemoryID), strings.TrimSpace(in.EconomicCode)
	if in.MemoryID != "" && !memoryRe.MatchString(in.MemoryID) {
		return nil, bad("TAX_MEMORY_ID_INVALID", "شناسه‌ی یکتای حافظه‌ی مالیاتی فقط حروف لاتین و رقم است")
	}
	if in.EconomicCode != "" && !economicRe.MatchString(in.EconomicCode) {
		return nil, bad("TAX_ECONOMIC_CODE_INVALID", "کد اقتصادی باید ۱۱ تا ۱۴ رقم باشد")
	}
	var enc, fp *string
	if strings.TrimSpace(in.PrivateKeyPEM) != "" {
		k, err := parsePrivateKey(in.PrivateKeyPEM)
		if err != nil {
			return nil, err
		}
		e, err := utils.Encrypt(strings.TrimSpace(in.PrivateKeyPEM))
		if err != nil {
			return nil, apperror.New("TAX_KEY_ENCRYPTION_UNAVAILABLE", "رمزنگاری کلید روی سرور پیکربندی نشده است (REKAR_ENCRYPTION_KEY)", 503)
		}
		f := fingerprint(k)
		enc, fp = &e, &f
	}
	var cert *string
	if c := strings.TrimSpace(in.CertificatePEM); c != "" {
		if b, _ := pem.Decode([]byte(c)); b == nil {
			return nil, bad("TAX_CERT_INVALID", "گواهی باید در قالب PEM باشد")
		} else if _, err := x509.ParseCertificate(b.Bytes); err != nil {
			return nil, bad("TAX_CERT_INVALID", "گواهی خوانده نشد")
		}
		cert = &c
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO tax_moadian_settings (tenant_id, memory_id, economic_code, private_key_enc, key_fingerprint, certificate_pem, is_active, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (tenant_id) DO UPDATE SET memory_id = EXCLUDED.memory_id, economic_code = EXCLUDED.economic_code,
		       private_key_enc = COALESCE(EXCLUDED.private_key_enc, tax_moadian_settings.private_key_enc),
		       key_fingerprint = COALESCE(EXCLUDED.key_fingerprint, tax_moadian_settings.key_fingerprint),
		       certificate_pem = COALESCE(EXCLUDED.certificate_pem, tax_moadian_settings.certificate_pem),
		       is_active = EXCLUDED.is_active, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		tenantID, in.MemoryID, in.EconomicCode, enc, fp, cert, in.IsActive, userID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Get(ctx, tenantID)
}

// credentials — رمزگشایی برای درگاه رسمی؛ ایرادها به‌صورت فهرست خطای قابل نمایش
func (s *Settings) credentials(ctx context.Context, tenantID uuid.UUID) (*Credentials, []string) {
	c := Credentials{TenantID: tenantID}
	var enc, cert *string
	var active bool
	err := s.db.QueryRow(ctx, `SELECT memory_id, economic_code, private_key_enc, certificate_pem, is_active FROM tax_moadian_settings WHERE tenant_id = $1`, tenantID).
		Scan(&c.MemoryID, &c.EconomicCode, &enc, &cert, &active)
	if err != nil {
		return nil, []string{"تنظیمات سامانه مودیان ثبت نشده است"}
	}
	var problems []string
	if !active {
		problems = append(problems, "اتصال به سامانه مودیان در تنظیمات غیرفعال است")
	}
	if c.MemoryID == "" {
		problems = append(problems, "شناسه‌ی یکتای حافظه‌ی مالیاتی تنظیم نشده است")
	}
	if c.EconomicCode == "" {
		problems = append(problems, "کد اقتصادی فروشنده تنظیم نشده است")
	}
	if enc == nil {
		problems = append(problems, "کلید خصوصی اتصال تنظیم نشده است")
	} else if p, err := utils.Decrypt(*enc); err != nil {
		problems = append(problems, "کلید خصوصی ذخیره‌شده رمزگشایی نشد (کلید رمزنگاری سرور تغییر کرده است؟)")
	} else if k, err := parsePrivateKey(p); err != nil {
		problems = append(problems, "کلید خصوصی ذخیره‌شده نامعتبر است")
	} else {
		c.PrivateKey = k
	}
	if cert != nil {
		c.Certificate = *cert
	}
	return &c, problems
}

// TestResult — نتیجه‌ی «تست ارتباط»
type TestResult struct {
	ConfigurationOK bool     `json:"configuration_ok"`
	Problems        []string `json:"problems"`
	Official        string   `json:"official"` // نتیجه‌ی بخش رسمی (یا دلیل انجام‌نشدن)
}

// Test — اعتبارسنجی محلی کامل تنظیمات و کلید؛ بخش رسمی فقط اگر درگاه رسمی در دسترس باشد. صورتحساب نمی‌سازد.
func (s *Settings) Test(ctx context.Context, tenantID uuid.UUID) *TestResult {
	c, problems := s.credentials(ctx, tenantID)
	r := &TestResult{ConfigurationOK: len(problems) == 0, Problems: problems}
	if r.ConfigurationOK {
		r.Official = s.gw.Check(ctx, c)
	} else {
		r.Official = "به دلیل نقص تنظیمات بررسی نشد"
	}
	return r
}

var _ = ecdsa.PublicKey{}
var _ = rsa.PublicKey{}
