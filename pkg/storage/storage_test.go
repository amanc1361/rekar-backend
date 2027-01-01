package storage

import "testing"

func TestIsPrivateKey(t *testing.T) {
	for key, want := range map[string]bool{
		"backups/tenant-1/abc.zip":                    true,
		"rekar/backups/tenant-1/abc.zip":              true,
		"ticket-attachments/t/ticket/abc.pdf":         true,
		"rekar/ticket-attachments/t/ticket/abc.pdf":   true,
		"sales-attachments/t/doc/abc.png":             true,
		"fixed-assets/t/asset/abc.pdf":                true,
		"journal-attachments/t/entry/abc.pdf":         true,
		"sale-invoices/t/i/abc.pdf":                   true,
		"purchase-invoices/t/i/abc.pdf":               true,
		"proforma-invoices/t/i/abc.pdf":               true,
		"sale-returns/t/i/abc.pdf":                    true,
		"purchase-returns/t/i/abc.pdf":                true,
		"products/t/p/abc.jpg":                        false,
		"rekar/products/t/p/abc.jpg":                  false,
		"storefront/t/media/m/large.jpg":              false,
		"rekar/storefront/catalog/media/id/large.jpg": false,
		"products/t/p/backups.jpg":                    false,
		"products/../backups/t/abc.zip":               true,
		"/static/uploads/rekar/backups/t/abc.zip":     true,
		"/static/uploads/rekar/products/a.png":        false,
		"":                                            false,
	} {
		if got := IsPrivateKey(key); got != want {
			t.Errorf("IsPrivateKey(%q) = %v, want %v", key, got, want)
		}
	}
}
