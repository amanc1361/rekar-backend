// Package invtest — کمک‌آزمون مشترک انبار: ثبت رسید و حواله‌ی قطعی بدون
// وابستگی به قالب‌های حسابداری (آزمون‌هایی که موضوعشان حسابداری نیست).
package invtest

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/shopspring/decimal"
)

// NoopPoster — ثبت‌کننده‌ی بی‌اثر (فقط برای آزمون‌های غیرحسابداری)
type NoopPoster struct{}

func (NoopPoster) Post(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, *pc.Request) (*pc.Result, error) {
	return &pc.Result{VoucherID: uuid.New()}, nil
}
func (NoopPoster) Unpost(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, string, string, string, string) error {
	return nil
}
func (NoopPoster) Discard(context.Context, pgx.Tx, uuid.UUID, string, string, string) error {
	return nil
}

// Post — یک رسید (INV_R_OTHER) یا حواله (INV_I_CONSUMPTION) قطعی با یک ردیف
func Post(t *testing.T, db *pgxpool.Pool, tenantID, userID, warehouseID, variantID uuid.UUID, receipt bool, date time.Time, qty, unitCost int64) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	svc := transactions.NewService(db, NoopPoster{})
	code := "INV_I_CONSUMPTION"
	if receipt {
		code = "INV_R_OTHER"
	}
	typeID, err := svc.TypeID(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	var cc *uuid.UUID
	var ccID uuid.UUID
	if db.QueryRow(ctx, `SELECT id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'non_production' ORDER BY name LIMIT 1`, tenantID).Scan(&ccID) == nil {
		cc = &ccID
	}
	id, err := svc.CreateDraft(ctx, tenantID, userID, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: warehouseID, DocumentDate: date, CostCenterID: cc,
		Lines: []domain.TransactionLineInput{{VariantID: variantID, Quantity: decimal.NewFromInt(qty), UnitCost: decimal.NewFromInt(unitCost)}}})
	if err != nil {
		t.Fatalf("سند %s: %v", code, err)
	}
	if err := svc.FinalizeDraft(ctx, tenantID, userID, id); err != nil {
		t.Fatalf("قطعی‌سازی %s: %v", code, err)
	}
	return id
}
