// Package entitlement — دسترسی‌های مؤثر هر شرکت برای اعمال در Backend، از همان منطق پنل مدیریت
// (CatalogUseCase.EffectiveModules: خاموشی سراسری، ماژول‌های خریداری‌شده، تنظیم دستی هر شرکت).
// یک منبع حقیقت برای منو، پنل مدیریت و API؛ کش کوتاه‌مدت با پاک‌سازی فوری روی تغییرات پنل.
package entitlement

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
)

type entry struct {
	modules, disabled []string
	exp               time.Time
}

// Cache — ماژول‌های روشن و زیرمجموعه‌های خاموش هر شرکت
type Cache struct {
	mu    sync.Mutex
	ttl   time.Duration
	items map[uuid.UUID]entry
	load  func(ctx context.Context, tenantID uuid.UUID) ([]*domain.EffectiveModule, error)
}

func NewCache(ttl time.Duration, load func(ctx context.Context, tenantID uuid.UUID) ([]*domain.EffectiveModule, error)) *Cache {
	return &Cache{ttl: ttl, items: map[uuid.UUID]entry{}, load: load}
}

// Get — ماژول‌های روشن و زیرمجموعه‌های خاموش (زیرمجموعه‌های ماژول خاموش لازم نیست: دروازه‌ی ماژول می‌بندد)
func (c *Cache) Get(ctx context.Context, tenantID uuid.UUID) (modules, disabled []string, err error) {
	c.mu.Lock()
	if e, ok := c.items[tenantID]; ok && time.Now().Before(e.exp) {
		c.mu.Unlock()
		return e.modules, e.disabled, nil
	}
	c.mu.Unlock()
	mods, err := c.load(ctx, tenantID)
	if err != nil {
		return nil, nil, err
	}
	modules, disabled = []string{}, []string{}
	for _, m := range mods {
		if !m.Enabled {
			continue
		}
		modules = append(modules, m.Code)
		for _, f := range m.Features {
			if !f.Enabled {
				disabled = append(disabled, f.FeatureCode)
			}
		}
	}
	c.mu.Lock()
	c.items[tenantID] = entry{modules: modules, disabled: disabled, exp: time.Now().Add(c.ttl)}
	c.mu.Unlock()
	return modules, disabled, nil
}

// Invalidate — یک شرکت (یا با nil همه) پس از تغییر دسترسی در پنل مدیریت
func (c *Cache) Invalidate(tenantID *uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tenantID == nil {
		c.items = map[uuid.UUID]entry{}
		return
	}
	delete(c.items, *tenantID)
}
