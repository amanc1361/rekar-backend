// Run only against an explicitly supplied disposable test database.
package main

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/migrate"
	"log"
	"net/url"
	"os"
	"strings"
)

func main() {
	dsn := os.Getenv("REKAR_TEST_DB")
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		log.Fatal("REKAR_TEST_DB must explicitly name a disposable database ending in _test")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := migrate.New(db, os.DirFS("migrations/sql")).Up(ctx); err != nil {
		log.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO users(phone,password_hash,full_name) VALUES('09000000001','test-only-no-login','Manufacturing test') ON CONFLICT(phone) DO NOTHING`)
	if err != nil {
		log.Fatal(err)
	}
	log.Print("disposable manufacturing test database migrated")
}
