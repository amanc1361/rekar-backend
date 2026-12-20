package usecase

import (
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/shopspring/decimal"
	"testing"
)

func TestOrderTransitions(t *testing.T) {
	tests := []struct {
		from, to domain.ProductionOrderStatus
		want     bool
	}{
		{domain.OrderStatusDraft, domain.OrderStatusApproved, true},
		{domain.OrderStatusDraft, domain.OrderStatusInProgress, false},
		{domain.OrderStatusApproved, domain.OrderStatusReleased, true},
		{domain.OrderStatusReleased, domain.OrderStatusInProgress, true},
		{domain.OrderStatusInProgress, domain.OrderStatusOnHold, true},
		{domain.OrderStatusOnHold, domain.OrderStatusInProgress, true},
		{domain.OrderStatusOnHold, domain.OrderStatusCompleted, false},
		{domain.OrderStatusCompleted, domain.OrderStatusClosed, true},
		{domain.OrderStatusCompleted, domain.OrderStatusCancelled, false},
		{domain.OrderStatusClosed, domain.OrderStatusInProgress, false},
		{domain.OrderStatusCancelled, domain.OrderStatusDraft, false},
	}
	for _, tt := range tests {
		if got := AllowedOrderTransition(tt.from, tt.to); got != tt.want {
			t.Errorf("%s -> %s: %v", tt.from, tt.to, got)
		}
	}
}
func TestRemainingCostAllocationAndWIP(t *testing.T) {
	d := decimal.RequireFromString
	c := orderCost{Material: d("100.01"), Labor: d("30.02"), Overhead: d("9.98")}
	first, _ := allocate(c, d("3"), d("1"))
	if !first.Equal(d("46.67")) {
		t.Fatal(first)
	}
	c.Allocated = first
	c.Received = d("1")
	second, _ := allocate(c, d("3"), d("1"))
	c.Allocated = c.Allocated.Add(second)
	c.Received = d("2")
	last, _ := allocate(c, d("3"), d("1"))
	if !first.Add(second).Add(last).Equal(c.Total()) {
		t.Fatal("allocation lost money")
	}
	if !WIP(c.Material, c.Labor, c.Overhead, c.Allocated.Add(last)).IsZero() {
		t.Fatal("WIP after final receipt")
	}
	if !WIP(d("100.01"), d("30.02"), d("9.98"), first).Equal(d("93.34")) {
		t.Fatal("partial WIP")
	}
}
