package moadian

import (
	"strings"
	"testing"

	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/shopspring/decimal"
)

func TestVATAmountProblemRejectsRateAmountMismatch(t *testing.T) {
	line := contract.Line{Net: decimal.NewFromInt(2_376_000), VATRate: decimal.NewFromInt(10)}
	problem := vatAmountProblem(line)
	if !strings.Contains(problem, "237600") || !strings.Contains(problem, "مبلغ مالیات 0") {
		t.Fatalf("problem=%q", problem)
	}
	line.VATAmount = decimal.NewFromInt(237_600)
	if problem = vatAmountProblem(line); problem != "" {
		t.Fatalf("valid line rejected: %q", problem)
	}
}
