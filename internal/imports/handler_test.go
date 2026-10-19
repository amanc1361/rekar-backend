package imports

import (
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProductOptionsPermissions(t *testing.T) {
	for _, tc := range []struct {
		name, form     string
		permissions    []string
		owner, allowed bool
	}{
		{name: "default", allowed: true},
		{name: "units", form: "create_units=true", allowed: true},
		{name: "create denied", form: "create_categories=true"},
		{name: "update denied", form: "update_categories=true"},
		{name: "create", form: "create_categories=true", permissions: []string{"inv:category:create"}, allowed: true},
		{name: "update", form: "update_categories=true", permissions: []string{"inv:product:update"}, allowed: true},
		{name: "both need both", form: "create_categories=true&update_categories=true", permissions: []string{"inv:category:create"}},
		{name: "both", form: "create_categories=true&update_categories=true", permissions: []string{"inv:category:create", "inv:product:update"}, allowed: true},
		{name: "owner", form: "create_categories=true&update_categories=true", owner: true, allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/", strings.NewReader(tc.form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			ctx := contextkey.WithPermissions(req.Context(), tc.permissions)
			ctx = contextkey.WithIsOwner(ctx, tc.owner)
			opt, err := productOptions(req.WithContext(ctx))
			if (err == nil) != tc.allowed {
				t.Fatalf("%+v %v", opt, err)
			}
			if opt.CreateCategories != strings.Contains(tc.form, "create_categories=true") || opt.UpdateCategories != strings.Contains(tc.form, "update_categories=true") || opt.CreateUnits != strings.Contains(tc.form, "create_units=true") {
				t.Fatalf("%+v", opt)
			}
		})
	}
}
