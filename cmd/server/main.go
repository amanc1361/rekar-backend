package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"

	"github.com/saas-accounting/backend/internal/container"
	"github.com/saas-accounting/backend/internal/migrate"
	"github.com/saas-accounting/backend/internal/router"
	"github.com/saas-accounting/backend/internal/server"
	"github.com/saas-accounting/backend/migrations"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/logger"
)

func main() {
	cfg := config.MustLoad()

	logger.MustInit(cfg.Log.Level, cfg.Log.Format)
	defer logger.Sync()

	c := container.MustBuild(cfg)
	defer c.Close()

	// شروع scheduler اعلانات در background
	notifCtx, cancelNotif := context.WithCancel(context.Background())
	defer cancelNotif()
	c.NotificationScheduler.Start(notifCtx)
	c.PartyActivityNotifier.Start(notifCtx) // ارسال گردش حساب به طرف حساب‌ها

	// اجرای خودکار migration ها قبل از شروع سرور (skip with SKIP_MIGRATIONS=true)
	if os.Getenv("SKIP_MIGRATIONS") != "true" {
		// از پوشه‌ی embedded sql/ استفاده می‌کنیم
		sqlFS, err := fs.Sub(migrations.FS, "sql")
		if err != nil {
			fmt.Fprintf(os.Stderr, "migration FS error: %v\n", err)
			os.Exit(1)
		}
		runner := migrate.New(c.DB, sqlFS)
		if err := runner.Up(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "migration error: %v\n", err)
			os.Exit(1)
		}
	}
	c.TaxMoadianReconciler.Start(notifCtx)
	c.StorefrontWebhookDispatcher.Start(notifCtx)
	c.StorefrontOrderReconciler.Start(notifCtx)

	server.New(cfg.App, router.New(c, cfg.CORS)).Run()
}
