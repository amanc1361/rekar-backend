package repository

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/saas-accounting/backend/internal/auth/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	prefixRefresh   = "rt:"           // rt:{token} → user_id
	prefixUserRT    = "rt:user:"      // rt:user:{user_id} → set of refresh tokens
	prefixBlacklist = "bl:"           // bl:{token} → "1"
	prefixRevoked   = "sess:revoked:" // sess:revoked:{user_id} → epoch ابطال (unix milli)
)

// blacklistGrace — هنگام قطعی Redis، بررسی blacklist تا این مدت پس از
// آخرین تماس موفق با Redis «باز» می‌ماند تا یک قطعی گذرا همهٔ نشست‌ها را
// بیرون نیندازد؛ پس از آن fail-closed می‌شود (توکن رد می‌شود) تا ابطال
// بی‌نهایت دور زده نشود. ابطال‌هایی که همین نمونه دیده (blacklist/epoch
// در کش حافظه) در تمام مدت قطعی همچنان اعمال می‌شوند.
const blacklistGrace = 2 * time.Minute

// redisTokenStore implement می‌کند domain.TokenStore
type redisTokenStore struct {
	client *redis.Client
	now    func() time.Time

	mu           sync.Mutex
	lastRedisOK  time.Time            // آخرین تماس موفق با Redis
	blacklisted  map[string]time.Time // توکن → انقضا (کش ابطال‌های دیده‌شده)
	revokedEpoch map[uuid.UUID]int64  // کاربر → epoch ابطال (unix milli)
}

func NewRedisTokenStore(client *redis.Client) domain.TokenStore {
	return &redisTokenStore{
		client:       client,
		now:          time.Now,
		blacklisted:  map[string]time.Time{},
		revokedEpoch: map[uuid.UUID]int64{},
	}
}

func (r *redisTokenStore) markRedisOK() {
	r.mu.Lock()
	r.lastRedisOK = r.now()
	r.mu.Unlock()
}

func (r *redisTokenStore) SaveRefreshToken(ctx context.Context, token string, userID uuid.UUID, ttl time.Duration) error {
	pipe := r.client.Pipeline()
	pipe.Set(ctx, prefixRefresh+token, userID.String(), ttl)
	pipe.SAdd(ctx, prefixUserRT+userID.String(), token)
	pipe.Expire(ctx, prefixUserRT+userID.String(), ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("save refresh token: %w", err))
	}
	r.markRedisOK()
	return nil
}

func (r *redisTokenStore) GetRefreshToken(ctx context.Context, token string) (uuid.UUID, error) {
	val, err := r.client.Get(ctx, prefixRefresh+token).Result()
	if errors.Is(err, redis.Nil) {
		r.markRedisOK()
		return uuid.Nil, apperror.ErrInvalidToken
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(fmt.Errorf("get refresh token: %w", err))
	}
	r.markRedisOK()
	id, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidToken
	}
	return id, nil
}

// ConsumeRefreshToken — GETDEL اتمیک: از دو درخواست هم‌زمان با یک refresh
// token فقط یکی مقدار می‌گیرد و دیگری redis.Nil می‌بیند.
func (r *redisTokenStore) ConsumeRefreshToken(ctx context.Context, token string) (uuid.UUID, error) {
	val, err := r.client.GetDel(ctx, prefixRefresh+token).Result()
	if errors.Is(err, redis.Nil) {
		r.markRedisOK()
		return uuid.Nil, apperror.ErrInvalidToken
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(fmt.Errorf("consume refresh token: %w", err))
	}
	r.markRedisOK()
	id, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidToken
	}
	// پاک‌سازی ایندکس کاربر (بهترین تلاش؛ کلید اصلی همین حالا حذف شده است)
	_ = r.client.SRem(ctx, prefixUserRT+id.String(), token).Err()
	return id, nil
}

func (r *redisTokenStore) DeleteRefreshToken(ctx context.Context, token string) error {
	// GETDEL تا ایندکس کاربر هم تمیز شود
	val, err := r.client.GetDel(ctx, prefixRefresh+token).Result()
	if errors.Is(err, redis.Nil) {
		r.markRedisOK()
		return nil
	}
	if err != nil {
		return err
	}
	r.markRedisOK()
	if id, perr := uuid.Parse(val); perr == nil {
		_ = r.client.SRem(ctx, prefixUserRT+id.String(), token).Err()
	}
	return nil
}

// RevokeAllUserSessions — epoch ابطال اول در کش حافظه ثبت می‌شود تا حتی
// اگر Redis در دسترس نباشد، همین نمونه توکن‌های قبلی را رد کند؛ بعد در
// Redis نوشته و همهٔ refresh tokenهای ایندکس‌شده حذف می‌شوند. refreshهای
// قدیمیِ بدون ایندکس با مقایسهٔ زمان صدور با epoch در مسیر refresh رد
// می‌شوند، پس ttl epoch باید دست‌کم عمر refresh token باشد.
func (r *redisTokenStore) RevokeAllUserSessions(ctx context.Context, userID uuid.UUID, ttl time.Duration) error {
	epochMs := r.now().UnixMilli()
	r.mu.Lock()
	if epochMs > r.revokedEpoch[userID] {
		r.revokedEpoch[userID] = epochMs
	}
	r.mu.Unlock()

	if err := r.client.Set(ctx, prefixRevoked+userID.String(),
		strconv.FormatInt(epochMs, 10), ttl).Err(); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("revoke sessions: %w", err))
	}
	r.markRedisOK()

	tokens, err := r.client.SMembers(ctx, prefixUserRT+userID.String()).Result()
	if err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("list refresh tokens: %w", err))
	}
	if len(tokens) > 0 {
		keys := make([]string, 0, len(tokens)+1)
		for _, t := range tokens {
			keys = append(keys, prefixRefresh+t)
		}
		keys = append(keys, prefixUserRT+userID.String())
		if err := r.client.Del(ctx, keys...).Err(); err != nil {
			return apperror.ErrInternal.Wrap(fmt.Errorf("delete refresh tokens: %w", err))
		}
	}
	return nil
}

func (r *redisTokenStore) SessionsRevokedAt(ctx context.Context, userID uuid.UUID) (time.Time, error) {
	val, err := r.client.Get(ctx, prefixRevoked+userID.String()).Result()
	if errors.Is(err, redis.Nil) {
		r.markRedisOK()
		// کش حافظه ممکن است ابطالی را بداند که نوشتنش در Redis شکست
		// خورده بود؛ حالا که Redis برگشته، در آن ثبتش می‌کنیم تا
		// نمونه‌های دیگر هم ببینند.
		if ms := r.cachedEpoch(userID); ms > 0 {
			_ = r.client.Set(ctx, prefixRevoked+userID.String(),
				strconv.FormatInt(ms, 10), 7*24*time.Hour).Err()
			return time.UnixMilli(ms), nil
		}
		return time.Time{}, nil
	}
	if err != nil {
		if ms := r.cachedEpoch(userID); ms > 0 {
			return time.UnixMilli(ms), nil
		}
		return time.Time{}, apperror.ErrInternal.Wrap(fmt.Errorf("get revoked epoch: %w", err))
	}
	r.markRedisOK()
	ms, perr := strconv.ParseInt(val, 10, 64)
	if perr != nil {
		return time.Time{}, nil
	}
	r.cacheEpoch(userID, ms)
	return time.UnixMilli(ms), nil
}

func (r *redisTokenStore) cachedEpoch(userID uuid.UUID) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.revokedEpoch[userID]
}

func (r *redisTokenStore) cacheEpoch(userID uuid.UUID, ms int64) {
	r.mu.Lock()
	if ms > r.revokedEpoch[userID] {
		r.revokedEpoch[userID] = ms
	}
	r.mu.Unlock()
}

func (r *redisTokenStore) BlacklistToken(ctx context.Context, token string, ttl time.Duration) error {
	// اول کش حافظه: اگر Redis قطع باشد، همین نمونه توکن را رد می‌کند
	r.mu.Lock()
	if len(r.blacklisted) > 10000 {
		now := r.now()
		for t, exp := range r.blacklisted {
			if now.After(exp) {
				delete(r.blacklisted, t)
			}
		}
	}
	r.blacklisted[token] = r.now().Add(ttl)
	r.mu.Unlock()
	err := r.client.Set(ctx, prefixBlacklist+token, "1", ttl).Err()
	if err == nil {
		r.markRedisOK()
	}
	return err
}

// tokenClaims — خواندن بدون اعتبارسنجی امضا، فقط برای یافتن کاربر و زمان
// صدور جهت بررسی ابطال. middleware بلافاصله بعد از این بررسی امضا را
// اعتبارسنجی می‌کند؛ توکن جعلی با uid قربانی حداکثر «باطل» دیده و رد
// می‌شود و هرگز از این مسیر پذیرفته نمی‌شود.
type tokenClaims struct {
	UserID     uuid.UUID
	Type       string
	IssuedAtMs int64
	ExpiresAt  time.Time
}

func parseTokenClaims(token string) (tokenClaims, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return tokenClaims{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return tokenClaims{}, false
	}
	var raw struct {
		UserID     string `json:"uid"`
		Type       string `json:"type"`
		IssuedAt   int64  `json:"iat"`
		IssuedAtMs int64  `json:"iat_ms"`
		ExpiresAt  int64  `json:"exp"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return tokenClaims{}, false
	}
	uid, err := uuid.Parse(raw.UserID)
	if err != nil {
		return tokenClaims{}, false
	}
	issuedMs := raw.IssuedAtMs
	if issuedMs == 0 && raw.IssuedAt > 0 {
		issuedMs = raw.IssuedAt * 1000
	}
	return tokenClaims{
		UserID:     uid,
		Type:       raw.Type,
		IssuedAtMs: issuedMs,
		ExpiresAt:  time.Unix(raw.ExpiresAt, 0),
	}, true
}

// locallyRevoked — ابطال شناخته‌شده در کش حافظه (blacklist یا epoch)
func (r *redisTokenStore) locallyRevoked(token string, claims tokenClaims, hasClaims bool) bool {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if exp, ok := r.blacklisted[token]; ok {
		if now.Before(exp) {
			return true
		}
		delete(r.blacklisted, token)
	}
	// epoch فقط برای access token کاربر عادی است؛ توکن پشتیبانی/صندوق
	// چرخهٔ ابطال خودش را دارد و نباید با تغییر رمز کاربر بمیرد.
	if hasClaims && claims.Type == "access" {
		if epoch := r.revokedEpoch[claims.UserID]; epoch > 0 && claims.IssuedAtMs <= epoch {
			return true
		}
	}
	return false
}

// IsBlacklisted — true یعنی توکن نباید پذیرفته شود.
//
// رفتار هنگام خطای Redis (نه fail-open بی‌نهایت، نه بیرون‌انداختن همه):
//   - ابطالی که این نمونه دیده (کش حافظه) همیشه اعمال می‌شود.
//   - اگر آخرین تماس موفق با Redis کمتر از blacklistGrace پیش بوده،
//     توکن ناشناخته موقتاً پذیرفته می‌شود (قطعی گذرا).
//   - در غیر این صورت (قطعی طولانی یا Redis از اول در دسترس نبوده)
//     fail-closed: توکن رد می‌شود تا ابطال دور زده نشود.
func (r *redisTokenStore) IsBlacklisted(ctx context.Context, token string) bool {
	claims, hasClaims := parseTokenClaims(token)
	if r.locallyRevoked(token, claims, hasClaims) {
		return true
	}

	pipe := r.client.Pipeline()
	blCmd := pipe.Exists(ctx, prefixBlacklist+token)
	var epochCmd *redis.StringCmd
	if hasClaims && claims.Type == "access" {
		epochCmd = pipe.Get(ctx, prefixRevoked+claims.UserID.String())
	}
	_, err := pipe.Exec(ctx)
	// redis.Nil از GET epoch خطای قطعی نیست؛ یعنی epochای ثبت نشده
	if err != nil && !errors.Is(err, redis.Nil) {
		r.mu.Lock()
		lastOK := r.lastRedisOK
		r.mu.Unlock()
		if !lastOK.IsZero() && r.now().Sub(lastOK) < blacklistGrace {
			return false // قطعی گذرا؛ نشست‌های موجود زنده می‌مانند
		}
		return true // fail-closed
	}
	r.markRedisOK()

	if blCmd.Val() > 0 {
		exp := claims.ExpiresAt
		if exp.IsZero() || exp.Before(r.now()) {
			exp = r.now().Add(blacklistGrace)
		}
		r.mu.Lock()
		r.blacklisted[token] = exp
		r.mu.Unlock()
		return true
	}
	if epochCmd != nil {
		if ms, perr := strconv.ParseInt(epochCmd.Val(), 10, 64); perr == nil && ms > 0 {
			r.cacheEpoch(claims.UserID, ms)
			if claims.IssuedAtMs <= ms {
				return true
			}
		}
	}
	return false
}
