package official

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// Sign — بند ۶-۲-۲ و پیوست ۳-۱: امضای رشته‌ی نرمال‌شده (UTF-8) با کلید خصوصی RSA، SHA256withRSA (PKCS#1 v1.5)، خروجی Base64
func Sign(key crypto.Signer, text string) (string, error) {
	rk, ok := key.(*rsa.PrivateKey)
	if !ok {
		return "", errors.New("کلید خصوصی باید RSA باشد (بند ۵-۱: کلید RSA با طول ۲۰۴۸ بیت)")
	}
	sum := sha256.Sum256([]byte(text))
	sig, err := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

// ServerKey — کلید عمومی سازمان (خروجی GET_SERVER_INFORMATION: Base64 از DER/SPKI) و شناسه‌ی آن
type ServerKey struct {
	ID  string
	Key *rsa.PublicKey
}

func ParseServerKey(id, b64 string) (*ServerKey, error) {
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("کلید عمومی سازمان Base64 نیست: %w", err)
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("کلید عمومی سازمان خوانده نشد: %w", err)
	}
	rk, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("کلید عمومی سازمان RSA نیست")
	}
	return &ServerKey{ID: id, Key: rk}, nil
}

// Encrypted — فیلدهای رمزگذاری بسته (جدول ۶)
type Encrypted struct {
	Data         string // Base64 خروجی AES/GCM
	SymmetricKey string // Base64 کلید متقارن رمز شده با RSA-OAEP-SHA256 (کلید عمومی سازمان)
	IV           string // hex
}

// Encrypt — بند ۶-۳: کلید متقارن تصادفی ۲۵۶ بیتی و IV تصادفی ۱۲۸ بیتی؛ داده ابتدا بلاک‌به‌بلاک (۲۵۶ بیتی)
// با کلید XOR می‌شود (بلاک آخر با همان تعداد بیت از کلید)، سپس AES/GCM/NoPadding (برچسب ۱۲۸ بیتی، پیوست ۴-۱)؛
// کلید متقارن (به‌صورت رشته‌ی hex، ورودی متنی تابع رمزگذاری پیوست ۵-۱) با RSA-OAEP-SHA256 رمز می‌شود.
func Encrypt(plain []byte, server *ServerKey) (*Encrypted, error) {
	key, iv := make([]byte, 32), make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	return encryptWith(plain, key, iv, server)
}

func encryptWith(plain, key, iv []byte, server *ServerKey) (*Encrypted, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, iv, xorWithKey(plain, key), nil) // متن رمز + برچسب (مانند Cipher.doFinal جاوا)
	ek, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, server.Key, []byte(hex.EncodeToString(key)), nil)
	if err != nil {
		return nil, err
	}
	return &Encrypted{Data: base64.StdEncoding.EncodeToString(ct), SymmetricKey: base64.StdEncoding.EncodeToString(ek), IV: hex.EncodeToString(iv)}, nil
}

// xorWithKey — XOR بلاک‌به‌بلاک داده با کلید (کلید برای هر بلاک ۳۲ بایتی تکرار می‌شود)
func xorWithKey(data, key []byte) []byte {
	out := make([]byte, len(data))
	for i := range data {
		out[i] = data[i] ^ key[i%len(key)]
	}
	return out
}
