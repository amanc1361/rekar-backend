package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// BuildTenantQuote prices only the time that is not already covered. Explicit
// selections renew for a full period; automatic prerequisites are extended only
// through the latest dependent expiry, including transitive dependencies.
func BuildTenantQuote(req QuoteRequest, catalog []*ModulePrice, period *BillingPeriod, settings *BillingSettings, coverage map[string]*time.Time, now time.Time) Quote {
	q := BuildQuote(req, catalog, period, settings)
	if period == nil || len(req.ModuleCodes) == 0 {
		return q
	}
	byCode := make(map[string]*ModulePrice, len(catalog))
	for _, module := range catalog {
		byCode[module.ModuleCode] = module
	}
	selected := make(map[string]bool, len(req.ModuleCodes))
	targets := make(map[string]time.Time)
	var latest time.Time
	for _, code := range req.ModuleCodes {
		selected[code] = true
		base := now
		if expiry, owned := coverage[code]; owned {
			if expiry == nil { // lifetime entitlement
				continue
			}
			if expiry.After(base) {
				base = *expiry
			}
		}
		end := base.AddDate(0, period.Months, 0)
		targets[code] = end
		if end.After(latest) {
			latest = end
		}
	}
	// Core modules are required for the selected purchase too, but existing
	// coverage is credited before adding any price to their quote lines.
	for _, module := range catalog {
		if module.IsCore && !selected[module.ModuleCode] && latest.After(targets[module.ModuleCode]) {
			targets[module.ModuleCode] = latest
		}
	}
	// Propagate the longest required expiry backwards through every dependency.
	for i := 0; i <= len(catalog); i++ {
		changed := false
		for code, end := range targets {
			module := byCode[code]
			if module == nil {
				continue
			}
			for _, required := range module.Requires {
				if end.After(targets[required]) {
					targets[required] = end
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	periodDuration := now.AddDate(0, period.Months, 0).Sub(now)
	q.Subtotal = decimal.Zero
	for i := range q.Lines {
		line := &q.Lines[i]
		end, needed := targets[line.ModuleCode]
		existing, owned := coverage[line.ModuleCode]
		if owned {
			line.ExistingUntil = existing
		}
		if !needed {
			line.Covered = true
			line.LineTotal = decimal.Zero
			continue
		}
		line.GrantUntil = &end
		if (owned && existing == nil) || (line.AutoAdded && owned && !existing.Before(end)) {
			line.Covered = true
			line.LineTotal = decimal.Zero
			continue
		}
		if line.AutoAdded {
			start := now
			if owned && existing.After(start) {
				start = *existing
			}
			gap := end.Sub(start)
			if gap <= 0 {
				line.Covered = true
				line.GrantUntil = nil
				line.LineTotal = decimal.Zero
			} else {
				line.LineTotal = line.LineTotal.Mul(decimal.NewFromInt(int64(gap))).Div(decimal.NewFromInt(int64(periodDuration))).Round(0)
			}
		}
		q.Subtotal = q.Subtotal.Add(line.LineTotal)
	}
	q.VATAmount = decimal.Zero
	q.Total = q.Subtotal
	if settings != nil && settings.VATEnabled && settings.VATRatePercent.IsPositive() {
		q.VATAmount = q.Subtotal.Mul(settings.VATRatePercent).Div(decimal.NewFromInt(100)).Round(0)
		q.Total = q.Subtotal.Add(q.VATAmount)
	}
	q.MonthlyEquivalent = q.Total.Div(decimal.NewFromInt(int64(period.Months))).Round(0)
	return q
}
