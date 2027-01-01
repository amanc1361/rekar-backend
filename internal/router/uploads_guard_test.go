package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		// فایل‌های خصوصی فاز ۱: بکاپ، پیوست تیکت، فروش قدیمی، دارایی ثابت
		"/static/uploads/backups/t/secret.zip":                    404,
		"/static/uploads/rekar/backups/t/secret.zip":              404,
		"/static/uploads/backups":                                 404,
		"/static/uploads/rekar/backups/t":                         404,
		"/static/uploads/ticket-attachments/t/ticket/x.pdf":       404,
		"/static/uploads/rekar/ticket-attachments/t/ticket/x.pdf": 404,
		"/static/uploads/sales-attachments/t/doc/x.png":           404,
		"/static/uploads/rekar/sales-attachments/t/doc/x.png":     404,
		"/static/uploads/fixed-assets/t/asset/x.pdf":              404,
		"/static/uploads/rekar/fixed-assets/t/asset/x.pdf":        404,
		"/static/uploads/rekar/products/../backups/t/secret.zip":  404,
		// عمومی‌ها نباید بشکنند
		"/static/uploads/products/t/p/a.jpg":                   200,
		"/static/uploads/storefront/t/media/m/large.jpg":       200,
		"/static/uploads/rekar/storefront/t/media/m/large.jpg": 200,
	} {
		w := httptest.NewRecorder()
		ok(w, httptest.NewRequest("GET", p, nil))
		if w.Code != want {
			t.Errorf("%s: got %d want %d", p, w.Code, want)
		}
	}
}

// فهرست پوشه در storage محلی نباید داده شود؛ فقط فایل معمولی سرو می‌شود.
func TestServeLocalUploadNoDirectoryListing(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"products/t", "backups/t"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "products/t/a.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "backups/t/secret.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := privateUploadsGuard(serveLocalUpload(root))
	for p, want := range map[string]int{
		"/static/uploads/products/t/a.png":     200,
		"/static/uploads/products/t":           404,
		"/static/uploads/products/t/":          404,
		"/static/uploads/products":             404,
		"/static/uploads/":                     404,
		"/static/uploads/backups/t":            404,
		"/static/uploads/backups/t/secret.zip": 404,
		"/static/uploads/products/missing.png": 404,
	} {
		req := httptest.NewRequest("GET", "/static/uploads/x", nil)
		req.URL.Path = p
		w := httptest.NewRecorder()
		h(w, req)
		if w.Code != want {
			t.Errorf("%s: got %d want %d", p, w.Code, want)
		}
		if want == 404 && w.Body.Len() > 0 && p != "/static/uploads/products/missing.png" {
			// بدنه‌ی ۴۰۴ نباید نام فایل‌های پوشه را لو بدهد
			if body := w.Body.String(); body != "404 page not found\n" {
				t.Errorf("%s: unexpected 404 body %q", p, body)
			}
		}
	}
	// traversal بیرون از ریشه
	req := httptest.NewRequest("GET", "/static/uploads/x", nil)
	req.URL.Path = "/static/uploads/products/../../etc/passwd"
	w := httptest.NewRecorder()
	h(w, req)
	if w.Code != 404 {
		t.Errorf("traversal: got %d want 404", w.Code)
	}
}
