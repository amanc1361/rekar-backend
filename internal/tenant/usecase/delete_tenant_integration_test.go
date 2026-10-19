package usecase

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/dataerase"
	"github.com/saas-accounting/backend/internal/tenant/repository"
)

func TestDeleteTenant(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	code := func(err error) string {
		if ae, ok := err.(*apperror.AppError); ok {
			return ae.Code
		}
		return ""
	}
	newUser := func() (id uuid.UUID) {
		_ = db.QueryRow(ctx, `INSERT INTO users (phone, full_name, password_hash) VALUES ($1, 'x', 'x') RETURNING id`, "09"+uuid.NewString()[:9]).Scan(&id)
		return
	}
	owner, staff := newUser(), newUser()
	var tn uuid.UUID
	_ = db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('شرکت حذفی', $1, $2) RETURNING id`, "del"+uuid.NewString()[:6], owner).Scan(&tn)
	_, _ = db.Exec(ctx, `INSERT INTO tenant_users (tenant_id, user_id, is_owner) VALUES ($1, $2, TRUE), ($1, $3, FALSE)`, tn, owner, staff)
	_, _ = db.Exec(ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20')`, tn)
	var accounts int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM ledger_accounts WHERE tenant_id = $1`, tn).Scan(&accounts)
	if accounts == 0 {
		t.Fatal("کدینگ شرکت باید ساخته شده باشد")
	}
	uc := NewDeleteTenantUseCase(db, repository.NewTenantRepo(db), repository.NewMemberRepo(db))

	if err := uc.Execute(ctx, staff, tn, "شرکت حذفی"); code(err) != "FORBIDDEN" {
		t.Errorf("غیرمالک نباید بتواند حذف کند: %v", err)
	}
	if err := uc.Execute(ctx, owner, tn, "شرکت دیگر"); code(err) != "CONFIRM_NAME_MISMATCH" {
		t.Errorf("نام اشتباه باید رد شود: %v", err)
	}
	if err := uc.Execute(ctx, owner, tn, " شرکت حذفی "); err != nil {
		t.Fatalf("حذف مالک: %v", err)
	}
	if left, _ := dataerase.Remaining(ctx, db, "tenant_id", tn); len(left) > 0 {
		t.Errorf("داده‌ی شرکت باقی ماند: %v", left)
	}
	var tenantsLeft, usersLeft int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM tenants WHERE id = $1`, tn).Scan(&tenantsLeft)
	_ = db.QueryRow(ctx, `SELECT count(*) FROM users WHERE id IN ($1, $2)`, owner, staff).Scan(&usersLeft)
	if tenantsLeft != 0 || usersLeft != 2 {
		t.Errorf("شرکت باید حذف و کاربران (حساب شخصی‌شان) بمانند: شرکت=%d کاربر=%d", tenantsLeft, usersLeft)
	}
}
