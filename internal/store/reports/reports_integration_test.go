package reports_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/store/reports"
)

// کوئری‌ها روی schema واقعی اجرا شوند (داده‌ی خالی)
func TestReportsRun(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	s, ctx, tn := reports.New(db), context.Background(), uuid.New()
	for _, k := range []reports.Kind{reports.Sale, reports.Purchase} {
		for _, r := range []string{"by-item", "by-party", "by-day"} {
			if _, err := s.Report(ctx, tn, k, r, "2026-03-21", "2026-12-30"); err != nil {
				t.Errorf("%s/%s: %v", k, r, err)
			}
		}
	}
	if _, err := s.Dashboard(ctx, tn, "2026-10-03", "2026-09-23", []reports.Kind{reports.Sale, reports.Purchase}); err != nil {
		t.Errorf("پیشخوان: %v", err)
	}
}
