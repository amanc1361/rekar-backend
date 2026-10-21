package sale_test

import (
	"github.com/saas-accounting/backend/internal/store/sale"
	"testing"
)

func TestSurfaceQuantityWithCount(t *testing.T) {
	for _, tt := range []struct{ length, width, count, want string }{
		{"1", "2", "5", "10"},
		{"1.25", "0.333", "5", "2.0813"},
		{"0.1", "0.2", "3", "0.06"},
	} {
		got := sale.SurfaceQuantity(dec(tt.length), dec(tt.width), dec(tt.count))
		if !got.Equal(dec(tt.want)) {
			t.Errorf("%+v: got %s", tt, got)
		}
	}
}
