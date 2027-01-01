package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestAllowedTypesPerEntityPermission(t *testing.T) {
	none := allowedTypes(context.Background())
	if len(none) != 0 {
		t.Fatalf("عضو بدون مجوز نباید هیچ نوعی ببیند: %v", none)
	}

	partyOnly := allowedTypes(contextkey.WithPermissions(context.Background(), []string{"store:party:read"}))
	if len(partyOnly) != 1 || !partyOnly["party"] {
		t.Fatalf("فقط طرف‌حساب باید مجاز باشد: %v", partyOnly)
	}

	accountant := allowedTypes(contextkey.WithPermissions(context.Background(),
		[]string{"acc:journal:read", "acc:account:read", "treasury:read"}))
	for _, typ := range []string{"journal", "account", "cheque_received", "cheque_issued"} {
		if !accountant[typ] {
			t.Errorf("حسابدار باید %s را ببیند", typ)
		}
	}
	for _, typ := range []string{"party", "sales_invoice", "purchase_invoice", "product"} {
		if accountant[typ] {
			t.Errorf("حسابدار بدون مجوز فروش نباید %s را ببیند", typ)
		}
	}

	owner := allowedTypes(contextkey.WithIsOwner(context.Background(), true))
	if len(owner) != len(entityPermissions) {
		t.Fatalf("مالک باید همه‌ی نوع‌ها را ببیند: %v", owner)
	}
}

func TestSearchWithoutAnyPermissionReturnsEmpty(t *testing.T) {
	// repo با db nil است: اگر handler برای عضو بدون مجوز به repo برسد panic می‌شود.
	h := NewHandler(NewRepository(nil))
	w := httptest.NewRecorder()
	h.Search(w, httptest.NewRequest(http.MethodGet, "/search?q=0912", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"hits":[]`) {
		t.Fatalf("انتظار 200 با hits خالی، گرفت: %d %s", w.Code, w.Body.String())
	}
}
