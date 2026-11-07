package shop

import "testing"

func TestNormalizeCustomHostname(t *testing.T) {
	tests := []struct {
		input, want string
		ok          bool
	}{
		{" Shop.Example.COM. ", "shop.example.com", true},
		{"example.ir", "example.ir", true},
		{"https://example.com", "", false},
		{"127.0.0.1", "", false},
		{"bad_domain.com", "", false},
		{"tenant.rekar.shop", "tenant.rekar.shop", true},
	}
	for _, tt := range tests {
		got, err := normalizeCustomHostname(tt.input)
		if (err == nil) != tt.ok || got != tt.want {
			t.Fatalf("normalizeCustomHostname(%q) = %q, %v", tt.input, got, err)
		}
	}
}

func TestNormalizeRoutingSettings(t *testing.T) {
	got, err := normalizeRoutingSettings(DomainRoutingSettings{PlatformHosts: []string{"App.Example.com", "app.example.com"}, StorefrontBaseDomain: "shops.example.com", CNAMETarget: "edge.example.com"})
	if err != nil || len(got.PlatformHosts) != 1 || got.PlatformHosts[0] != "app.example.com" {
		t.Fatalf("unexpected settings: %+v err=%v", got, err)
	}
}

func TestVerificationRecord(t *testing.T) {
	name, value := verificationRecord("shop.example.com", "abc")
	if name != "_rekar-verification.shop.example.com" || value != "rekar-verification=abc" {
		t.Fatalf("unexpected TXT record: %s %s", name, value)
	}
}
