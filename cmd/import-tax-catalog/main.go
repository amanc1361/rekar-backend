package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/database"
	"github.com/saas-accounting/backend/pkg/logger"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/import-tax-catalog /path/to/product_all.zip")
		os.Exit(2)
	}
	path, err := filepath.Abs(os.Args[1])
	if err != nil {
		fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		fatal(err)
	}
	cfg := config.MustLoad()
	logger.MustInit(cfg.Log.Level, cfg.Log.Format)
	defer logger.Sync()
	db, err := database.NewPostgresPool(cfg.DB)
	if err != nil {
		fatal(err)
	}
	defer db.Close()
	result, err := moadian.NewOfficialCatalog(db).ImportZIP(context.Background(), path, filepath.Base(path))
	if err != nil {
		fatal(err)
	}
	fmt.Printf("import=%s status=%s rows=%d sha256=%s\n", result.ID, result.Status, result.RowCount, result.SourceSHA256)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "tax catalog import failed:", err)
	os.Exit(1)
}
