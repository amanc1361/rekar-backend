package moadian

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/utils"
)

// SettingsView — تنظیمات قابل نمایش (کلید خصوصی هرگز برنمی‌گردد؛ فقط اثرانگشت کلید عمومی)
type SettingsView struct {
	APIVersion            string            `json:"api_version"`
	VATCalled             bool              `json:"vat_called"`
	MemoryID              string            `json:"memory_id"`
	EconomicCode          string            `json:"economic_code"`
	KeyConfigured         bool              `json:"key_configured"`
	KeyFingerprint        string            `json:"key_fingerprint"`
	CertificateConfigured bool              `json:"certificate_configured"`
	IsActive              bool              `json:"is_active"`
	OfficialConnection    string            `json:"official_connection"` // وضعیت اتصال رسمی (از پیکربندی سرور)
	UpdatedBy             *uuid.UUID        `json:"updated_by"`
	UpdatedAt             *time.Time        `json:"updated_at"`
	CSRDefaults           CSRDefaults       `json:"csr_defaults"`
	KeyMaterialAvailable  bool              `json:"key_material_available"`
	KeyMaterialProfile    *KeyMaterialInput `json:"key_material_profile,omitempty"`
}

// CSRDefaults — مشخصات ثبتی قابل استفاده برای پیش‌پرکردن فرم درخواست مهر سازمانی.
type CSRDefaults struct {
	Organization string `json:"organization"`
	NationalID   string `json:"national_id"`
}

// SettingsInput — PrivateKeyPEM خالی = کلید قبلی بماند
type SettingsInput struct {
	APIVersion        string `json:"api_version"`
	VATCalled         *bool  `json:"vat_called"`
	MemoryID          string `json:"memory_id"`
	EconomicCode      string `json:"economic_code"`
	PrivateKeyPEM     string `json:"private_key_pem"`
	CertificatePEM    string `json:"certificate_pem"`
	RemovePrivateKey  bool   `json:"remove_private_key"`
	RemoveCertificate bool   `json:"remove_certificate"`
	IsActive          bool   `json:"is_active"`
}

// Credentials — اعتبارنامه‌ی رمزگشایی‌شده فقط برای درگاه رسمی (هرگز لاگ یا پاسخ نمی‌شود)
type Credentials struct {
	TenantID       uuid.UUID
	APIVersion     string
	MemoryID       string
	EconomicCode   string
	VATCalled      bool
	PrivateKey     crypto.Signer
	KeyFingerprint string
	Certificate    string
}

var (
	memoryRe   = regexp.MustCompile(`^[A-Za-z0-9]{6}$`)
	economicRe = regexp.MustCompile(`^[0-9]{11,14}$`)
)

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

// parsePrivateKey — PEM کلید خصوصی RSA-2048 (PKCS#1 یا PKCS#8)؛ متن خطا شامل محتوای کلید نیست.
func parsePrivateKey(p string) (crypto.Signer, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(p)))
	if block == nil {
		return nil, bad("TAX_KEY_INVALID", "کلید خصوصی باید در قالب PEM باشد")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if s, ok := k.(crypto.Signer); ok {
			if rk, ok := s.(*rsa.PrivateKey); ok && rk.N.BitLen() == 2048 {
				return rk, nil
			}
			return nil, bad("TAX_KEY_INVALID", "کلید خصوصی سامانه مودیان باید RSA با طول ۲۰۴۸ بیت باشد")
		}
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		if k.N.BitLen() != 2048 {
			return nil, bad("TAX_KEY_INVALID", "کلید خصوصی سامانه مودیان باید RSA با طول ۲۰۴۸ بیت باشد")
		}
		return k, nil
	}
	return nil, bad("TAX_KEY_INVALID", "کلید خصوصی خوانده نشد (RSA ۲۰۴۸ بیتی در قالب PEM لازم است)")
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
	v := &SettingsView{APIVersion: APIVersionV1, VATCalled: true, OfficialConnection: s.gw.Status()}
	var fp, cert *string
	err := s.db.QueryRow(ctx, `SELECT api_version, vat_called, memory_id, economic_code, private_key_enc IS NOT NULL, key_fingerprint, certificate_pem, is_active, updated_by, updated_at
	                           FROM tax_moadian_settings WHERE tenant_id = $1`, tenantID).Scan(&v.APIVersion, &v.VATCalled, &v.MemoryID, &v.EconomicCode, &v.KeyConfigured, &fp, &cert, &v.IsActive, &v.UpdatedBy, &v.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if fp != nil {
		v.KeyFingerprint = *fp
	}
	v.CertificateConfigured = cert != nil && *cert != ""
	profile := &KeyMaterialInput{}
	var publicKey, csr *string
	err = s.db.QueryRow(ctx, `SELECT public_key_pem,csr_pem,COALESCE(csr_common_name,''),COALESCE(csr_organization,''),
		COALESCE(csr_organizational_unit,''),COALESCE(csr_province,''),COALESCE(csr_locality,''),COALESCE(csr_national_id,''),COALESCE(csr_email,'')
		FROM tax_moadian_settings WHERE tenant_id=$1`, tenantID).Scan(&publicKey, &csr, &profile.CommonName, &profile.Organization,
		&profile.OrganizationalUnit, &profile.Province, &profile.Locality, &profile.NationalID, &profile.Email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	v.KeyMaterialAvailable = v.KeyConfigured && publicKey != nil && csr != nil
	if profile.CommonName != "" {
		v.KeyMaterialProfile = profile
	}
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(NULLIF(legal_name,''), name), COALESCE(national_id,'') FROM tenants WHERE id=$1`, tenantID).
		Scan(&v.CSRDefaults.Organization, &v.CSRDefaults.NationalID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return v, nil
}

func (s *Settings) Save(ctx context.Context, tenantID, userID uuid.UUID, in *SettingsInput) (*SettingsView, error) {
	in.APIVersion = strings.ToLower(strings.TrimSpace(in.APIVersion))
	if in.APIVersion == "" {
		in.APIVersion = APIVersionV1
	}
	if in.APIVersion != APIVersionV1 && in.APIVersion != APIVersionV2 {
		return nil, bad("TAX_API_VERSION_INVALID", "نسخه اتصال باید v1 یا v2 باشد")
	}
	in.MemoryID, in.EconomicCode = strings.ToUpper(strings.TrimSpace(in.MemoryID)), strings.TrimSpace(in.EconomicCode)
	if in.MemoryID != "" && !memoryRe.MatchString(in.MemoryID) {
		return nil, bad("TAX_MEMORY_ID_INVALID", "شناسه‌ی یکتای حافظه‌ی مالیاتی باید دقیقاً ۶ کاراکتر شامل حروف لاتین و رقم باشد")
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
	if in.RemovePrivateKey && enc != nil {
		return nil, bad("TAX_KEY_ACTION_CONFLICT", "جایگزینی و حذف کلید خصوصی را هم‌زمان انتخاب نکنید")
	}
	var cert *string
	if c := strings.TrimSpace(in.CertificatePEM); c != "" {
		if b, _ := pem.Decode([]byte(c)); b == nil {
			return nil, bad("TAX_CERT_INVALID", "گواهی باید در قالب PEM باشد")
		} else if parsed, err := x509.ParseCertificate(b.Bytes); err != nil {
			return nil, bad("TAX_CERT_INVALID", "گواهی خوانده نشد")
		} else if rk, ok := parsed.PublicKey.(*rsa.PublicKey); !ok || rk.N.BitLen() != 2048 {
			return nil, bad("TAX_CERT_INVALID", "گواهی باید دارای کلید عمومی RSA ۲۰۴۸ بیتی باشد")
		}
		cert = &c
	}
	if in.RemoveCertificate && cert != nil {
		return nil, bad("TAX_CERT_ACTION_CONFLICT", "جایگزینی و حذف گواهی را هم‌زمان انتخاب نکنید")
	}

	var oldVersion, oldMemory, oldEconomic string
	var oldEnc, oldFP, oldCert *string
	var oldActive, oldVATCalled, oldExists bool
	err := s.db.QueryRow(ctx, `SELECT api_version, vat_called, memory_id, economic_code, private_key_enc, key_fingerprint, certificate_pem, is_active FROM tax_moadian_settings WHERE tenant_id=$1`, tenantID).
		Scan(&oldVersion, &oldVATCalled, &oldMemory, &oldEconomic, &oldEnc, &oldFP, &oldCert, &oldActive)
	if err == nil {
		oldExists = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if enc == nil && !in.RemovePrivateKey {
		enc, fp = oldEnc, oldFP
	}
	reencrypted := false
	if oldEnc != nil && enc == oldEnc && strings.TrimSpace(in.PrivateKeyPEM) == "" && !in.RemovePrivateKey {
		plain, err := utils.Decrypt(*oldEnc)
		if err != nil {
			return nil, apperror.New("TAX_KEY_DECRYPT_FAILED", "کلید خصوصی ذخیره‌شده قابل رمزگشایی نیست", 409)
		}
		rotated, err := utils.Encrypt(plain)
		if err != nil {
			return nil, apperror.New("TAX_KEY_ENCRYPTION_UNAVAILABLE", "رمزنگاری کلید روی سرور پیکربندی نشده است", 503)
		}
		enc, reencrypted = &rotated, true
	}
	if cert == nil && !in.RemoveCertificate {
		cert = oldCert
	}
	vatCalled := true
	if oldExists {
		vatCalled = oldVATCalled
	}
	if in.VATCalled != nil {
		vatCalled = *in.VATCalled
	}
	if in.IsActive {
		if in.MemoryID == "" || in.EconomicCode == "" || enc == nil {
			return nil, bad("TAX_SETTINGS_INCOMPLETE", "برای فعال‌سازی اتصال، شناسه حافظه، کد اقتصادی و کلید خصوصی الزامی است")
		}
		if in.APIVersion == APIVersionV2 && cert == nil {
			return nil, bad("TAX_CERT_REQUIRED", "برای فعال‌سازی اتصال API نسخه ۲، گواهی امضای X.509 الزامی است")
		}
	}
	if in.APIVersion == APIVersionV2 && enc != nil && cert != nil {
		plain, err := utils.Decrypt(*enc)
		if err != nil {
			return nil, apperror.New("TAX_KEY_DECRYPT_FAILED", "کلید خصوصی ذخیره‌شده قابل رمزگشایی نیست", 409)
		}
		key, err := parsePrivateKey(plain)
		if err != nil {
			return nil, err
		}
		block, _ := pem.Decode([]byte(*cert))
		if block == nil {
			return nil, bad("TAX_CERT_INVALID", "گواهی ذخیره‌شده در قالب PEM معتبر نیست")
		}
		parsed, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, bad("TAX_CERT_INVALID", "گواهی ذخیره‌شده خوانده نشد")
		}
		certKey, ok := parsed.PublicKey.(*rsa.PublicKey)
		keyRSA := key.(*rsa.PrivateKey)
		if !ok || certKey.N.Cmp(keyRSA.N) != 0 || certKey.E != keyRSA.E {
			return nil, bad("TAX_CERT_KEY_MISMATCH", "گواهی با کلید خصوصی ثبت‌شده تطابق ندارد")
		}
		now := time.Now()
		if now.Before(parsed.NotBefore) || now.After(parsed.NotAfter) {
			return nil, bad("TAX_CERT_EXPIRED", "گواهی در بازه اعتبار خود نیست")
		}
		if parsed.KeyUsage != 0 && parsed.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
			return nil, bad("TAX_CERT_USAGE_INVALID", "گواهی اجازه امضای دیجیتال ندارد (Digital Signature در Key Usage لازم است)")
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	_, err = tx.Exec(ctx, `
		INSERT INTO tax_moadian_settings (tenant_id, api_version, vat_called, memory_id, economic_code, private_key_enc, key_fingerprint, certificate_pem, is_active, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (tenant_id) DO UPDATE SET api_version = EXCLUDED.api_version, vat_called = EXCLUDED.vat_called, memory_id = EXCLUDED.memory_id, economic_code = EXCLUDED.economic_code,
		       private_key_enc = EXCLUDED.private_key_enc, key_fingerprint = EXCLUDED.key_fingerprint,
		       certificate_pem = EXCLUDED.certificate_pem,
		       is_active = EXCLUDED.is_active, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
		tenantID, in.APIVersion, vatCalled, in.MemoryID, in.EconomicCode, enc, fp, cert, in.IsActive, userID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	action := "updated"
	if !oldExists {
		action = "created"
	}
	changed := []string{}
	if !oldExists || oldVersion != in.APIVersion {
		changed = append(changed, "api_version")
	}
	if !oldExists || oldVATCalled != vatCalled {
		changed = append(changed, "vat_called")
	}
	if !oldExists || oldMemory != in.MemoryID {
		changed = append(changed, "memory_id")
	}
	if !oldExists || oldEconomic != in.EconomicCode {
		changed = append(changed, "economic_code")
	}
	if !oldExists || oldActive != in.IsActive {
		changed = append(changed, "is_active")
	}
	if strings.TrimSpace(in.PrivateKeyPEM) != "" {
		changed = append(changed, "private_key_replaced")
	}
	if in.RemovePrivateKey {
		changed = append(changed, "private_key_removed")
	}
	if reencrypted {
		changed = append(changed, "private_key_reencrypted")
	}
	if strings.TrimSpace(in.CertificatePEM) != "" {
		changed = append(changed, "certificate_replaced")
	}
	if in.RemoveCertificate {
		changed = append(changed, "certificate_removed")
	}
	if _, err = tx.Exec(ctx, `INSERT INTO tax_moadian_settings_audit(tenant_id,user_id,action,changed_fields,key_fingerprint) VALUES($1,$2,$3,$4,$5)`, tenantID, userID, action, changed, fp); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if inv, ok := s.gw.(interface{ InvalidateCredentials(uuid.UUID) }); ok {
		inv.InvalidateCredentials(tenantID)
	}
	return s.Get(ctx, tenantID)
}

// credentials — رمزگشایی برای درگاه رسمی؛ ایرادها به‌صورت فهرست خطای قابل نمایش
func (s *Settings) credentials(ctx context.Context, tenantID uuid.UUID) (*Credentials, []string) {
	c := Credentials{TenantID: tenantID, APIVersion: APIVersionV1, VATCalled: true}
	var enc, cert, fp *string
	var active bool
	err := s.db.QueryRow(ctx, `SELECT api_version, vat_called, memory_id, economic_code, private_key_enc, certificate_pem, key_fingerprint, is_active FROM tax_moadian_settings WHERE tenant_id = $1`, tenantID).
		Scan(&c.APIVersion, &c.VATCalled, &c.MemoryID, &c.EconomicCode, &enc, &cert, &fp, &active)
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
		if fp != nil {
			c.KeyFingerprint = *fp
		}
	}
	if cert != nil {
		c.Certificate = *cert
	}
	if c.APIVersion == APIVersionV2 && strings.TrimSpace(c.Certificate) == "" {
		problems = append(problems, "گواهی امضای X.509 برای اتصال API نسخه ۲ تنظیم نشده است")
	}
	return &c, problems
}

// TestResult — نتیجه‌ی «تست ارتباط»
type TestResult struct {
	ConfigurationOK bool      `json:"configuration_ok"`
	OfficialOK      bool      `json:"official_ok"`
	Problems        []string  `json:"problems"`
	Official        string    `json:"official"` // نتیجه‌ی بخش رسمی (یا دلیل انجام‌نشدن)
	TestedAt        time.Time `json:"tested_at"`
}

// Test — اعتبارسنجی محلی کامل تنظیمات و کلید؛ بخش رسمی فقط اگر درگاه رسمی در دسترس باشد. صورتحساب نمی‌سازد.
func (s *Settings) Test(ctx context.Context, tenantID uuid.UUID) *TestResult {
	c, problems := s.credentials(ctx, tenantID)
	r := &TestResult{ConfigurationOK: len(problems) == 0, Problems: problems, TestedAt: time.Now()}
	if r.ConfigurationOK {
		msg, err := s.gw.Check(ctx, c)
		if err != nil {
			r.Official = err.Error()
		} else {
			r.Official, r.OfficialOK = msg, true
		}
	} else {
		r.Official = "به دلیل نقص تنظیمات بررسی نشد"
	}
	return r
}

type SettingsAuditEntry struct {
	ID             uuid.UUID `json:"id"`
	UserID         uuid.UUID `json:"user_id"`
	Action         string    `json:"action"`
	ChangedFields  []string  `json:"changed_fields"`
	KeyFingerprint string    `json:"key_fingerprint"`
	CreatedAt      time.Time `json:"created_at"`
}

func (s *Settings) Audit(ctx context.Context, tenantID uuid.UUID) ([]SettingsAuditEntry, error) {
	rows, err := s.db.Query(ctx, `SELECT id,user_id,action,changed_fields,COALESCE(key_fingerprint,''),created_at FROM tax_moadian_settings_audit WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 20`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []SettingsAuditEntry{}
	for rows.Next() {
		var x SettingsAuditEntry
		if err := rows.Scan(&x.ID, &x.UserID, &x.Action, &x.ChangedFields, &x.KeyFingerprint, &x.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
