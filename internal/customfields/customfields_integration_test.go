package customfields_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	cf "github.com/saas-accounting/backend/internal/customfields"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// جداسازی تعریف‌ها، ذخیره‌ی فقط فیلدهای تعریف‌شده (مقدار خالی حذف)، رد سند شرکت دیگر
func TestCustomFields(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	var tA, invID uuid.UUID
	if err := db.QueryRow(ctx, `SELECT tenant_id, id FROM sale_invoices LIMIT 1`).Scan(&tA, &invID); err != nil {
		t.Skip("بدون فاکتور فروش در پایگاه آزمون")
	}
	var tB uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM tenants WHERE id <> $1 LIMIT 1`, tA).Scan(&tB)
	svc := cf.NewService(db)
	label := "بارنامه-" + uuid.NewString()[:6]
	id, err := svc.SaveDef(ctx, tA, nil, cf.DefInput{DocType: "sale", Label: label, FieldType: "text"})
	if err != nil {
		t.Fatal(code(err))
	}
	defer db.Exec(ctx, `DELETE FROM custom_field_defs WHERE id = $1`, id)             //nolint:errcheck
	defer db.Exec(ctx, `DELETE FROM document_custom_values WHERE doc_id = $1`, invID) //nolint:errcheck
	if list, _ := svc.ListDefs(ctx, tB, "sale"); len(list) > 0 {
		for _, d := range list {
			if d.ID == id {
				t.Fatal("شرکت دیگر نباید تعریف را ببیند")
			}
		}
	}
	if err := svc.SaveValues(ctx, tA, "sale", invID, map[string]string{id.String(): " BL-1 ", uuid.NewString(): "نفوذ"}); err != nil {
		t.Fatal(code(err))
	}
	v, err := svc.Values(ctx, tA, "sale", invID)
	if err != nil || v[id.String()] != "BL-1" || len(v) != 1 {
		t.Fatalf("فقط فیلد تعریف‌شده و بدون فاصله: %v %s", v, code(err))
	}
	if err := svc.SaveValues(ctx, tA, "sale", invID, map[string]string{id.String(): "  "}); err != nil {
		t.Fatal(code(err))
	}
	if v, _ := svc.Values(ctx, tA, "sale", invID); len(v) != 0 {
		t.Fatalf("مقدار خالی حذف شود: %v", v)
	}
	if tB != uuid.Nil {
		if _, err := svc.Values(ctx, tB, "sale", invID); code(err) != "NOT_FOUND" {
			t.Fatalf("سند شرکت دیگر: %s", code(err))
		}
	}
	if _, err := svc.SaveDef(ctx, tA, nil, cf.DefInput{DocType: "x", Label: "n"}); code(err) != "INVALID_DOC_TYPE" {
		t.Fatalf("نوع سند نامعتبر: %s", code(err))
	}
}
