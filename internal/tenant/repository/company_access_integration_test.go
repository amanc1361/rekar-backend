package repository

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCompanyAccessIsLimitedToExplicitlySelectedOwnedTenants(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB is not configured")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	newUser := func() uuid.UUID {
		var id uuid.UUID
		if err := db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,'test','x') RETURNING id`, "09"+uuid.NewString()[:9]).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	owner, member, outsider := newUser(), newUser(), newUser()
	newTenant := func(ownerID uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('test',$1,$2) RETURNING id`, "ca"+uuid.NewString()[:8], ownerID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		_, _ = db.Exec(ctx, `INSERT INTO tenant_users(tenant_id,user_id,is_owner) VALUES($1,$2,true)`, id, ownerID)
		return id
	}
	first, second, foreign := newTenant(owner), newTenant(owner), newTenant(outsider)
	var memberID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO tenant_users(tenant_id,user_id,is_owner) VALUES($1,$2,false) RETURNING id`, first, member).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=ANY($1)`, []uuid.UUID{owner, member, outsider})
	})
	repo := NewCompanyAccessRepository(db)
	items, err := repo.Update(ctx, owner, first, memberID, []uuid.UUID{second})
	if err != nil {
		t.Fatal(err)
	}
	selected := map[uuid.UUID]bool{}
	for _, item := range items {
		selected[item.TenantID] = item.Selected
	}
	if selected[first] || !selected[second] {
		t.Fatalf("unexpected membership selection: %#v", selected)
	}
	if _, err := repo.Update(ctx, owner, first, memberID, []uuid.UUID{foreign}); err == nil {
		t.Fatal("foreign tenant must be rejected")
	}
}
