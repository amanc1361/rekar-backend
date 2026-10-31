package party

import (
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"testing"
)

func TestImportGeography(t *testing.T) {
	catalog := &importGeoCatalog{
		countries: []importGeoPlace{{id: 1, name: "ایران", iso: "IR"}, {id: 2, name: "ترکیه", iso: "TR"}},
		provinces: []importGeoPlace{{id: 10, parent: 1, name: "تهران"}, {id: 20, parent: 1, name: "آذربایجان شرقی"}, {id: 30, parent: 2, name: "استان خارجی"}},
		cities:    []importGeoPlace{{id: 100, parent: 10, name: "تهران"}, {id: 200, parent: 20, name: "تبریز"}, {id: 101, parent: 10, name: "مشترک"}, {id: 201, parent: 20, name: "مشترک"}, {id: 300, parent: 30, name: "شهر خارجی"}},
	}
	tests := []struct {
		name, country, province, city string
		wantCountry                   int16
		wantProvince, wantCity        int32
		errField                      string
	}{
		{name: "default Iran", wantCountry: 1},
		{name: "ISO country", country: "ir", province: "تهران", city: "تهران", wantCountry: 1, wantProvince: 10, wantCity: 100},
		{name: "normalize Persian", country: "ايران", province: "آذربايجان‌شرقي", city: "تبريز", wantCountry: 1, wantProvince: 20, wantCity: 200},
		{name: "infer unique city province", city: "تبریز", wantCountry: 1, wantProvince: 20, wantCity: 200},
		{name: "ambiguous city", city: "مشترک", errField: "city"},
		{name: "scope ambiguous city", province: "تهران", city: "مشترک", wantCountry: 1, wantProvince: 10, wantCity: 101},
		{name: "wrong city province", province: "تهران", city: "تبریز", errField: "city"},
		{name: "unknown country", country: "ناشناخته", errField: "country"},
		{name: "wrong country province", country: "TR", province: "تهران", errField: "province"},
		{name: "city outside country", city: "شهر خارجی", errField: "city"},
		{name: "foreign country", country: "ترکیه", city: "شهر خارجی", wantCountry: 2, wantProvince: 30, wantCity: 300},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := x.Rows(&x.Sheet{Rows: [][]string{{tt.country, tt.province, tt.city}}}, x.Mapping{"country": 0, "province": 1, "city": 2})
			in := &Input{}
			field, err := catalog.resolve(rows[0], in)
			if tt.errField != "" {
				if err == nil || field != tt.errField {
					t.Fatalf("field=%q err=%v", field, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if in.CountryID == nil || *in.CountryID != tt.wantCountry {
				t.Fatalf("country: %v", in.CountryID)
			}
			if tt.wantProvince != 0 && (in.ProvinceID == nil || *in.ProvinceID != tt.wantProvince) {
				t.Fatalf("province: %v", in.ProvinceID)
			}
			if tt.wantCity != 0 && (in.CityID == nil || *in.CityID != tt.wantCity) {
				t.Fatalf("city: %v", in.CityID)
			}
		})
	}
}
