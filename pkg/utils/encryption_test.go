package utils

import (
	"strings"
	"testing"
)

func TestEncryptionVersionAndRotation(t *testing.T) {
	t.Setenv("REKAR_ENCRYPTION_KEY", "first-secret")
	t.Setenv("REKAR_ENCRYPTION_KEY_ID", "key-1")
	ciphertext, err := Encrypt("private material")
	if err != nil || !strings.HasPrefix(ciphertext, "v2:key-1:") {
		t.Fatalf("encrypt=%q err=%v", ciphertext, err)
	}
	if got, err := Decrypt(ciphertext); err != nil || got != "private material" {
		t.Fatalf("decrypt=%q err=%v", got, err)
	}

	t.Setenv("REKAR_ENCRYPTION_KEY", "second-secret")
	t.Setenv("REKAR_ENCRYPTION_KEY_ID", "key-2")
	t.Setenv("REKAR_ENCRYPTION_KEY_PREVIOUS", "key-1=first-secret")
	if got, err := Decrypt(ciphertext); err != nil || got != "private material" {
		t.Fatalf("rotated decrypt=%q err=%v", got, err)
	}
}
