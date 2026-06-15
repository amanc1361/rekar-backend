package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
)

// ════════════════════════════════════════════════════════════════════
// Symmetric encryption برای credentials حساس (merchant_id، API keys)
// ════════════════════════════════════════════════════════════════════
//
// طرح:
//   - AES-256-GCM (authenticated encryption — integrity هم داریم)
//   - کلید از env var REKAR_ENCRYPTION_KEY خوانده می‌شود
//   - کلید با SHA-256 hash می‌شود تا اندازه‌ی 32 بایت داشته باشد
//   - خروجی: base64(nonce || ciphertext || tag)
//
// نکته‌ی production:
//   این یک baseline reasonable است. برای production-grade key management
//   باید از HSM/KMS (مثل AWS KMS، GCP KMS) استفاده شود. اینجا کلید در
//   env می‌ماند که حداقل از hardcoding بهتر است.
//
// ROTATION: اگر کلید تغییر کند، داده‌های موجود decrypt نمی‌شوند. باید
// یک migration نوشت که با کلید قدیمی decrypt کند و با کلید جدید
// دوباره encrypt کند.

var (
	ErrNoEncryptionKey = errors.New("REKAR_ENCRYPTION_KEY env not set")
	ErrInvalidCiphertext = errors.New("invalid ciphertext format")
)

// encryptionKey — کلید خام را به 32-byte AES key تبدیل می‌کند.
func encryptionKey() ([]byte, error) {
	raw := os.Getenv("REKAR_ENCRYPTION_KEY")
	if raw == "" {
		return nil, ErrNoEncryptionKey
	}
	// SHA-256 → 32 bytes (مناسب AES-256)
	h := sha256.Sum256([]byte(raw))
	return h[:], nil
}

// Encrypt یک رشته‌ی plaintext را رمزنگاری می‌کند.
//
// خروجی: base64-encoded string شامل nonce || ciphertext || auth_tag
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	key, err := encryptionKey()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes new: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm new: %w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("nonce: %w", err)
	}

	// gcm.Seal nonce را prepend می‌کند (با argument اول)
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt یک رشته‌ی رمزنگاری‌شده را decrypt می‌کند.
func Decrypt(ciphertextB64 string) (string, error) {
	if ciphertextB64 == "" {
		return "", nil
	}
	key, err := encryptionKey()
	if err != nil {
		return "", err
	}

	sealed, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return "", fmt.Errorf("base64 decode: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes new: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm new: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(sealed) < nonceSize {
		return "", ErrInvalidCiphertext
	}

	nonce, ciphertext := sealed[:nonceSize], sealed[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("gcm open: %w", err)
	}
	return string(plaintext), nil
}

// MaskCredential — برای نمایش به admin (مثلاً در پنل): فقط 4 کاراکتر آخر
// مثال:  "MERCHANT-1234567890" → "****7890"
func MaskCredential(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return "****" + s[len(s)-4:]
}
