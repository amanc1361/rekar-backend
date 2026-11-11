package moadian

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"net/mail"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

var (
	csrCommonNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z-]{0,63}$`)
	csrNationalIDRe = regexp.MustCompile(`^[0-9]{10,11}$`)
	csrEmailOID     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 1}
)

// KeyMaterialInput is the subject of a software organizational-seal CSR.
// Country is deliberately fixed to IR; callers cannot create an unrelated profile.
type KeyMaterialInput struct {
	CommonName         string `json:"common_name"`
	Organization       string `json:"organization"`
	OrganizationalUnit string `json:"organizational_unit"`
	Province           string `json:"province"`
	Locality           string `json:"locality"`
	NationalID         string `json:"national_id"`
	Email              string `json:"email"`
	SavePrivateKey     bool   `json:"save_private_key"`
}

// GeneratedKeyMaterial is returned exactly once. It must never be logged or persisted as a response.
type GeneratedKeyMaterial struct {
	PrivateKeyPEM   string        `json:"private_key_pem"`
	PublicKeyPEM    string        `json:"public_key_pem"`
	CSRPEM          string        `json:"csr_pem"`
	Fingerprint     string        `json:"fingerprint"`
	PrivateKeySaved bool          `json:"private_key_saved"`
	Settings        *SettingsView `json:"settings,omitempty"`
}

func normalizeKeyMaterialInput(in *KeyMaterialInput) error {
	in.CommonName = strings.TrimSpace(in.CommonName)
	in.Organization = strings.TrimSpace(in.Organization)
	in.OrganizationalUnit = strings.TrimSpace(in.OrganizationalUnit)
	in.Province = strings.TrimSpace(in.Province)
	in.Locality = strings.TrimSpace(in.Locality)
	in.NationalID = normalizeTaxDigits(strings.TrimSpace(in.NationalID))
	in.Email = strings.TrimSpace(in.Email)
	if !csrCommonNameRe.MatchString(in.CommonName) {
		return bad("TAX_CSR_COMMON_NAME_INVALID", "نام لاتین (CN) باید با حرف انگلیسی شروع شود و فقط شامل حروف انگلیسی و خط تیره باشد")
	}
	if in.Organization == "" || len([]rune(in.Organization)) > 200 {
		return bad("TAX_CSR_ORGANIZATION_INVALID", "نام رسمی شرکت (O) الزامی است و باید حداکثر ۲۰۰ نویسه باشد")
	}
	if in.Province == "" || in.Locality == "" {
		return bad("TAX_CSR_LOCATION_REQUIRED", "استان (ST) و شهر (L) برای CSR الزامی است")
	}
	if len([]rune(in.Province)) > 100 || len([]rune(in.Locality)) > 100 || len([]rune(in.OrganizationalUnit)) > 100 {
		return bad("TAX_CSR_SUBJECT_TOO_LONG", "مقادیر استان، شهر و واحد سازمانی نباید بیش از ۱۰۰ نویسه باشند")
	}
	if !csrNationalIDRe.MatchString(in.NationalID) {
		return bad("TAX_CSR_NATIONAL_ID_INVALID", "شناسه ملی باید ۱۱ رقم (یا برای شخص حقیقی کد ملی ۱۰ رقمی) باشد")
	}
	parsedEmail, err := mail.ParseAddress(in.Email)
	if err != nil || parsedEmail.Address != in.Email || parsedEmail.Name != "" || len(in.Email) > 254 {
		return bad("TAX_CSR_EMAIL_INVALID", "پست الکترونیکی معتبر برای CSR الزامی است")
	}
	return nil
}

// GenerateKeyMaterial creates an RSA-2048 key pair and a PKCS#10 CSR signed with SHA-256.
func GenerateKeyMaterial(in KeyMaterialInput) (*GeneratedKeyMaterial, error) {
	if err := normalizeKeyMaterialInput(&in); err != nil {
		return nil, err
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	subject := pkix.Name{
		Country:            []string{"IR"},
		Province:           []string{in.Province},
		Locality:           []string{in.Locality},
		Organization:       []string{in.Organization},
		OrganizationalUnit: optionalSubject(in.OrganizationalUnit),
		CommonName:         in.CommonName,
		SerialNumber:       in.NationalID,
	}
	rawSubject, err := marshalCSRSubject(subject, in.Email)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	template := &x509.CertificateRequest{
		Subject:            subject,
		RawSubject:         rawSubject,
		EmailAddresses:     []string{in.Email},
		SignatureAlgorithm: x509.SHA256WithRSA,
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, template, key)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	sum := sha256.Sum256(publicDER)
	return &GeneratedKeyMaterial{
		PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})),
		PublicKeyPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})),
		CSRPEM:        string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})),
		Fingerprint:   hex.EncodeToString(sum[:]),
	}, nil
}

func marshalCSRSubject(subject pkix.Name, email string) ([]byte, error) {
	sequence := subject.ToRDNSequence()
	sequence = append(sequence, pkix.RelativeDistinguishedNameSET{{
		Type:  csrEmailOID,
		Value: asn1.RawValue{Class: 0, Tag: 22, Bytes: []byte(email)}, // IA5String required by emailAddress
	}})
	return asn1.Marshal(sequence)
}

func optionalSubject(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}

// GenerateAndOptionallySave binds storage to the authenticated tenant and reuses the existing
// encrypted settings path and security audit. The secret is still returned only in this response.
func (s *Settings) GenerateAndOptionallySave(ctx context.Context, tenantID, userID uuid.UUID, in KeyMaterialInput) (*GeneratedKeyMaterial, error) {
	material, err := GenerateKeyMaterial(in)
	if err != nil {
		return nil, err
	}
	if !in.SavePrivateKey {
		return material, nil
	}
	current, err := s.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	view, err := s.Save(ctx, tenantID, userID, &SettingsInput{
		APIVersion: current.APIVersion, MemoryID: current.MemoryID, EconomicCode: current.EconomicCode,
		PrivateKeyPEM: material.PrivateKeyPEM, IsActive: false,
		RemoveCertificate: current.CertificateConfigured,
	})
	if err != nil {
		return nil, err
	}
	material.PrivateKeySaved = true
	material.Settings = view
	return material, nil
}
