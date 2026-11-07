package provider

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestToRialPreservesRekarIRRContract(t *testing.T) {
	t.Parallel()

	if got := toRial(decimal.NewFromInt(125_000)); got != 125_000 {
		t.Fatalf("toRial() = %d, want 125000 IRR", got)
	}
}
