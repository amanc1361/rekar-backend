package shop

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

var webhookEventTypes = map[string]bool{
	"product.updated":  true,
	"product.deleted":  true,
	"store.updated":    true,
	"shipping.updated": true,
	"order.created":    true,
	"order.updated":    true,
}

type webhookSecretBox struct{ aead cipher.AEAD }

func newWebhookSecretBox(master string) *webhookSecretBox {
	key := sha256.Sum256([]byte("rekar-storefront-webhook-v1:" + master))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &webhookSecretBox{aead: aead}
}

func (b *webhookSecretBox) seal(secret string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, []byte(secret), nil), nil
}

func (b *webhookSecretBox) open(ciphertext []byte) (string, error) {
	n := b.aead.NonceSize()
	if len(ciphertext) < n {
		return "", errors.New("invalid webhook secret ciphertext")
	}
	plain, err := b.aead.Open(nil, ciphertext[:n], ciphertext[n:], nil)
	return string(plain), err
}

type WebhookEndpoint struct {
	ID                  uuid.UUID  `json:"id"`
	Name                string     `json:"name"`
	URL                 string     `json:"url"`
	Events              []string   `json:"events"`
	IsActive            bool       `json:"is_active"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	CreatedAt           time.Time  `json:"created_at"`
}

type CreatedWebhookEndpoint struct {
	*WebhookEndpoint
	SigningSecret string `json:"signing_secret"`
}

type CreateWebhookEndpointInput struct {
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Events []string `json:"events"`
}

type WebhookDelivery struct {
	ID            uuid.UUID `json:"id"`
	ChangeVersion int64     `json:"change_version"`
	EventType     string    `json:"event_type"`
	ResourceType  string    `json:"resource_type"`
	ResourceID    string    `json:"resource_id"`
	Status        string    `json:"status"`
	Attempts      int       `json:"attempts"`
	ResponseCode  *int      `json:"response_code"`
	LastError     string    `json:"last_error"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func normalizeWebhookEvents(input []string) ([]string, error) {
	seen := map[string]bool{}
	for _, raw := range input {
		event := strings.ToLower(strings.TrimSpace(raw))
		if !webhookEventTypes[event] {
			return nil, rule("SHOP_WEBHOOK_EVENT", "نوع رویداد webhook نامعتبر است")
		}
		seen[event] = true
	}
	if len(seen) == 0 {
		return nil, rule("SHOP_WEBHOOK_EVENT_REQUIRED", "حداقل یک رویداد webhook انتخاب کنید")
	}
	out := make([]string, 0, len(seen))
	for event := range seen {
		out = append(out, event)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeWebhookURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) == 0 || len(raw) > 2048 {
		return "", rule("SHOP_WEBHOOK_URL", "نشانی webhook معتبر نیست")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", rule("SHOP_WEBHOOK_URL", "نشانی webhook باید HTTPS و بدون نام کاربری، query یا fragment باشد")
	}
	if net.ParseIP(u.Hostname()) != nil {
		return "", rule("SHOP_WEBHOOK_URL", "برای webhook از نام دامنه عمومی استفاده کنید، نه IP مستقیم")
	}
	host, err := normalizeCustomHostname(u.Hostname())
	if err != nil || (u.Port() != "" && u.Port() != "443") {
		return "", rule("SHOP_WEBHOOK_URL", "دامنه یا درگاه webhook معتبر نیست")
	}
	u.Host = host
	if u.Port() == "443" {
		u.Host += ":443"
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

func scanWebhookEndpoint(row pgx.Row) (*WebhookEndpoint, error) {
	var endpoint WebhookEndpoint
	err := row.Scan(&endpoint.ID, &endpoint.Name, &endpoint.URL, &endpoint.Events, &endpoint.IsActive,
		&endpoint.LastSuccessAt, &endpoint.LastFailureAt, &endpoint.ConsecutiveFailures, &endpoint.CreatedAt)
	return &endpoint, err
}

func (s *Service) ListWebhookEndpoints(ctx context.Context, tenantID uuid.UUID) ([]*WebhookEndpoint, error) {
	rows, err := s.db.Query(ctx, `SELECT id, name, url, events, is_active, last_success_at, last_failure_at, consecutive_failures, created_at
		FROM storefront_webhook_endpoints WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*WebhookEndpoint, 0)
	for rows.Next() {
		endpoint, err := scanWebhookEndpoint(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, endpoint)
	}
	return out, rows.Err()
}

func (s *Service) CreateWebhookEndpoint(ctx context.Context, tenantID, userID uuid.UUID, input CreateWebhookEndpointInput) (*CreatedWebhookEndpoint, error) {
	if s.secrets == nil {
		return nil, apperror.New("SHOP_WEBHOOK_UNAVAILABLE", "رمزنگاری webhook روی سرور پیکربندی نشده است", 503)
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, rule("SHOP_WEBHOOK_NAME", "نام webhook الزامی و حداکثر ۱۰۰ نویسه است")
	}
	normalizedURL, err := normalizeWebhookURL(input.URL)
	if err != nil {
		return nil, err
	}
	events, err := normalizeWebhookEvents(input.Events)
	if err != nil {
		return nil, err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	secret := "whsec_" + hex.EncodeToString(random)
	ciphertext, err := s.secrets.seal(secret)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	endpoint, err := scanWebhookEndpoint(s.db.QueryRow(ctx, `INSERT INTO storefront_webhook_endpoints
		(tenant_id, name, url, events, secret_ciphertext, created_by) VALUES ($1,$2,$3,$4,$5,$6)
		RETURNING id, name, url, events, is_active, last_success_at, last_failure_at, consecutive_failures, created_at`,
		tenantID, name, normalizedURL, events, ciphertext, userID))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &CreatedWebhookEndpoint{WebhookEndpoint: endpoint, SigningSecret: secret}, nil
}

func (s *Service) DeleteWebhookEndpoint(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM storefront_webhook_endpoints WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("NOT_FOUND", "webhook یافت نشد", 404)
	}
	return nil
}

func (s *Service) ListWebhookDeliveries(ctx context.Context, tenantID, endpointID uuid.UUID, limit int) ([]*WebhookDelivery, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.Query(ctx, `SELECT d.id, d.change_version, d.event_type, d.resource_type, d.resource_id,
		d.status, d.attempts, d.response_code, d.last_error, d.created_at, d.updated_at
		FROM storefront_webhook_deliveries d JOIN storefront_webhook_endpoints e ON e.id=d.endpoint_id
		WHERE d.endpoint_id=$1 AND e.tenant_id=$2 ORDER BY d.created_at DESC LIMIT $3`, endpointID, tenantID, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*WebhookDelivery, 0)
	for rows.Next() {
		var delivery WebhookDelivery
		if err := rows.Scan(&delivery.ID, &delivery.ChangeVersion, &delivery.EventType, &delivery.ResourceType, &delivery.ResourceID,
			&delivery.Status, &delivery.Attempts, &delivery.ResponseCode, &delivery.LastError, &delivery.CreatedAt, &delivery.UpdatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, &delivery)
	}
	return out, rows.Err()
}

func (s *Service) RetryWebhookDelivery(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `UPDATE storefront_webhook_deliveries d SET status='pending', attempts=0, next_attempt_at=NOW(), last_error='', updated_at=NOW()
		FROM storefront_webhook_endpoints e WHERE d.id=$1 AND d.endpoint_id=e.id AND e.tenant_id=$2 AND d.status='dead'`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return rule("SHOP_WEBHOOK_RETRY", "فقط ارسال ناموفق نهایی قابل تلاش مجدد است")
	}
	return nil
}
