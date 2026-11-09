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
	"strings"
)

// ════════════════════════════════════════════════════════════════════
// Symmetric encryption برای credentials حساس (merchant_id، API keys)
// ════════════════════════════════════════════════════════════════════
//
// طرح:
//   - AES-256-GCM (authenticated encryption — integrity هم داریم)
//   - کلید از env var REKAR_ENCRYPTION_KEY خوانده می‌شود
//   - کلید با SHA-256 hash می‌شود تا اندازه‌ی 32 بایت داشته باشد
//   - خروجی تازه: v2:key-id:base64(nonce || ciphertext || tag)
//   - ciphertextهای قدیمی بدون prefix همچنان با کلید جاری/قبلی خوانده می‌شوند
//
// نکته‌ی production:
//   این یک baseline reasonable است. برای production-grade key management
//   باید از HSM/KMS (مثل AWS KMS، GCP KMS) استفاده شود. اینجا کلید در
//   env می‌ماند که حداقل از hardcoding بهتر است.
//
// ROTATION: کلید جاری شناسه دارد و کلیدهای قبلی از REKAR_ENCRYPTION_KEY_PREVIOUS
// خوانده می‌شوند؛ داده‌ها در نخستین ذخیره‌ی بعدی با کلید جاری بازرمزنگاری می‌شوند.

var (
	ErrNoEncryptionKey   = errors.New("REKAR_ENCRYPTION_KEY env not set")
	ErrInvalidCiphertext = errors.New("invalid ciphertext format")
)

// encryptionKey — کلید خام را به 32-byte AES key تبدیل می‌کند.
func encryptionKey(raw string) ([]byte, error) {
	if raw == "" {
		return nil, ErrNoEncryptionKey
	}
	// SHA-256 → 32 bytes (مناسب AES-256)
	h := sha256.Sum256([]byte(raw))
	return h[:], nil
}

func currentEncryptionKey() (string, []byte, error) {
	id := strings.TrimSpace(os.Getenv("REKAR_ENCRYPTION_KEY_ID"))
	if id == "" {
		id = "current"
	}
	if strings.ContainsAny(id, ":,=") {
		return "", nil, errors.New("invalid REKAR_ENCRYPTION_KEY_ID")
	}
	k, err := encryptionKey(os.Getenv("REKAR_ENCRYPTION_KEY"))
	return id, k, err
}

func previousEncryptionKeys() map[string][]byte {
	out := map[string][]byte{}
	for _, item := range strings.Split(os.Getenv("REKAR_ENCRYPTION_KEY_PREVIOUS"), ",") {
		id, secret, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok || id == "" || secret == "" {
			continue
		}
		if k, err := encryptionKey(secret); err == nil {
			out[id] = k
		}
	}
	return out
}

// Encrypt یک رشته‌ی plaintext را رمزنگاری می‌کند.
//
// خروجی: نسخه + شناسه کلید + base64(nonce || ciphertext || auth_tag)
func Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	id, key, err := currentEncryptionKey()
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
	return "v2:" + id + ":" + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt یک رشته‌ی رمزنگاری‌شده را decrypt می‌کند.
func Decrypt(ciphertextB64 string) (string, error) {
	if ciphertextB64 == "" {
		return "", nil
	}
	var candidates [][]byte
	encoded := ciphertextB64
	if strings.HasPrefix(ciphertextB64, "v2:") {
		parts := strings.SplitN(ciphertextB64, ":", 3)
		if len(parts) != 3 {
			return "", ErrInvalidCiphertext
		}
		id, current, err := currentEncryptionKey()
		if err != nil {
			return "", err
		}
		if parts[1] == id {
			candidates = append(candidates, current)
		} else if old, ok := previousEncryptionKeys()[parts[1]]; ok {
			candidates = append(candidates, old)
		} else {
			return "", fmt.Errorf("encryption key id %q is unavailable", parts[1])
		}
		encoded = parts[2]
	} else {
		// Legacy ciphertext has no key id. Try the current key and retained old keys.
		_, current, err := currentEncryptionKey()
		if err != nil {
			return "", err
		}
		candidates = append(candidates, current)
		for _, old := range previousEncryptionKeys() {
			candidates = append(candidates, old)
		}
	}

	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("base64 decode: %w", err)
	}

	var last error
	for _, key := range candidates {
		block, err := aes.NewCipher(key)
		if err != nil {
			last = err
			continue
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			last = err
			continue
		}
		if len(sealed) < gcm.NonceSize() {
			return "", ErrInvalidCiphertext
		}
		if plaintext, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil); err == nil {
			return string(plaintext), nil
		} else {
			last = err
		}
	}
	return "", fmt.Errorf("gcm open: %w", last)
}

// MaskCredential — برای نمایش به admin (مثلاً در پنل): فقط 4 کاراکتر آخر
// مثال:  "MERCHANT-1234567890" → "****7890"
func MaskCredential(s string) string {
	if len(s) <= 4 {
		return "****"
	}
	return "****" + s[len(s)-4:]
}
