package repository

import "testing"

func TestMoadianPurgeUsesCurrentTables(t *testing.T) {
	got := map[string]bool{}
	for _, x := range domainTables["moadian"] {
		got[x.name] = true
	}
	for _, name := range []string{"tax_submissions", "tax_item_codes", "tax_unit_codes", "tax_moadian_settings", "tax_moadian_settings_audit"} {
		if !got[name] {
			t.Fatalf("missing %s from moadian purge", name)
		}
	}
	if got["moadian_submissions"] || got["moadian_config"] {
		t.Fatal("legacy moadian tables remain in purge")
	}
}
