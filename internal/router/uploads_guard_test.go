package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPrivateUploadsGuard(t *testing.T) {
	ok := privateUploadsGuard(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	for p, want := range map[string]int{
		"/static/uploads/rekar/sale-invoices/t/i/private.pdf":             404,
		"/static/uploads/purchase-invoices/t/i/private.png":               404,
		"/static/uploads/rekar/proforma-invoices/t/i/private.pdf":         404,
		"/static/uploads/rekar/purchase-returns/t/i/private.pdf":          404,
		"/static/uploads/rekar/sale-returns/t/i/private.pdf":              404,
		"/static/uploads/rekar/products/../sale-invoices/t/i/private.pdf": 404,
		"/static/uploads/rekar/products/a.png":                            200,
		"/static/uploads/rekar/journal-attachments/t/e/x.pdf":             404,
		"/static/uploads/journal-attachments/t/e/x.pdf":                   404,
		"/static/uploads/rekar/products/../journal-attachments/t/x.pdf":   404,
		"/static/uploads//journal-attachments//t/x.pdf":                   404,
	} {
		w := httptest.NewRecorder()
		ok(w, httptest.NewRequest("GET", p, nil))
		if w.Code != want {
			t.Errorf("%s: got %d want %d", p, w.Code, want)
		}
	}
}
