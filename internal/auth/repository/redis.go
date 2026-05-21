package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	prefixRefresh   = "rt:" // rt:{token} → user_id
	prefixBlacklist = "bl:" // bl:{token} → "1"
)

// redisTokenStore implement می‌کند domain.TokenStore
type redisTokenStore struct {
	client *redis.Client
}

func NewRedisTokenStore(client *redis.Client) domain.TokenStore {
	return &redisTokenStore{client: client}
}

func (r *redisTokenStore) SaveRefreshToken(ctx context.Context, token string, userID uuid.UUID, ttl time.Duration) error {
	err := r.client.Set(ctx, prefixRefresh+token, userID.String(), ttl).Err()
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("save refresh token: %w", err))
	}
	return nil
}

func (r *redisTokenStore) GetRefreshToken(ctx context.Context, token string) (uuid.UUID, error) {
	val, err := r.client.Get(ctx, prefixRefresh+token).Result()
	if err == redis.Nil {
		return uuid.Nil, apperror.ErrInvalidToken
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(fmt.Errorf("get refresh token: %w", err))
	}
	id, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidToken
	}
	return id, nil
}

func (r *redisTokenStore) DeleteRefreshToken(ctx context.Context, token string) error {
	return r.client.Del(ctx, prefixRefresh+token).Err()
}

func (r *redisTokenStore) BlacklistToken(ctx context.Context, token string, ttl time.Duration) error {
	return r.client.Set(ctx, prefixBlacklist+token, "1", ttl).Err()
}

func (r *redisTokenStore) IsBlacklisted(ctx context.Context, token string) bool {
	n, _ := r.client.Exists(ctx, prefixBlacklist+token).Result()
	return n > 0
}
