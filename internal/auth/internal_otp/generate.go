package internal_otp

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
)

// Generate6Digit کد ۶ رقمی تصادفی امن می‌سازد
// محدوده: 100000 تا 999999 (همیشه ۶ رقم)
func Generate6Digit() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", fmt.Errorf("generate otp: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}

// GenerateSecureToken رشته تصادفی URL-safe برای reset token
// 32 byte = 256 bit آنتروپی، base64 url-safe
func GenerateSecureToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(b), nil
}
