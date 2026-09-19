package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
)

// RenewalScheduler — بررسی دوره‌ای اشتراک‌های نزدیک انقضا.
//
// روزی یک بار کافی است: تمدید چند ساعت زودتر یا دیرتر اثری ندارد،
// و بررسی مکرر فقط بار بی‌مورد روی دیتابیس می‌گذارد.
type RenewalScheduler struct {
	uc       *usecase.RenewalUseCase
	interval time.Duration
	log      *slog.Logger
	stop     chan struct{}
}

func New(uc *usecase.RenewalUseCase, interval time.Duration, log *slog.Logger) *RenewalScheduler {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	return &RenewalScheduler{uc: uc, interval: interval, log: log, stop: make(chan struct{})}
}

func (s *RenewalScheduler) Start(ctx context.Context) {
	if s.uc == nil {
		return
	}
	go s.loop(ctx)
}

func (s *RenewalScheduler) Stop() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
}

func (s *RenewalScheduler) loop(ctx context.Context) {
	// اولین اجرا با تأخیر کوتاه تا راه‌اندازی سرور را کند نکند
	timer := time.NewTimer(2 * time.Minute)
	defer timer.Stop()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stop:
			return
		case <-ctx.Done():
			return
		case <-timer.C:
			s.run(ctx)
		case <-ticker.C:
			s.run(ctx)
		}
	}
}

func (s *RenewalScheduler) run(ctx context.Context) {
	defer func() {
		// panic در یک دور نباید کل scheduler را بکشد
		if r := recover(); r != nil {
			s.log.Error("renewal scheduler: panic", "recover", r)
		}
	}()
	renewed, failed := s.uc.RunOnce(ctx)
	if renewed > 0 || failed > 0 {
		s.log.Info("renewal scheduler: دور کامل شد", "renewed", renewed, "failed", failed)
	}
}
