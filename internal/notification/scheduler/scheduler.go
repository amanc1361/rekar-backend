// Package scheduler — اجرای دوره‌ای موتور اعلانات
package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/saas-accounting/backend/internal/notification/usecase/engine"
)

// Scheduler یک background worker است که هر N دقیقه RunDueRules را صدا می‌زند
type Scheduler struct {
	engine   *engine.Engine
	interval time.Duration
	stop     chan struct{}
}

// New — interval پیش‌فرض = ۱۵ دقیقه
func New(eng *engine.Engine, interval time.Duration) *Scheduler {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	return &Scheduler{
		engine:   eng,
		interval: interval,
		stop:     make(chan struct{}),
	}
}

// Start — راه‌اندازی scheduler (در یک goroutine جداگانه)
func (s *Scheduler) Start(ctx context.Context) {
	go s.loop(ctx)
}

// Stop — توقف
func (s *Scheduler) Stop() {
	close(s.stop)
}

func (s *Scheduler) loop(ctx context.Context) {
	// اجرای اولیه ۳۰ ثانیه پس از start (تا server stable شود)
	initialDelay := time.NewTimer(30 * time.Second)
	defer initialDelay.Stop()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	slog.Info("notification scheduler started",
		slog.Duration("interval", s.interval))

	for {
		select {
		case <-s.stop:
			slog.Info("notification scheduler stopped")
			return
		case <-ctx.Done():
			slog.Info("notification scheduler context cancelled")
			return
		case <-initialDelay.C:
			s.runOnce(ctx)
		case <-ticker.C:
			s.runOnce(ctx)
		}
	}
}

func (s *Scheduler) runOnce(ctx context.Context) {
	start := time.Now()
	result, err := s.engine.RunDueRules(ctx)
	dur := time.Since(start)

	if err != nil {
		slog.Error("notification engine run failed",
			slog.Any("error", err),
			slog.Duration("duration", dur))
		return
	}

	if result.RulesEvaluated > 0 {
		slog.Info("notification engine run completed",
			slog.Int("rules_evaluated", result.RulesEvaluated),
			slog.Int("notifications_created", result.NotificationsCreated),
			slog.Int("errors", len(result.Errors)),
			slog.Duration("duration", dur))
	}
}
