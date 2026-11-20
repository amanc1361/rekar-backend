package purchase

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"os"
	"testing"
)

// TEMP tables shadow the application tables; this test never changes tenant data.
func TestImportMappingPreservesExistingCodes(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB required")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE tax_official_units(code text,is_active bool);
 CREATE TEMP TABLE tax_official_items(code text,description text,vat_rate numeric,run_date int,expiration_date int,present_in_latest bool);
 CREATE TEMP TABLE tax_item_codes(tenant_id uuid,item_type text,item_id uuid,tax_item_code text,official_description text,official_vat_rate numeric,official_run_date int,verified_at timestamptz,verification_source text,PRIMARY KEY(tenant_id,item_type,item_id));
 CREATE TEMP TABLE tax_unit_codes(tenant_id uuid,unit_name text,unit_code text,PRIMARY KEY(tenant_id,unit_name));
 INSERT INTO tax_official_units VALUES ('1',true);
 INSERT INTO tax_official_items VALUES ('1234567890123','paper',10,14000101,NULL,true),('1234567890124','ink',10,14000101,NULL,true)`)
	if err != nil {
		t.Fatal(err)
	}
	tenant, item := uuid.New(), uuid.New()
	rows := []invoicing.ResolvedLine{{In: LineInput{LineType: LineGoods, VariantID: &item}, Unit: "عدد"}}
	write := func(code string) error {
		return saveImportMappings(ctx, tx, tenant, rows, []TaxMapping{{ItemCode: code, UnitCode: "1"}})
	}
	if err := write("1234567890123"); err != nil {
		t.Fatal(err)
	}
	if err := write("1234567890123"); err != nil {
		t.Fatal(err)
	}
	if err := write("1234567890124"); err == nil {
		t.Fatal("conflicting suggestion accepted")
	}
	var stored string
	if err := tx.QueryRow(ctx, "SELECT tax_item_code FROM tax_item_codes").Scan(&stored); err != nil || stored != "1234567890123" {
		t.Fatalf("stored %q: %v", stored, err)
	}
}
