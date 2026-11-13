package moadian

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func passMiddleware(next http.Handler) http.Handler { return next }

func TestOfficialCatalogImportIsNotRegisteredForTenantUsers(t *testing.T) {
	router := chi.NewRouter()
	NewHandler(nil, nil).RegisterRoutes(router, passMiddleware, passMiddleware)

	for _, path := range []string{"/tax/moadian/catalog/status", "/tax/moadian/catalog/import"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("tenant catalog management route %s must not exist; got status %d", path, res.Code)
		}
	}
}

func TestOfficialCatalogImportIsRegisteredInPlatformAdminNamespace(t *testing.T) {
	router := chi.NewRouter()
	NewHandler(nil, nil).RegisterPlatformRoutes(router)
	req := httptest.NewRequest(http.MethodPost, "/platform-admin/tax-catalog/import", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code == http.StatusNotFound {
		t.Fatal("platform-admin catalog import route was not registered")
	}
}
