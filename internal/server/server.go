package server

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/logger"
	"go.uber.org/zap"
)

// Server مسئول lifecycle سرور HTTP است
type Server struct {
	httpServer *http.Server
}

// New ساخت سرور با تنظیمات و router
func New(cfg config.AppConfig, handler http.Handler) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:    ":" + cfg.Port,
			Handler: handler,
			// ReadHeaderTimeout کوتاه برای دفاع در برابر اتصال‌های کند/مخرب،
			// ولی ReadTimeout و WriteTimeout بلند تا آپلود و پردازش فایل‌های
			// بزرگ ایمپورت (هزاران سند) قبل از اتمام، قطع نشود و ۵۰۲ ندهد.
			ReadHeaderTimeout: 15 * time.Second,
			ReadTimeout:       5 * time.Minute,
			WriteTimeout:      5 * time.Minute,
			IdleTimeout:       120 * time.Second,
		},
	}
}

// Run شروع سرور و منتظر signal برای graceful shutdown
func (s *Server) Run() {
	go s.start()
	s.waitForShutdown()
}

func (s *Server) start() {
	logger.Info("server started", zap.String("addr", s.httpServer.Addr))
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatal("server error", zap.Error(err))
	}
}

func (s *Server) waitForShutdown() {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		logger.Error("shutdown error", zap.Error(err))
	}

	logger.Info("server stopped")
}
