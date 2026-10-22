package treasury

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestShiftVoucherRequiresPOSModuleAndPermission(t *testing.T) {
	for _, modules := range [][]string{nil, {"STOREFRONT"}} {
		r := httptest.NewRequest(http.MethodPost, "/treasury/receipts", strings.NewReader(`{"register_shift_id":"`+uuid.NewString()+`"}`))
		ctx := contextkey.WithActiveModules(r.Context(), modules)
		ctx = contextkey.WithPermissions(ctx, []string{"treasury:receipt:create"})
		w := httptest.NewRecorder()
		// No service is supplied: a denied request must never reach the financial write.
		(&Handler{}).createVoucher(Receipt)(w, r.WithContext(ctx))
		if w.Code != http.StatusForbidden {
			t.Fatalf("modules=%v status=%d body=%s", modules, w.Code, w.Body.String())
		}
	}
}
func TestShiftManagementAuthorizationCannotBeSuppliedByJSON(t *testing.T) {
	var input VoucherInput
	if err := json.Unmarshal([]byte(`{"ManageShift":true,"manage_shift":true}`), &input); err != nil {
		t.Fatal(err)
	}
	if input.ManageShift {
		t.Fatal("client supplied shift management authorization")
	}
}
