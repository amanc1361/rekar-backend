package domain

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestTenantQuoteCreditsOwnedPrerequisitesAndCoversEntirePurchase(t *testing.T) {
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	end := now.AddDate(0, 1, 0)
	threeDays := now.AddDate(0, 0, 3)
	tenDays := now.AddDate(0, 0, 10)
	modules := []*ModulePrice{
		{ModuleCode: "ACC", ModuleName: "Accounting", MonthlyPrice: decimal.NewFromInt(300000), IsCore: true, IsPurchasable: true},
		{ModuleCode: "INV", ModuleName: "Inventory", MonthlyPrice: decimal.NewFromInt(600000), IsPurchasable: true, Requires: []string{"ACC"}},
		{ModuleCode: "SAL", ModuleName: "Sales", MonthlyPrice: decimal.NewFromInt(900000), IsPurchasable: true, Requires: []string{"INV"}},
	}
	period := &BillingPeriod{Code: "monthly", Months: 1, PriceFactor: decimal.NewFromInt(1)}
	find := func(q Quote, code string) QuoteLine {
		t.Helper()
		for _, line := range q.Lines {
			if line.ModuleCode == code {
				return line
			}
		}
		t.Fatalf("missing %s", code)
		return QuoteLine{}
	}

	covered := BuildTenantQuote(QuoteRequest{ModuleCodes: []string{"INV"}}, modules, period, nil, map[string]*time.Time{"ACC": &end}, now)
	if got := find(covered, "ACC"); !got.Covered || !got.LineTotal.IsZero() || got.GrantUntil == nil || !got.GrantUntil.Equal(end) {
		t.Fatalf("fully owned prerequisite was charged: %+v", got)
	}
	if !covered.Total.Equal(decimal.NewFromInt(600000)) {
		t.Fatalf("total with owned prerequisite = %s", covered.Total)
	}

	partial := BuildTenantQuote(QuoteRequest{ModuleCodes: []string{"INV"}}, modules, period, nil, map[string]*time.Time{"ACC": &threeDays}, now)
	acc := find(partial, "ACC")
	if !acc.LineTotal.Equal(decimal.NewFromInt(270000)) || acc.GrantUntil == nil || !acc.GrantUntil.Equal(end) {
		t.Fatalf("three existing days not credited: %+v", acc)
	}
	if !partial.Total.Equal(decimal.NewFromInt(870000)) {
		t.Fatalf("partial quote total = %s", partial.Total)
	}

	chain := BuildTenantQuote(QuoteRequest{ModuleCodes: []string{"SAL"}}, modules, period, nil,
		map[string]*time.Time{"ACC": &threeDays, "INV": &tenDays}, now)
	if !find(chain, "ACC").LineTotal.Equal(decimal.NewFromInt(270000)) || !find(chain, "INV").LineTotal.Equal(decimal.NewFromInt(400000)) {
		t.Fatalf("transitive prerequisite coverage not credited: %+v", chain.Lines)
	}
	for _, line := range chain.Lines {
		if line.GrantUntil == nil || !line.GrantUntil.Equal(end) {
			t.Fatalf("dependency ends before purchased module: %+v", line)
		}
	}

	lifetime := BuildTenantQuote(QuoteRequest{ModuleCodes: []string{"INV"}}, modules, period, nil, map[string]*time.Time{"ACC": nil}, now)
	if got := find(lifetime, "ACC"); !got.Covered || !got.LineTotal.IsZero() {
		t.Fatalf("lifetime prerequisite was charged: %+v", got)
	}
}
