package main

import (
	"github.com/saas-accounting/backend/internal/container"
	"github.com/saas-accounting/backend/internal/router"
	"github.com/saas-accounting/backend/internal/server"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/logger"
	"github.com/saas-accounting/backend/pkg/migration"
	"go.uber.org/zap"
)

func main() {
	cfg := config.MustLoad()

	logger.MustInit(cfg.Log.Level, cfg.Log.Format)
	defer logger.Sync()

	if err := migration.Up(cfg.DB); err != nil {
		logger.Fatal("database migration failed", zap.Error(err))
	}

	c := container.MustBuild(cfg)
	defer c.Close()

	server.New(cfg.App, router.New(c, cfg.CORS)).Run()
}
