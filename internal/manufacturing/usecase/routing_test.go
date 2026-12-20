package usecase

import (
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/shopspring/decimal"
	"testing"
)

func TestRoutingDependencyGraph(t *testing.T) {
	cases := []struct {
		name  string
		steps []domain.RoutingStep
		valid bool
	}{
		{"parallel", []domain.RoutingStep{{Key: "a", Name: "آماده‌سازی"}, {Key: "b", Name: "برش"}, {Key: "c", Name: "مونتاژ", DependsOn: []string{"a", "b"}}}, true},
		{"cycle", []domain.RoutingStep{{Key: "a", Name: "الف", DependsOn: []string{"b"}}, {Key: "b", Name: "ب", DependsOn: []string{"a"}}}, false},
		{"missing", []domain.RoutingStep{{Key: "a", Name: "الف", DependsOn: []string{"none"}}}, false},
		{"duplicate", []domain.RoutingStep{{Key: "a", Name: "الف"}, {Key: "a", Name: "ب"}}, false},
		{"negative", []domain.RoutingStep{{Key: "a", Name: "الف", StandardMinutes: decimal.NewFromInt(-1)}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateRoutingSteps(c.steps)
			if (err == nil) != c.valid {
				t.Fatal(err)
			}
		})
	}
}
