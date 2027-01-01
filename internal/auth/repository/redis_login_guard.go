package repository

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// قفل ورود روی Redis — بین نمونه‌های سرور مشترک است.
// کلیدها با شمارهٔ موبایل‌اند، چه حسابی باشد چه نباشد.
const (
	prefixLoginFail = "login:fail:" // login:fail:{phone} → شمار شکست در پنجره
	prefixLoginLock = "login:lock:" // login:lock:{phone} → "1" با TTL قفل
)

type redisLoginGuard struct{ client *redis.Client }

func NewRedisLoginGuard(client *redis.Client) domain.LoginGuard {
	return &redisLoginGuard{client: client}
}

func (g *redisLoginGuard) CheckLocked(ctx context.Context, phone string) (time.Duration, error) {
	ttl, err := g.client.TTL(ctx, prefixLoginLock+phone).Result()
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	if ttl <= 0 {
		return 0, nil
	}
	return ttl, nil
}

// recordFailureScript — افزایش شمارنده و قفل‌کردن در یک گام اتمیک:
// شکست‌ها در پنجره شمرده می‌شوند و با رسیدن به سقف، قفل گذاشته و
// شمارنده پاک می‌شود تا پس از پایان قفل، شمارش از نو شروع شود.
var recordFailureScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
end
if n >= tonumber(ARGV[2]) then
  redis.call('SET', KEYS[2], '1', 'EX', ARGV[3])
  redis.call('DEL', KEYS[1])
  return 1
end
return 0
`)

func (g *redisLoginGuard) RecordFailure(ctx context.Context, phone string) error {
	err := recordFailureScript.Run(ctx, g.client,
		[]string{prefixLoginFail + phone, prefixLoginLock + phone},
		int(domain.LoginFailureWindow.Seconds()),
		domain.LoginMaxFailures,
		int(domain.LoginLockDuration.Seconds()),
	).Err()
	if err != nil && !errors.Is(err, redis.Nil) {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (g *redisLoginGuard) RecordSuccess(ctx context.Context, phone string) error {
	if err := g.client.Del(ctx, prefixLoginFail+phone, prefixLoginLock+phone).Err(); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
