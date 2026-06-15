package repository

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const resetTokenPrefix = "auth:reset:"

type redisResetStore struct{ client *redis.Client }

func NewRedisPasswordResetStore(client *redis.Client) domain.PasswordResetStore {
	return &redisResetStore{client: client}
}

// CreateResetToken — توکن تصادفی امن (32 بایت)
func (s *redisResetStore) CreateResetToken(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", apperror.ErrInternal.Wrap(fmt.Errorf("rand: %w", err))
	}
	token := base64.RawURLEncoding.EncodeToString(b)

	key := resetTokenPrefix + token
	if err := s.client.Set(ctx, key, userID.String(), ttl).Err(); err != nil {
		return "", apperror.ErrInternal.Wrap(fmt.Errorf("save reset token: %w", err))
	}
	return token, nil
}

// ConsumeResetToken — atomic: GETDEL
func (s *redisResetStore) ConsumeResetToken(ctx context.Context, token string) (uuid.UUID, error) {
	if token == "" {
		return uuid.Nil, apperror.New("INVALID_RESET_TOKEN", "توکن بازیابی نامعتبر است", 400)
	}

	val, err := s.client.GetDel(ctx, resetTokenPrefix+token).Result()
	if errors.Is(err, redis.Nil) {
		return uuid.Nil, apperror.New("RESET_TOKEN_EXPIRED", "توکن بازیابی منقضی شده یا نامعتبر است", 400)
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}

	userID, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(fmt.Errorf("parse user id: %w", err))
	}
	return userID, nil
}
