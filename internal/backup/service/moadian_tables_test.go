package service

import "testing"

func TestMoadianBackupAndRestoreTablesStayCurrent(t *testing.T) {
	want := []string{"tax_moadian_settings", "tax_item_codes", "tax_unit_codes", "tax_submissions", "tax_submission_attempts", "tax_moadian_settings_audit"}
	backup, restore := map[string]bool{}, map[string]bool{}
	for _, x := range tenantTables() {
		backup[x] = true
	}
	for _, x := range restoreOrder() {
		restore[x] = true
	}
	for _, x := range want {
		if !backup[x] || !restore[x] {
			t.Fatalf("tax table %s backup=%v restore=%v", x, backup[x], restore[x])
		}
	}
	if backup["moadian_submissions"] || restore["moadian_submissions"] {
		t.Fatal("legacy moadian_submissions must not be backed up")
	}
}
