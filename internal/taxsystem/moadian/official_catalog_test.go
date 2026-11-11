package moadian

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestOfficialCatalogCSVStreamingParser(t *testing.T) {
	csv := "\ufeffID,DescriptionOfID,Vat,Taxable,RunDate,ExpirationDate,CreateDate,LastEditDate,Type,PricingDescription\n" +
		"2902437800063,پودر لباسشویی دستی سافتلن 500 g,10,مشمول,1403-01-01,,1404-06-05,1403-01-01,شناسه اختصاصی تولید داخل,\n" +
		"23300032442921,شناسه چهارده رقمی منتشرشده,0,معاف,1403-09-13,,1404-06-05,1403-09-13,شناسه اختصاصی خدمت,\n" +
		"2902437800063,پودر لباسشویی دستی سافتلن 500 g,9,مشمول,1402-02-20,1402-12-29,1404-06-05,1402-02-20,شناسه اختصاصی تولید داخل,\n"
	source := newCatalogCSVSource(strings.NewReader(csv))
	var rows [][]any
	for source.Next() {
		values, err := source.Values()
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, append([]any(nil), values...))
	}
	if err := source.Err(); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0][0] != "2902437800063" || rows[0][1] != 14030101 || rows[1][7] == nil {
		t.Fatalf("parsed rows=%#v", rows)
	}
	if len(source.rejections) != 1 || source.rejections[0].row != 3 || source.rejections[0].code != "23300032442921" {
		t.Fatalf("rejections=%#v", source.rejections)
	}
}

func TestOfficialCatalogNormalizesPersianSearchText(t *testing.T) {
	got := normalizeOfficialText("  پودرِ لباسشويي، دستي-۵۰۰ گرم  ")
	if got != "پودرِ لباسشویی دستی ۵۰۰ گرم" {
		t.Fatalf("normalized=%q", got)
	}
}

func TestOfficialCatalogSourceTimestampUsesTehranTime(t *testing.T) {
	got := sourceTimestamp("product_all_2026-11-10T19-33-17_part_1.csv")
	if got == nil || got.Format(time.RFC3339) != "2026-11-10T19:33:17+03:30" {
		t.Fatalf("timestamp=%v", got)
	}
}

func TestBulkItemMappingsRejectDuplicateAndNilIDsBeforeDatabase(t *testing.T) {
	q := NewQueue(nil, nil, nil)
	id := uuid.New()
	for name, ids := range map[string][]uuid.UUID{
		"duplicate": {id, id},
		"nil":       {uuid.Nil},
	} {
		t.Run(name, func(t *testing.T) {
			if err := q.SetLineCodesBulk(context.Background(), uuid.New(), "goods", ids, "2902437800063", "عدد", "1627"); err == nil {
				t.Fatal("invalid item IDs must be rejected")
			}
		})
	}
}
