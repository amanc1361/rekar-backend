package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	"github.com/saas-accounting/backend/internal/accounting/repository"
)

// خروجی تعریف‌ها: کلیدمحور (نه UUID)، شامل قرارداد و انواع عملیات انبار با نگاشت
func TestPostingExport(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip()
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	repo := repository.NewPostingRepo(db)
	eng := posting.NewEngine(repo)
	h := NewPostingHandler(posting.NewAdmin(repo, eng), nil, eng)
	r := chi.NewRouter()
	h.RegisterPlatformRoutes(r)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/platform-admin/accounting-posting/export", nil))
	var out struct {
		Fields []struct {
			Key string `json:"key"`
		} `json:"fields"`
		DocumentTypes []struct {
			Code     string `json:"code"`
			Contract []struct {
				Field string `json:"field"`
			} `json:"contract"`
		} `json:"document_types"`
		InventoryTypes []struct {
			Code     string `json:"code"`
			AccCode  string `json:"accounting_document_code"`
			Mappings []struct {
				Field, ValueSource string
			} `json:"mappings"`
		} `json:"inventory_types"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("پاسخ: %d %.200s", w.Code, w.Body.String())
	}
	var consign bool
	for _, d := range out.DocumentTypes {
		if d.Code == "INV_R_CONSIGNMENT_IN" && len(d.Contract) == 2 && d.Contract[1].Field == "COUNTERPARTY_DETAIL" {
			consign = true
		}
	}
	var mapped bool
	for _, it := range out.InventoryTypes {
		if it.Code == "INV_I_PROJECT_CONSUMPTION" && it.AccCode == "INV_I_PROJECT_CONSUMPTION" && len(it.Mappings) == 2 {
			mapped = true
		}
	}
	if len(out.Fields) == 0 || !consign || !mapped || w.Header().Get("Content-Disposition") == "" {
		t.Errorf("خروجی باید کلیدمحور و کامل باشد: فیلد=%d قرارداد امانی=%v نگاشت پروژه=%v", len(out.Fields), consign, mapped)
	}
}
