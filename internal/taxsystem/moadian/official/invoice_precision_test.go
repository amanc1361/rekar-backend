package official

import (
	"encoding/json"
	"github.com/shopspring/decimal"
	"testing"
)

func TestV79PrecisionAndTotals(t *testing.T) {
	d := decimal.RequireFromString
	for _, tc := range []struct{ name, quantity, fee, gross, discount, tax, rate, expectedQuantity, expectedFee, expectedGross, expectedDiscount, expectedNet, expectedTax string }{
		{"invoice27", "7.2853", "265603000", "1934997535.9", "0.9", "0", "0", "7.2853", "265603000", "1934997535", "0", "1934997535", "0"},
		{"truncate-not-round", "1.999999999", "10.999999999", "999", "0.99", "2.2", "10", "1.99999999", "10.99999999", "21", "0", "21", "2"},
		{"fallback-fee", "3", "0", "2", "0", "0", "0", "3", "0.66666666", "1", "0", "1", "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := InvoiceLine{Quantity: d(tc.quantity), UnitPrice: d(tc.fee), Gross: d(tc.gross), Discount: d(tc.discount), VATAmount: d(tc.tax), VATRate: d(tc.rate)}
			// Two rows also ensure header totals sum the truncated rows, rather than
			// truncating a sum of the unrounded source amounts.
			raw, err := BuildInvoiceV79(&InvoiceInput{Lines: []InvoiceLine{line, line}})
			if err != nil {
				t.Fatal(err)
			}
			var out struct {
				Header map[string]json.RawMessage
				Body   []map[string]json.RawMessage
			}
			if err = json.Unmarshal(raw, &out); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"am": tc.expectedQuantity, "fee": tc.expectedFee, "prdis": tc.expectedGross, "dis": tc.expectedDiscount, "adis": tc.expectedNet, "vam": tc.expectedTax, "tsstam": d(tc.expectedNet).Add(d(tc.expectedTax)).String()}
			for _, row := range out.Body {
				for k, v := range want {
					if string(row[k]) != v {
						t.Errorf("%s=%s want %s", k, row[k], v)
					}
				}
			}
			for h, b := range map[string]string{"tprdis": "prdis", "tdis": "dis", "tadis": "adis", "tvam": "vam", "tbill": "tsstam"} {
				expected := d(want[b]).Mul(decimal.NewFromInt(2)).String()
				if string(out.Header[h]) != expected {
					t.Errorf("%s=%s want %s", h, out.Header[h], expected)
				}
			}
			if !line.Quantity.Equal(d(tc.quantity)) || !line.Gross.Equal(d(tc.gross)) {
				t.Fatal("source amounts changed")
			}
		})
	}
}
