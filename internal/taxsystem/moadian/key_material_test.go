package moadian

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
)

func TestGenerateKeyMaterialMoadianProfile(t *testing.T) {
	out, err := GenerateKeyMaterial(KeyMaterialInput{
		CommonName: "RekarCompany", Organization: "شرکت نمونه ریکار", OrganizationalUnit: "مالی",
		Province: "تهران", Locality: "تهران", NationalID: "۱۴۰۰۱۲۳۴۵۶۷", Email: "finance@example.ir",
	})
	if err != nil {
		t.Fatal(err)
	}
	privateBlock, _ := pem.Decode([]byte(out.PrivateKeyPEM))
	publicBlock, _ := pem.Decode([]byte(out.PublicKeyPEM))
	csrBlock, _ := pem.Decode([]byte(out.CSRPEM))
	if privateBlock == nil || privateBlock.Type != "PRIVATE KEY" || publicBlock == nil || publicBlock.Type != "PUBLIC KEY" || csrBlock == nil || csrBlock.Type != "CERTIFICATE REQUEST" {
		t.Fatalf("unexpected PEM output types: %v %v %v", privateBlock, publicBlock, csrBlock)
	}
	parsedPrivate, err := x509.ParsePKCS8PrivateKey(privateBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	key := parsedPrivate.(*rsa.PrivateKey)
	if key.N.BitLen() != 2048 {
		t.Fatalf("RSA bits=%d", key.N.BitLen())
	}
	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := csr.CheckSignature(); err != nil {
		t.Fatal(err)
	}
	if csr.SignatureAlgorithm != x509.SHA256WithRSA || csr.Subject.Country[0] != "IR" || csr.Subject.CommonName != "RekarCompany" || csr.Subject.Organization[0] != "شرکت نمونه ریکار" || csr.Subject.SerialNumber != "14001234567" {
		t.Fatalf("unexpected CSR profile: %+v algorithm=%v", csr.Subject, csr.SignatureAlgorithm)
	}
	if len(csr.EmailAddresses) != 1 || csr.EmailAddresses[0] != "finance@example.ir" {
		t.Fatalf("CSR email SAN missing: %#v", csr.EmailAddresses)
	}
	foundSubjectEmail := false
	for _, name := range csr.Subject.Names {
		if name.Type.Equal(csrEmailOID) {
			foundSubjectEmail = true
		}
	}
	if !foundSubjectEmail {
		t.Fatal("CSR subject emailAddress missing")
	}
	csrPublic := csr.PublicKey.(*rsa.PublicKey)
	if csrPublic.N.Cmp(key.PublicKey.N) != 0 || len(out.Fingerprint) != 64 {
		t.Fatal("private/public/CSR keys or fingerprint do not match")
	}
}

func TestGenerateKeyMaterialValidation(t *testing.T) {
	base := KeyMaterialInput{CommonName: "Rekar", Organization: "ریکار", Province: "تهران", Locality: "تهران", NationalID: "14001234567", Email: "finance@example.ir"}
	for name, mutate := range map[string]func(*KeyMaterialInput){
		"common name":  func(in *KeyMaterialInput) { in.CommonName = "نام با فاصله" },
		"organization": func(in *KeyMaterialInput) { in.Organization = "" },
		"location":     func(in *KeyMaterialInput) { in.Locality = "" },
		"national id":  func(in *KeyMaterialInput) { in.NationalID = "123" },
		"email":        func(in *KeyMaterialInput) { in.Email = "invalid" },
	} {
		t.Run(name, func(t *testing.T) {
			in := base
			mutate(&in)
			if _, err := GenerateKeyMaterial(in); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
