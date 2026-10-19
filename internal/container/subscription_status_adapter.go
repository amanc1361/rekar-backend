package container

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	paRepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	subhttp "github.com/saas-accounting/backend/internal/subscription/delivery/http"
)

// subStatusAdapter — وضعیت اشتراک ماژولی + پایان طرح فعلی هر ماژول (برای تمدید) به API اشتراک
type subStatusAdapter struct{ *paRepo.CatalogRepo }

func (a subStatusAdapter) ModuleExpiries(ctx context.Context, tenantID uuid.UUID) ([]subhttp.ModuleExpiry, error) {
	list, err := a.CatalogRepo.ModuleExpiries(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]subhttp.ModuleExpiry, 0, len(list))
	for _, m := range list {
		out = append(out, subhttp.ModuleExpiry{Code: m.Code, ExpiresAt: m.ExpiresAt, IsTrial: m.IsTrial})
	}
	return out, nil
}

// activeModuleChecker — دروازه‌ی اشتراک شرکت: دست‌کم یک ماژول فعال و منقضی‌نشده؛ ۳۰ ثانیه کش (هم‌اندازه‌ی کش
// دسترسی ماژول‌ها) و پاک‌شدن با تغییر دسترسی/خرید
type activeModuleChecker struct {
	repo  *paRepo.CatalogRepo
	mu    sync.Mutex
	items map[uuid.UUID]activeEntry
}

type activeEntry struct {
	ok  bool
	exp time.Time
}

func newActiveModuleChecker(repo *paRepo.CatalogRepo) *activeModuleChecker {
	return &activeModuleChecker{repo: repo, items: map[uuid.UUID]activeEntry{}}
}

func (c *activeModuleChecker) HasActiveModule(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	c.mu.Lock()
	if e, ok := c.items[tenantID]; ok && time.Now().Before(e.exp) {
		c.mu.Unlock()
		return e.ok, nil
	}
	c.mu.Unlock()
	mods, err := c.repo.TenantPlanModules(ctx, tenantID)
	if err != nil {
		return false, err
	}
	ok := len(mods) > 0
	c.mu.Lock()
	c.items[tenantID] = activeEntry{ok: ok, exp: time.Now().Add(30 * time.Second)}
	c.mu.Unlock()
	return ok, nil
}

// Invalidate — پس از خرید/تمدید یا تغییر دسترسی در پنل (nil = همه)
func (c *activeModuleChecker) Invalidate(tenantID *uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tenantID == nil {
		c.items = map[uuid.UUID]activeEntry{}
		return
	}
	delete(c.items, *tenantID)
}
