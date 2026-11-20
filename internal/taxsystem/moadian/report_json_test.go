package moadian

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
)

func TestSummaryIncludesEachMetric(t *testing.T) {
	data, err := json.Marshal(MoadianReport{
		Total: 12, NeedsAction: 2, PendingOver24Hours: 0,
		Amount: decimal.NewFromInt(350), TaxAmount: decimal.NewFromInt(35),
	})
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(data, &values); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"total": "12", "needs_action": "2", "pending_over_24_hours": "0",
		"amount": `"350"`, "tax_amount": `"35"`,
	} {
		if got := string(values[key]); got != want {
			t.Errorf("%s = %s, want %s", key, got, want)
		}
	}
}
