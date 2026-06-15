package crypto

// رمزنگاری و امضای پکت صورتحساب برای ارسال به سامانه مودیان.
//
// جریان امنیتی سامانه مودیان (مطابق سند فنی):
//
//	۱. پکت صورتحساب (JSON) با یک کلید متقارن AES-256-GCM رمز می‌شود.
//	۲. کلید AES با کلید عمومی RSA سازمان (که در فرایند pairing دریافت شده) رمز می‌شود.
//	۳. کل پکت با کلید خصوصی مؤدی (RSA/ECDSA) امضا می‌شود تا اصالت تأیید شود.
//	۴. خروجی: { encryptedKey, iv, encryptedData, signature, ... } به سامانه ارسال می‌شود.
//
// این پیاده‌سازی AES-256-GCM + RSA-OAEP (برای wrap کلید) + RSA-PKCS1v15-SHA256
// (برای امضا) را پوشش می‌دهد که حالت رایج پایانه‌های مؤدی است.

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
)

// EncryptedEnvelope — پاکت رمزشده‌ای که به سامانه ارسال می‌شود.
type EncryptedEnvelope struct {
	// کلید AES رمزشده با کلید عمومی سازمان (Base64)
	EncryptedKey string `json:"encryptedKey"`
	// بردار اولیه‌ی AES-GCM (Base64)
	IV string `json:"iv"`
	// داده‌ی رمزشده (Base64)
	EncryptedData string `json:"encryptedData"`
	// تگ احراز اصالت GCM (Base64) — در برخی نسخه‌ها داخل EncryptedData است
	Tag string `json:"tag,omitempty"`
	// امضای دیجیتال پکت با کلید خصوصی مؤدی (Base64)
	Signature string `json:"signature"`
	// اثر انگشت کلید عمومی سازمان که برای رمزنگاری استفاده شده
	KeyID string `json:"keyId,omitempty"`
}

// EncryptInvoice پکت صورتحساب را رمز و امضا می‌کند.
//
//	plaintext     — بایت‌های JSON پکت صورتحساب
//	orgPublicPEM  — کلید عمومی سازمان امور مالیاتی (PEM)
//	signerKeyPEM  — کلید خصوصی RSA مؤدی برای امضا (PEM)
//	keyID         — شناسه‌ی کلید عمومی سازمان (اختیاری)
func EncryptInvoice(
	plaintext []byte,
	orgPublicPEM string,
	signerKeyPEM string,
	keyID string,
) (*EncryptedEnvelope, error) {
	orgPub, err := parseRSAPublicKey(orgPublicPEM)
	if err != nil {
		return nil, fmt.Errorf("کلید عمومی سازمان نامعتبر است: %w", err)
	}
	signerKey, err := parseRSAPrivateKey(signerKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("کلید خصوصی مؤدی نامعتبر است: %w", err)
	}

	// ۱. کلید AES-256 تصادفی
	aesKey := make([]byte, 32)
	if _, err := rand.Read(aesKey); err != nil {
		return nil, err
	}

	// ۲. رمزنگاری داده با AES-256-GCM
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, iv, plaintext, nil)
	// در GCM، تگ به انتهای ciphertext اضافه می‌شود
	tagLen := gcm.Overhead()
	encData := ciphertext[:len(ciphertext)-tagLen]
	tag := ciphertext[len(ciphertext)-tagLen:]

	// ۳. wrap کلید AES با RSA-OAEP کلید عمومی سازمان
	encKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, orgPub, aesKey, nil)
	if err != nil {
		return nil, fmt.Errorf("رمزنگاری کلید با شکست مواجه شد: %w", err)
	}

	// ۴. امضای کل ciphertext با کلید خصوصی مؤدی
	digest := sha256.Sum256(ciphertext)
	sig, err := rsa.SignPKCS1v15(rand.Reader, signerKey, crypto.SHA256, digest[:])
	if err != nil {
		return nil, fmt.Errorf("امضای دیجیتال با شکست مواجه شد: %w", err)
	}

	return &EncryptedEnvelope{
		EncryptedKey:  base64.StdEncoding.EncodeToString(encKey),
		IV:            base64.StdEncoding.EncodeToString(iv),
		EncryptedData: base64.StdEncoding.EncodeToString(encData),
		Tag:           base64.StdEncoding.EncodeToString(tag),
		Signature:     base64.StdEncoding.EncodeToString(sig),
		KeyID:         keyID,
	}, nil
}

// SignPacket فقط امضای یک پکت را برمی‌گرداند (بدون رمزنگاری) —
// برای endpoint هایی که فقط امضا می‌خواهند (مثل GET_TOKEN).
func SignPacket(payload []byte, signerKeyPEM string) (string, error) {
	signerKey, err := parseRSAPrivateKey(signerKeyPEM)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(payload)
	sig, err := rsa.SignPKCS1v15(rand.Reader, signerKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// BuildSignedPayload یک پکت JSON را ساخته، امضا کرده و خروجی نهایی
// {payload, signature} را برمی‌گرداند.
func BuildSignedPayload(packet any, signerKeyPEM string) ([]byte, error) {
	body, err := json.Marshal(packet)
	if err != nil {
		return nil, err
	}
	sig, err := SignPacket(body, signerKeyPEM)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"payload":   base64.StdEncoding.EncodeToString(body),
		"signature": sig,
	})
}

// ─── کمکی‌های parse کلید ───────────────────────────────────────────

func parseRSAPrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, errors.New("PEM نامعتبر")
	}
	// تلاش PKCS#1
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	// تلاش PKCS#8
	keyAny, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse کلید خصوصی: %w", err)
	}
	rsaKey, ok := keyAny.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("کلید خصوصی از نوع RSA نیست")
	}
	return rsaKey, nil
}

func parseRSAPublicKey(pemStr string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, errors.New("PEM نامعتبر")
	}
	// تلاش PKIX
	if pub, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rsaPub, ok := pub.(*rsa.PublicKey); ok {
			return rsaPub, nil
		}
		return nil, errors.New("کلید عمومی از نوع RSA نیست")
	}
	// تلاش PKCS#1
	pub, err := x509.ParsePKCS1PublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse کلید عمومی: %w", err)
	}
	return pub, nil
}
