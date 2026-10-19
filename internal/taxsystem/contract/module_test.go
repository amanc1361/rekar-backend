package contract

import (
	"context"
	"testing"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// ورود صورتحساب به صف مالیاتی فقط با ماژول «سامانه مالیاتی»؛ فراخوانی داخلی بدون فهرست ماژول‌ها: فعال
func TestModuleEnabled(t *testing.T) {
	bg := context.Background()
	if !ModuleEnabled(bg) {
		t.Fatal("بدون فهرست ماژول‌ها (فراخوانی داخلی) باید فعال فرض شود")
	}
	if ModuleEnabled(contextkey.WithActiveModules(bg, []string{"ACC", "SAL"})) {
		t.Fatal("شرکت بدون ماژول سامانه مالیاتی نباید در صف ثبت کند")
	}
	if ModuleEnabled(contextkey.WithActiveModules(bg, []string{})) {
		t.Fatal("فهرست خالی ماژول‌ها یعنی هیچ ماژولی فعال نیست")
	}
	if !ModuleEnabled(contextkey.WithActiveModules(bg, []string{"ACC", "SAL", "MOADIAN"})) {
		t.Fatal("شرکت دارای ماژول سامانه مالیاتی باید در صف ثبت کند")
	}
}
