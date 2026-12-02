package shop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestDesignPreviewPrivateDisabledShopAndPublication(t *testing.T) {
	f := growthSetup(t)
	other := growthSetup(t)
	f.exec(t, `UPDATE storefront_settings SET is_enabled=FALSE WHERE tenant_id=$1`, f.tenant)
	h := NewHandler(f.s)
	router := chi.NewRouter()
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer local-design-test" {
				http.Error(w, "unauthorized", 401)
				return
			}
			ctx := contextkey.WithTenantID(r.Context(), f.tenant)
			ctx = contextkey.WithUserID(ctx, f.user)
			ctx = contextkey.WithIsOwner(ctx, true)
			ctx = contextkey.WithActiveModules(ctx, []string{"SHOP"})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	h.RegisterRoutes(router, auth, func(next http.Handler) http.Handler { return next })
	pkg := validDesignPackage()
	body, _ := json.Marshal(map[string]any{"template": pkg})
	call := func(raw []byte, authenticated bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/shop/design-preview", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		if authenticated {
			req.Header.Set("Authorization", "Bearer local-design-test")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	if res := call(body, false); res.Code != 401 {
		t.Fatalf("anonymous preview: %d", res.Code)
	}
	res := call(body, true)
	if res.Code != 200 || !strings.Contains(res.Body.String(), f.product.String()) || strings.Contains(res.Body.String(), other.product.String()) {
		t.Fatalf("tenant preview: %d %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("private preview must not be cached")
	}
	var key string
	var enabled bool
	f.must(t, f.db.QueryRow(f.ctx, `SELECT template_key,is_enabled FROM storefront_settings WHERE tenant_id=$1`, f.tenant).Scan(&key, &enabled))
	if key != "classic" || enabled {
		t.Fatal("preview mutated publication")
	}
	body, _ = json.Marshal(map[string]any{"template": pkg, "product_id": other.product})
	if res := call(body, true); res.Code != 404 {
		t.Fatalf("foreign product accepted: %d %s", res.Code, res.Body.String())
	}
	raw, _ := json.Marshal(pkg)
	draft, err := f.s.ImportTemplate(f.ctx, f.tenant, f.user, raw)
	f.must(t, err)
	f.exec(t, `UPDATE storefront_settings SET is_enabled=TRUE WHERE tenant_id=$1`, f.tenant)
	info, err := f.s.Info(f.ctx, f.sub)
	f.must(t, err)
	if info.TemplateKey == pkg.Key {
		t.Fatal("draft leaked to public storefront")
	}
	_, err = f.s.ActivateTemplate(f.ctx, f.tenant, f.user, draft.ID)
	f.must(t, err)
	info, err = f.s.Info(f.ctx, f.sub)
	f.must(t, err)
	if info.Template == nil || info.Template.SchemaVersion != 2 || len(info.Template.Sections) != 4 {
		t.Fatal("v2 publication lost section identity")
	}
}
