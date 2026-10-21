package usecase_test

import (
	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"testing"
	"time"
)

func TestSubscriptionEndDateUsesEntireTehranDay(t *testing.T) {
	for _, input := range []string{"2026-10-21", "2028-02-29", "2026-12-31"} {
		got, err := usecase.SubscriptionEndDate(input)
		if err != nil {
			t.Fatal(err)
		}
		zone, _ := time.LoadLocation("Asia/Tehran")
		day, _ := time.ParseInLocation("2006-01-02", input, zone)
		if !got.Equal(day.AddDate(0, 0, 1)) || got.Add(-time.Nanosecond).In(zone).Format("2006-01-02") != input {
			t.Fatalf("invalid boundary %s: %v", input, got)
		}
	}
	for _, input := range []string{"", "2026-02-30", "2026-13-01", "2026-01-01T00:00:00Z", "0000-01-01"} {
		if _, err := usecase.SubscriptionEndDate(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}
