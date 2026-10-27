package customfields

import (
	"context"
	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDocumentValuePermissions(t *testing.T) {
	for _, tc := range []struct {
		doc, perm string
		write     bool
		status    int
	}{
		{"sale", "", false, 403}, {"sale", "store:purchase:read", false, 403},
		{"sale", "store:sale:read", false, 204}, {"sale_return", "store:sale:read", false, 204},
		{"purchase_return", "store:purchase:read", false, 204}, {"proforma", "store:proforma:read", false, 204},
		{"sale", "store:sale:read", true, 403}, {"sale", "store:print_template:manage", true, 403},
		{"sale", "store:sale:update", true, 204}, {"sale", "store:sale:create", true, 204},
		{"purchase_return", "store:sale:update", true, 403}, {"invalid", "store:sale:read", false, 400},
	} {
		t.Run(tc.doc+tc.perm, func(t *testing.T) {
			r := chi.NewRouter()
			r.With(requireDocumentPermission(tc.write)).Get("/{docType}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
			ctx := contextkey.WithPermissions(context.Background(), []string{tc.perm})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/"+tc.doc, nil).WithContext(ctx))
			if w.Code != tc.status {
				t.Fatalf("got %d, want %d", w.Code, tc.status)
			}
		})
	}
}
