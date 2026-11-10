package moadian

import "testing"

func TestNormalizeTaxDigits(t *testing.T) {
	for input, want := range map[string]string{
		" ۲۸۰۰۰۱۷۲۳۷۳۴۸ ": "2800017237348",
		"٢٨٠٠٠١٧٢٣٧٣٤٨":   "2800017237348",
		"۱۶۱۲":            "1612",
	} {
		if got := normalizeTaxDigits(input); got != want {
			t.Errorf("normalizeTaxDigits(%q)=%q want %q", input, got, want)
		}
	}
}
