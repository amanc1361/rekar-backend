package customfields

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

func TestCreateOnlyInitialValues(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var user, tenant, doc uuid.UUID
	if err = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES ('initial values',$1,$2) RETURNING id`, uuid.NewString(), user).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	defer func() {
		db.Exec(ctx, `DELETE FROM sale_invoices WHERE tenant_id=$1`, tenant)
		db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenant)
	}()
	if err = db.QueryRow(ctx, `INSERT INTO sale_invoices(tenant_id,created_by) VALUES($1,$2) RETURNING id`, tenant, user).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	field, err := svc.SaveDef(ctx, tenant, nil, DefInput{DocType: "sale", Label: "بارنامه", FieldType: "text"})
	if err != nil {
		t.Fatal(err)
	}
	vals := map[string]string{field.String(): "123"}
	if err = svc.SaveInitialValues(ctx, tenant, "sale", doc, uuid.New(), vals); err == nil {
		t.Fatal("another author initialized values")
	}
	if err = svc.SaveInitialValues(ctx, tenant, "sale", doc, user, vals); err != nil {
		t.Fatal(err)
	}
	if err = svc.SaveInitialValues(ctx, tenant, "sale", doc, user, vals); err != nil {
		t.Fatalf("identical retry failed: %v", err)
	}
	vals[field.String()] = "456"
	if err = svc.SaveInitialValues(ctx, tenant, "sale", doc, user, vals); err == nil {
		t.Fatal("create-only user overwrote existing values")
	}
	stored, err := svc.Values(ctx, tenant, "sale", doc)
	if err != nil || stored[field.String()] != "123" {
		t.Fatalf("values changed: %v %v", stored, err)
	}
	if err = svc.SaveValues(ctx, tenant, "sale", doc, vals); err != nil {
		t.Fatal(err)
	}
	stored, err = svc.Values(ctx, tenant, "sale", doc)
	if err != nil || stored[field.String()] != "456" {
		t.Fatalf("update failed: %v %v", stored, err)
	}
}
