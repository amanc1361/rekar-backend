package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	maxOTPAttempts = 5 // حداکثر تلاش برای یک OTP
)

// keyset ساخت کلید با namespace — جلوگیری از تداخل registration و password-reset
type keyset struct{ ns domain.OTPNamespace }

func (k keyset) code(phone string) string     { return "otp:" + string(k.ns) + ":code:" + phone }
func (k keyset) attempts(phone string) string { return "otp:" + string(k.ns) + ":attempts:" + phone }
func (k keyset) cooldown(phone string) string { return "otp:" + string(k.ns) + ":cooldown:" + phone }
func (k keyset) hourly(phone string) string   { return "otp:" + string(k.ns) + ":hourly:" + phone }

type redisOTPStore struct{ client *redis.Client }

func NewRedisOTPStore(client *redis.Client) domain.OTPStore {
	return &redisOTPStore{client: client}
}

func (s *redisOTPStore) SaveOTP(ctx context.Context, ns domain.OTPNamespace, phone, code string, ttl time.Duration) error {
	k := keyset{ns: ns}
	pipe := s.client.Pipeline()
	pipe.Set(ctx, k.code(phone), code, ttl)
	pipe.Set(ctx, k.attempts(phone), 0, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("save otp: %w", err))
	}
	return nil
}

func (s *redisOTPStore) GetOTP(ctx context.Context, ns domain.OTPNamespace, phone string) (*domain.OTPRecord, error) {
	k := keyset{ns: ns}
	code, err := s.client.Get(ctx, k.code(phone)).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	attemptsStr, _ := s.client.Get(ctx, k.attempts(phone)).Result()
	attempts, _ := strconv.Atoi(attemptsStr)

	return &domain.OTPRecord{Code: code, Attempts: attempts}, nil
}

func (s *redisOTPStore) IncrementAttempts(ctx context.Context, ns domain.OTPNamespace, phone string) (int, error) {
	k := keyset{ns: ns}
	n, err := s.client.Incr(ctx, k.attempts(phone)).Result()
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	if int(n) >= maxOTPAttempts {
		_ = s.DeleteOTP(ctx, ns, phone)
		return int(n), apperror.New("OTP_MAX_ATTEMPTS_EXCEEDED",
			"تعداد تلاش‌های نادرست زیاد شد — کد جدید درخواست کنید", 429)
	}
	return int(n), nil
}

func (s *redisOTPStore) DeleteOTP(ctx context.Context, ns domain.OTPNamespace, phone string) error {
	k := keyset{ns: ns}
	pipe := s.client.Pipeline()
	pipe.Del(ctx, k.code(phone))
	pipe.Del(ctx, k.attempts(phone))
	if _, err := pipe.Exec(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *redisOTPStore) CheckResendCooldown(ctx context.Context, ns domain.OTPNamespace, phone string) (time.Duration, error) {
	k := keyset{ns: ns}
	ttl, err := s.client.TTL(ctx, k.cooldown(phone)).Result()
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	if ttl <= 0 {
		return 0, nil
	}
	return ttl, nil
}

func (s *redisOTPStore) SetResendCooldown(ctx context.Context, ns domain.OTPNamespace, phone string, cooldown time.Duration) error {
	k := keyset{ns: ns}
	if err := s.client.Set(ctx, k.cooldown(phone), "1", cooldown).Err(); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *redisOTPStore) CheckHourlyLimit(ctx context.Context, ns domain.OTPNamespace, phone string, limit int) error {
	k := keyset{ns: ns}
	key := k.hourly(phone)
	n, err := s.client.Incr(ctx, key).Result()
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if n == 1 {
		_ = s.client.Expire(ctx, key, time.Hour).Err()
	}
	if int(n) > limit {
		return apperror.New("OTP_HOURLY_LIMIT_EXCEEDED",
			"محدودیت ساعتی ارسال کد به پایان رسیده — کمی بعد دوباره تلاش کنید", 429)
	}
	return nil
}
