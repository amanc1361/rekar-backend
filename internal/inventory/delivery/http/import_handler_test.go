package http

import (
	"bytes"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/xuri/excelize/v2"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func TestProductCategoryHeaders(t *testing.T) {
	for header, want := range map[string]string{"گروه اصلی": "category", "نام گروه": "category", "زیر گروه": "subcategory", "زیرگروه": "subcategory", "زیر‌گروه": "subcategory", "نام زيرگروه": "subcategory", "sub_category": "subcategory", "category": "category", "نام کالا": "name"} {
		if got := normalizeProductHeader(header); got != want {
			t.Errorf("%q: got %q want %q", header, got, want)
		}
	}
}
func TestParseProductCategories(t *testing.T) {
	xl := excelize.NewFile()
	defer xl.Close()
	values := []interface{}{"P1", "پیچ", "عدد", "ابزار", "پیچ و مهره"}
	if err := xl.SetSheetRow("Sheet1", "A2", &values); err != nil {
		t.Fatal(err)
	}
	code, name, unit, group, sub := 0, 1, 2, 3, 4
	rows, err := parseProductsWithMapping(xl, "", ProductColumnMapping{Code: &code, Name: &name, BaseUnit: &unit, Category: &group, Subcategory: &sub})
	if err != nil || len(rows) != 1 {
		t.Fatalf("%+v %v", rows, err)
	}
	if rows[0].Category != "ابزار" || rows[0].Subcategory != "پیچ و مهره" {
		t.Fatalf("%+v", rows[0])
	}
	rows, err = parseProductsWithMapping(xl, "", ProductColumnMapping{Code: &code, Name: &name})
	if err != nil || len(rows) != 1 || rows[0].Category != "" || rows[0].Subcategory != "" {
		t.Fatalf("legacy: %+v %v", rows, err)
	}
}

func TestImportCategoryOptionsRequirePermissions(t *testing.T) {
	for _, option := range []string{"create_categories", "update_categories"} {
		t.Run(option, func(t *testing.T) {
			xl := excelize.NewFile()
			defer xl.Close()
			values := []interface{}{"P1", "Item"}
			if err := xl.SetSheetRow("Sheet1", "A2", &values); err != nil {
				t.Fatal(err)
			}
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			file, err := writer.CreateFormFile("file", "products.xlsx")
			if err != nil {
				t.Fatal(err)
			}
			if err := xl.Write(file); err != nil {
				t.Fatal(err)
			}
			if err := writer.WriteField("mapping", `{"code":0,"name":1}`); err != nil {
				t.Fatal(err)
			}
			if err := writer.WriteField(option, "true"); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "/inventory/import/products", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			req = req.WithContext(contextkey.WithPermissions(req.Context(), []string{"inv:product:create"}))
			response := httptest.NewRecorder()
			(&ImportHandler{}).ImportProducts(response, req)
			if response.Code != 403 {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}
