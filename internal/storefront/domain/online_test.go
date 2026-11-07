package domain

import "testing"

func TestNormalizeStorefrontTemplateKey(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"", "classic", true},
		{" Minimal ", "minimal", true},
		{"showcase", "showcase", true},
		{"../../custom", "../../custom", false},
	}
	for _, tt := range tests {
		got, ok := NormalizeStorefrontTemplateKey(tt.input)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("NormalizeStorefrontTemplateKey(%q) = %q, %v; want %q, %v", tt.input, got, ok, tt.want, tt.ok)
		}
	}
}

func TestNormalizeStorefrontNavigation(t *testing.T) {
	items, ok := NormalizeStorefrontNavigation([]StorefrontNavigationItem{
		{Label: " خانه ", URL: "/"},
		{Label: "پشتیبانی", URL: "https://support.example.com/help"},
	})
	if !ok || len(items) != 2 || items[0].Label != "خانه" {
		t.Fatalf("safe navigation rejected: %+v %v", items, ok)
	}
	for _, unsafe := range []string{"javascript:alert(1)", "//evil.example", "http://example.com"} {
		if _, ok := NormalizeStorefrontNavigation([]StorefrontNavigationItem{{Label: "bad", URL: unsafe}}); ok {
			t.Fatalf("unsafe navigation URL accepted: %s", unsafe)
		}
	}
}
