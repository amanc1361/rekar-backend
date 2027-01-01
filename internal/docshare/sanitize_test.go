package docshare

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestSanitizePublicDocStripsInternalFields(t *testing.T) {
	doc := map[string]any{
		"id": "x", "invoice_number": 42, "party_name": "مشتری",
		"final_amount": "1000", "cost_total": "600",
		"fiscal_year_id": "fy", "default_warehouse_id": "w",
		"send_to_taxpayer_system": true, "tax_status": "sent",
		"attachment_name": "secret.pdf",
		"voucher":         map[string]any{"id": "v", "document_number": 7},
		"issues":          []any{map[string]any{"number": 1, "cost": "600"}},
		"lines": []any{map[string]any{
			"line_no": 1, "item_name": "کالا", "quantity": "2",
			"unit_price": "500", "net_amount": "1000",
			"warehouse_id": "w", "warehouse_name": "انبار مرکزی",
			"variant_id": "var", "allocated_charges": "50",
			"employee_share": map[string]any{
				"performed_by_name": "کارمند", "employee_share_percent": "10",
				"employee_share_amount": "100",
			},
			"variant_attributes": []any{map[string]any{
				"name": "رنگ", "value": "قرمز", "cost_price": "300",
			}},
		}},
		"charges": []any{map[string]any{
			"kind": "addition", "description": "حمل", "amount": "50",
			"internal_note": "یادداشت داخلی",
		}},
	}
	out := sanitizePublicDoc(doc)
	b, _ := json.Marshal(out)
	for _, banned := range []string{
		"cost", "employee_share", "performed_by", "warehouse",
		"voucher", "issues", "fiscal_year", "tax_status",
		"attachment", "allocated_charges", "internal_note", "variant_id",
	} {
		if strings.Contains(string(b), banned) {
			t.Errorf("public doc leaks %q: %s", banned, b)
		}
	}
	for _, want := range []string{"invoice_number", "party_name", "final_amount", "item_name", "unit_price", "charges"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("public doc missing %q: %s", want, b)
		}
	}
}

func TestSanitizePublicDocFailClosed(t *testing.T) {
	if out := sanitizePublicDoc(make(chan int)); len(out) != 0 {
		t.Fatalf("unmarshalable doc must yield empty public doc, got %v", out)
	}
}

func reqWith(perms []string, owner bool, user uuid.UUID) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/document-shares", nil)
	ctx := contextkey.WithPermissions(r.Context(), perms)
	ctx = contextkey.WithIsOwner(ctx, owner)
	ctx = contextkey.WithUserID(ctx, user)
	return r.WithContext(ctx)
}

func TestDocSharePermissions(t *testing.T) {
	user, other := uuid.New(), uuid.New()
	// خواندن برای دیدن لینک کافی است، برای ساخت نه
	if err := canRead(reqWith([]string{"store:sale:read"}, false, user), "sale"); err != nil {
		t.Fatalf("read perm should see link: %v", err)
	}
	if err := canManage(reqWith([]string{"store:sale:read"}, false, user), "sale", nil); err == nil {
		t.Fatal("read-only user must not create a public link")
	}
	if err := canManage(reqWith([]string{"store:sale:update"}, false, user), "sale", nil); err != nil {
		t.Fatalf("update perm should create link: %v", err)
	}
	if err := canManage(reqWith(nil, true, user), "purchase", nil); err != nil {
		t.Fatalf("owner should manage any link: %v", err)
	}
	// ابطال: سازنده می‌تواند لینک خودش را باطل کند، عضو دیگر نه
	if err := canManage(reqWith(nil, false, user), "sale", &user); err != nil {
		t.Fatalf("creator should revoke own link: %v", err)
	}
	if err := canManage(reqWith([]string{"store:sale:read"}, false, other), "sale", &user); err == nil {
		t.Fatal("another read-only member must not revoke someone else's link")
	}
	if err := canManage(reqWith(nil, false, user), "bogus", nil); err == nil {
		t.Fatal("invalid doc type must be rejected")
	}
}
