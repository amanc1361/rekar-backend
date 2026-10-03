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
	"testing"
)

// رفت‌وبرگشت کامل: رمزگشایی با کلید خصوصی متناظر، به‌ترتیب عکس گام‌های بند ۶-۳
func TestEncryptRoundTrip(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 4096) // کلید سازمان ۴۰۹۶ بیتی
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	server, err := ParseServerKey("kid-1", base64.StdEncoding.EncodeToString(der))
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte(`{"header":{"taxid":"X","inno":"0000000001"},"body":[{"sstt":"پاستیل میوه ای شیبابا","am":1}]}` + string(make([]byte, 70)))
	enc, err := Encrypt(plain, server)
	if err != nil {
		t.Fatal(err)
	}
	ek, _ := base64.StdEncoding.DecodeString(enc.SymmetricKey)
	keyHex, err := rsa.DecryptOAEP(sha256.New(), nil, priv, ek, nil)
	if err != nil {
		t.Fatal("RSA-OAEP-SHA256:", err)
	}
	key, _ := hex.DecodeString(string(keyHex))
	iv, _ := hex.DecodeString(enc.IV)
	if len(key) != 32 || len(iv) != 16 {
		t.Fatalf("طول کلید/IV: %d/%d", len(key), len(iv))
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCMWithNonceSize(block, 16)
	ct, _ := base64.StdEncoding.DecodeString(enc.Data)
	xored, err := gcm.Open(nil, iv, ct, nil)
	if err != nil {
		t.Fatal("AES/GCM:", err)
	}
	if string(xorWithKey(xored, key)) != string(plain) {
		t.Fatal("داده‌ی رمزگشایی‌شده با اصل یکی نیست")
	}
}

func TestSignVerify(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	sig, err := Sign(priv, "v1#v4#v5#v2")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(sig)
	sum := sha256.Sum256([]byte("v1#v4#v5#v2"))
	if err := rsa.VerifyPKCS1v15(&priv.PublicKey, crypto.SHA256, sum[:], raw); err != nil {
		t.Fatal("امضای SHA256withRSA معتبر نیست:", err)
	}
}
