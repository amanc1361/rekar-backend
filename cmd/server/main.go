package main

import (
	"github.com/saas-accounting/backend/internal/container"
	"github.com/saas-accounting/backend/internal/router"
	"github.com/saas-accounting/backend/internal/server"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/logger"
)

func main() {
	cfg := config.MustLoad()

	logger.MustInit(cfg.Log.Level, cfg.Log.Format)
	defer logger.Sync()

	c := container.MustBuild(cfg)
	defer c.Close()

	server.New(cfg.App, router.New(c, cfg.CORS)).Run()
}
