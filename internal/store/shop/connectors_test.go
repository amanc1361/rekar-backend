package shop

import "testing"

func TestNormalizeConnectorScopes(t *testing.T) {
	got, err := normalizeConnectorScopes([]string{"orders:read", "catalog:read", "catalog:read"})
	if err != nil || len(got) != 2 || got[0] != "catalog:read" || got[1] != "orders:read" {
		t.Fatalf("unexpected scopes: %v err=%v", got, err)
	}
	if _, err := normalizeConnectorScopes([]string{"accounting:write"}); err == nil {
		t.Fatal("unknown scope must be rejected")
	}
}

func TestNormalizeHTTPSOrigin(t *testing.T) {
	got, err := normalizeHTTPSOrigin(" https://Shop.Example.COM ")
	if err != nil || got != "https://shop.example.com" {
		t.Fatalf("origin=%q err=%v", got, err)
	}
	for _, invalid := range []string{"http://shop.example.com", "https://shop.example.com/path", "https://shop.example.com:8443"} {
		if _, err := normalizeHTTPSOrigin(invalid); err == nil {
			t.Fatalf("invalid origin accepted: %s", invalid)
		}
	}
}
