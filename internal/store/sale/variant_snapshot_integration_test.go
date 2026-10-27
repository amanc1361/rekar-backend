package sale_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/printtemplate"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/store/proforma"
)

func TestVariantAttributesSurviveCatalogEdits(t *testing.T) {
	e := setup(t)
	var product, attribute, value uuid.UUID
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.db.QueryRow(e.ctx, `SELECT product_id FROM product_variants WHERE id=$1`, e.g1).Scan(&product))
	_, err := e.db.Exec(e.ctx, `UPDATE products SET structure_type='variable' WHERE id=$1`, product)
	must(err)
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attributes(tenant_id,code,name) VALUES($1,'COLOR','رنگ') RETURNING id`, e.tn).Scan(&attribute))
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attribute_values(attribute_id,code,value) VALUES($1,'BLUE','آبی') RETURNING id`, attribute).Scan(&value))
	_, err = e.db.Exec(e.ctx, `INSERT INTO product_attribute_assignments(product_id,attribute_id,sequence) VALUES($1,$2,1)`, product, attribute)
	must(err)
	_, err = e.db.Exec(e.ctx, `INSERT INTO product_variant_attribute_values(variant_id,product_id,attribute_id,value_id) VALUES($1,$2,$3,$4)`, e.g1, product, attribute, value)
	must(err)
	e.buy(e.g1, e.w1, "10", "1000")
	inv, err := e.s.Create(e.ctx, e.tn, e.user, e.input(false, e.goods(e.g1, e.w1, "1", "2000"), e.service("1", "100")))
	must(err)
	var saved []struct {
		AttributeID uuid.UUID `json:"attribute_id"`
		Name        string    `json:"attribute_name"`
		Value       string    `json:"value"`
	}
	must(json.Unmarshal(inv.Lines[0].VariantAttributes, &saved))
	if len(saved) != 1 || saved[0].AttributeID != attribute || saved[0].Name != "رنگ" || saved[0].Value != "آبی" {
		t.Fatalf("sale snapshot: %s", inv.Lines[0].VariantAttributes)
	}
	if string(inv.Lines[1].VariantAttributes) != "[]" {
		t.Fatalf("service snapshot: %s", inv.Lines[1].VariantAttributes)
	}
	pf, err := proforma.NewManager(e.db, nil).Create(e.ctx, e.tn, e.user, &proforma.Input{InvoiceDate: "2026-07-01", ValidUntil: "2026-07-30", PartyID: e.party, SettlementType: invoicing.SettleCredit, Lines: []invoicing.LineInput{{LineType: invoicing.LineGoods, VariantID: &e.g1, Quantity: dec("1"), UnitPrice: dec("2000")}}})
	must(err)
	if string(pf.Lines[0].VariantAttributes) != string(inv.Lines[0].VariantAttributes) {
		t.Fatal("proforma snapshot differs")
	}
	// Choices are tenant-bound and require no inventory-management access.
	choices, err := printtemplate.NewService(e.db).VariantAttributes(e.ctx, e.tn)
	must(err)
	if len(choices) != 1 || choices[0].ID != attribute || len(choices[0].SampleValues) != 1 || choices[0].SampleValues[0] != "آبی" {
		t.Fatalf("choices: %+v", choices)
	}
	foreign, err := printtemplate.NewService(e.db).VariantAttributes(e.ctx, uuid.New())
	must(err)
	if len(foreign) != 0 {
		t.Fatal("another tenant's choices leaked")
	}
	_, err = e.db.Exec(e.ctx, `UPDATE product_attributes SET name='نام تازه' WHERE id=$1`, attribute)
	must(err)
	_, err = e.db.Exec(e.ctx, `UPDATE product_attribute_values SET value='سرمه‌ای' WHERE id=$1`, value)
	must(err)
	read, err := e.s.Get(e.ctx, e.tn, inv.ID)
	must(err)
	if string(read.Lines[0].VariantAttributes) != string(inv.Lines[0].VariantAttributes) {
		t.Fatal("historical sale snapshot changed")
	}
	var purchaseSnapshot string
	must(e.db.QueryRow(e.ctx, `SELECT l.variant_attributes::text FROM purchase_invoice_lines l JOIN purchase_invoices i ON i.id=l.invoice_id WHERE i.tenant_id=$1 AND l.variant_id=$2 LIMIT 1`, e.tn, e.g1).Scan(&purchaseSnapshot))
	if purchaseSnapshot != string(inv.Lines[0].VariantAttributes) {
		t.Fatal("purchase snapshot differs")
	}
}
