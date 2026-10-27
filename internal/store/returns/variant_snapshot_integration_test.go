package returns_test

import (
	"encoding/json"
	"github.com/google/uuid"
	"testing"
)

func TestReturnVariantSnapshotCopiesOriginal(t *testing.T) {
	e := setup(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var product, attribute, value uuid.UUID
	must(e.db.QueryRow(e.ctx, `SELECT product_id FROM product_variants WHERE id=$1`, e.g1).Scan(&product))
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attributes(tenant_id,code,name) VALUES($1,'SIZE','سایز') RETURNING id`, e.tn).Scan(&attribute))
	must(e.db.QueryRow(e.ctx, `INSERT INTO product_attribute_values(attribute_id,code,value) VALUES($1,'XL','XL') RETURNING id`, attribute).Scan(&value))
	_, err := e.db.Exec(e.ctx, `INSERT INTO product_attribute_assignments(product_id,attribute_id,sequence) VALUES($1,$2,1)`, product, attribute)
	must(err)
	_, err = e.db.Exec(e.ctx, `INSERT INTO product_variant_attribute_values(variant_id,product_id,attribute_id,value_id) VALUES($1,$2,$3,$4)`, e.g1, product, attribute, value)
	must(err)
	buy := e.buy(goods(e.g1, e.w1, "10", "1000"))
	sell := e.sell(goods(e.g1, e.w1, "2", "1500"))
	_, err = e.db.Exec(e.ctx, `UPDATE product_attribute_values SET value='XXL' WHERE id=$1`, value)
	must(err)
	pr, err := e.pr.Create(e.ctx, e.tn, e.user, e.ret(e.pr, buy.ID, map[int][2]string{1: {"1", "1000"}}))
	must(err)
	sr, err := e.sr.Create(e.ctx, e.tn, e.user, e.ret(e.sr, sell.ID, map[int][2]string{1: {"1", "1500"}}))
	must(err)
	for _, raw := range []json.RawMessage{pr.Lines[0].VariantAttributes, sr.Lines[0].VariantAttributes} {
		var attrs []struct {
			Value string `json:"value"`
		}
		must(json.Unmarshal(raw, &attrs))
		if len(attrs) != 1 || attrs[0].Value != "XL" {
			t.Fatalf("return used current catalog instead of original snapshot: %s", raw)
		}
	}
}
