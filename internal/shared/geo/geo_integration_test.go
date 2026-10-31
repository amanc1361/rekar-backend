package geo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAddressLists(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB not configured")
	}
	db, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tehran int
	if err := db.QueryRow(context.Background(), `SELECT id FROM geo_provinces WHERE country_id=1 AND name='تهران'`).Scan(&tehran); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	NewHandler(db).RegisterRoutes(router, func(next http.Handler) http.Handler { return next })
	for _, tt := range []struct{ path, expected string }{
		{"/geo/countries", "ایران"},
		{"/geo/countries/1/provinces", "تهران"},
		{"/geo/provinces/" + strconv.Itoa(tehran) + "/cities", "تهران"},
		{"/geo/countries/1/provinces?q=تهران", "تهران"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
			var payload struct {
				Success bool   `json:"success"`
				Data    []Item `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || !payload.Success {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			for _, p := range payload.Data {
				if p.Name == tt.expected {
					return
				}
			}
			t.Fatalf("missing %q in %s", tt.expected, w.Body.String())
		})
	}
}
