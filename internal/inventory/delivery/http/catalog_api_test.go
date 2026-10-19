package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// آزمون سرتاسری API کاتالوگ: JSON ← دامنه ← دیتابیس ← پاسخ (با واحد فهرست شرکت)
func TestCatalogAPI(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	ctx := context.Background()
	db, _ := pgxpool.New(ctx, dsn)
	defer db.Close()
	var tn, user uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	_ = db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('api', $1, $2) RETURNING id`, "api"+uuid.NewString()[:8], user).Scan(&tn)
	catRepo := repository.NewCatalogRepo(db)
	h := &Handler{catalog: catalog.NewService(catRepo), variants: repository.NewVariantLookup(db)}
	r := chi.NewRouter()
	r.Get("/units", h.ListUnits)
	r.Get("/price-lists", h.ListPriceLists)
	r.Get("/next-code", h.NextProductCode)
	r.Post("/products", h.CreateProduct)
	r.Get("/products", h.ListProducts)
	r.Put("/products/{id}", h.UpdateProduct)
	r.Get("/prices/resolve", h.ResolvePrice)
	r.Get("/barcodes/{barcode}", h.FindBarcode)
	call := func(method, path string, body any, out any) int {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req.WithContext(contextkey.WithTenantID(req.Context(), tn)))
		if out != nil {
			var env struct {
				Data json.RawMessage `json:"data"`
			}
			_ = json.Unmarshal(w.Body.Bytes(), &env)
			_ = json.Unmarshal(env.Data, out)
		}
		if w.Code >= 300 {
			t.Logf("%s %s ← %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Code
	}
	var units []struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}
	call("GET", "/units", nil, &units)
	unit := map[string]uuid.UUID{}
	for _, u := range units {
		unit[u.Name] = u.ID
	}
	var lists []struct {
		ID uuid.UUID `json:"id"`
	}
	call("GET", "/price-lists", nil, &lists)
	var next struct{ Code string }
	call("GET", "/next-code", nil, &next)
	if next.Code != "1" || len(unit) != 27 || len(lists) != 1 {
		t.Fatalf("پیش‌فرض‌ها: کد=%s واحد=%d فهرست=%d", next.Code, len(unit), len(lists))
	}
	carton := unit["کارتن"]
	body := map[string]any{
		"code": "1", "name": "ماوس", "product_type": "goods", "base_unit_id": unit["عدد"], "structure_type": "simple",
		"tracking_type": "none", "reorder_point": "3", "is_active": true,
		"units":    []map[string]any{{"unit_id": carton, "conversion_factor": "24", "is_active": true}},
		"barcodes": []map[string]any{{"barcode": "111", "is_primary": true}, {"barcode": "222", "unit_id": carton}},
		"prices":   []map[string]any{{"price_list_id": lists[0].ID, "price": "150000", "is_active": true}},
	}
	var det struct {
		ID       uuid.UUID `json:"id"`
		Variants []struct {
			ID       uuid.UUID `json:"id"`
			Barcodes []struct {
				Barcode string     `json:"barcode"`
				UnitID  *uuid.UUID `json:"unit_id"`
			} `json:"barcodes"`
			Prices []struct {
				Price string `json:"price"`
			} `json:"prices"`
		} `json:"variants"`
		Units []struct {
			UnitID uuid.UUID `json:"unit_id"`
			IsBase bool      `json:"is_base"`
		} `json:"units"`
	}
	if c := call("POST", "/products", body, &det); c != 201 || len(det.Variants) != 1 || len(det.Units) != 2 {
		t.Fatalf("ساخت از API: %d %+v", c, det)
	}
	var cartonBarcode *uuid.UUID
	for _, b := range det.Variants[0].Barcodes {
		if b.Barcode == "222" {
			cartonBarcode = b.UnitID
		}
	}
	if cartonBarcode == nil || *cartonBarcode != carton || det.Variants[0].Prices[0].Price != "150000" {
		t.Errorf("پاسخ باید واحد فهرست شرکت (نه شناسه‌ی داخلی) را برگرداند: %v", cartonBarcode)
	}
	var price struct {
		Price string `json:"price"`
	}
	call("GET", "/prices/resolve?variant_id="+det.Variants[0].ID.String()+"&unit_id="+carton.String(), nil, &price)
	if price.Price != "3600000" {
		t.Errorf("قیمت کارتن = ۱۵۰۰۰۰ × ۲۴: %s", price.Price)
	}
	var bc struct {
		Variant struct {
			Code string `json:"code"`
		} `json:"variant"`
	}
	if c := call("GET", "/barcodes/222", nil, &bc); c != 200 || bc.Variant.Code != "1" {
		t.Errorf("جست‌وجوی بارکد: %d %+v", c, bc)
	}
	body["name"] = "ماوس بی‌سیم"
	if c := call("PUT", "/products/"+det.ID.String(), body, nil); c != 200 {
		t.Errorf("ویرایش با همان ساختار: %d", c)
	}
	var list []struct {
		Name string `json:"name"`
	}
	call("GET", "/products?f.name=بی‌سیم", nil, &list)
	if len(list) != 1 {
		t.Errorf("لیست با فیلتر نام: %+v", list)
	}
	body["prices"] = []map[string]any{{"price_list_id": lists[0].ID, "price": "abc", "is_active": true}}
	if c := call("PUT", "/products/"+det.ID.String(), body, nil); c != 400 {
		t.Errorf("عدد نامعتبر باید ۴۰۰ بدهد: %d", c)
	}
}
