package shop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	ConnectorScopeCatalogRead   = "catalog:read"
	ConnectorScopeOrdersWrite   = "orders:write"
	ConnectorScopeOrdersRead    = "orders:read"
	ConnectorScopeEventsRead    = "events:read"
	ConnectorScopePaymentsWrite = "payments:write"
)

var connectorScopes = map[string]bool{
	ConnectorScopeCatalogRead:   true,
	ConnectorScopeOrdersWrite:   true,
	ConnectorScopeOrdersRead:    true,
	ConnectorScopeEventsRead:    true,
	ConnectorScopePaymentsWrite: true,
}

type ConnectorKey struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	KeyPrefix      string     `json:"key_prefix"`
	Scopes         []string   `json:"scopes"`
	AllowedOrigins []string   `json:"allowed_origins"`
	LastUsedAt     *time.Time `json:"last_used_at"`
	ExpiresAt      *time.Time `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type CreateConnectorKeyInput struct {
	Name           string     `json:"name"`
	Scopes         []string   `json:"scopes"`
	AllowedOrigins []string   `json:"allowed_origins"`
	ExpiresAt      *time.Time `json:"expires_at"`
}

type CreatedConnectorKey struct {
	*ConnectorKey
	Secret string `json:"secret"`
}

type ConnectorPrincipal struct {
	KeyID          uuid.UUID
	TenantID       uuid.UUID
	Subdomain      string
	Scopes         map[string]bool
	AllowedOrigins map[string]bool
}

func normalizeConnectorScopes(input []string) ([]string, error) {
	seen := make(map[string]bool, len(input))
	for _, raw := range input {
		scope := strings.TrimSpace(strings.ToLower(raw))
		if !connectorScopes[scope] {
			return nil, rule("SHOP_CONNECTOR_SCOPE", "سطح دسترسی کلید اتصال نامعتبر است")
		}
		seen[scope] = true
	}
	if len(seen) == 0 {
		return nil, rule("SHOP_CONNECTOR_SCOPE_REQUIRED", "حداقل یک سطح دسترسی انتخاب کنید")
	}
	out := make([]string, 0, len(seen))
	for scope := range seen {
		out = append(out, scope)
	}
	sort.Strings(out)
	return out, nil
}

func normalizeHTTPSOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Port() != "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", rule("SHOP_CONNECTOR_ORIGIN", "مبدأ مجاز باید فقط به‌شکل https://domain.example باشد")
	}
	host, err := normalizeCustomHostname(u.Hostname())
	if err != nil {
		return "", rule("SHOP_CONNECTOR_ORIGIN", "دامنه مبدأ مجاز معتبر نیست")
	}
	return "https://" + host, nil
}

func (s *Service) normalizeConnectorOrigins(ctx context.Context, tenantID uuid.UUID, input []string) ([]string, error) {
	if len(input) == 0 {
		return []string{}, nil
	}
	var subdomain string
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(subdomain, '') FROM tenants WHERE id=$1`, tenantID).Scan(&subdomain); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	routing, err := s.DomainRoutingSettings(ctx)
	if err != nil {
		return nil, err
	}
	allowedHosts := map[string]bool{}
	if subdomain != "" {
		allowedHosts[strings.ToLower(subdomain)+"."+routing.StorefrontBaseDomain] = true
	}
	rows, err := s.db.Query(ctx, `SELECT hostname FROM storefront_domains WHERE tenant_id=$1 AND status='verified'`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var host string
		if err := rows.Scan(&host); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		allowedHosts[host] = true
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	seen := map[string]bool{}
	for _, raw := range input {
		origin, err := normalizeHTTPSOrigin(raw)
		if err != nil {
			return nil, err
		}
		host := strings.TrimPrefix(origin, "https://")
		if !allowedHosts[host] {
			return nil, rule("SHOP_CONNECTOR_ORIGIN_UNVERIFIED", "مبدأ مجاز باید زیردامنه فروشگاه یا یکی از دامنه‌های اختصاصی تأییدشده باشد")
		}
		seen[origin] = true
	}
	out := make([]string, 0, len(seen))
	for origin := range seen {
		out = append(out, origin)
	}
	sort.Strings(out)
	return out, nil
}

func scanConnectorKey(row pgx.Row) (*ConnectorKey, error) {
	var key ConnectorKey
	err := row.Scan(&key.ID, &key.Name, &key.KeyPrefix, &key.Scopes, &key.AllowedOrigins, &key.LastUsedAt, &key.ExpiresAt, &key.RevokedAt, &key.CreatedAt)
	return &key, err
}

func (s *Service) ListConnectorKeys(ctx context.Context, tenantID uuid.UUID) ([]*ConnectorKey, error) {
	rows, err := s.db.Query(ctx, `SELECT id, name, key_prefix, scopes, allowed_origins, last_used_at, expires_at, revoked_at, created_at
		FROM storefront_connector_keys WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*ConnectorKey, 0)
	for rows.Next() {
		key, err := scanConnectorKey(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, key)
	}
	return out, rows.Err()
}

func (s *Service) CreateConnectorKey(ctx context.Context, tenantID, userID uuid.UUID, input CreateConnectorKeyInput) (*CreatedConnectorKey, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, rule("SHOP_CONNECTOR_NAME", "نام کلید اتصال الزامی و حداکثر ۱۰۰ نویسه است")
	}
	scopes, err := normalizeConnectorScopes(input.Scopes)
	if err != nil {
		return nil, err
	}
	origins, err := s.normalizeConnectorOrigins(ctx, tenantID, input.AllowedOrigins)
	if err != nil {
		return nil, err
	}
	if input.ExpiresAt != nil && !input.ExpiresAt.After(time.Now()) {
		return nil, rule("SHOP_CONNECTOR_EXPIRY", "زمان انقضا باید در آینده باشد")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	id := uuid.New()
	secret := "rks_" + strings.ReplaceAll(id.String()[:8], "-", "") + "_" + hex.EncodeToString(random)
	prefix := secret[:17]
	hash := sha256.Sum256([]byte(secret))
	key, err := scanConnectorKey(s.db.QueryRow(ctx, `INSERT INTO storefront_connector_keys
		(id, tenant_id, name, key_prefix, key_hash, scopes, allowed_origins, expires_at, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, name, key_prefix, scopes, allowed_origins, last_used_at, expires_at, revoked_at, created_at`,
		id, tenantID, name, prefix, hex.EncodeToString(hash[:]), scopes, origins, input.ExpiresAt, userID))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &CreatedConnectorKey{ConnectorKey: key, Secret: secret}, nil
}

func (s *Service) RevokeConnectorKey(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `UPDATE storefront_connector_keys SET revoked_at=COALESCE(revoked_at, NOW()) WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("NOT_FOUND", "کلید اتصال یافت نشد", 404)
	}
	return nil
}

func (s *Service) AuthenticateConnectorKey(ctx context.Context, secret string) (*ConnectorPrincipal, error) {
	secret = strings.TrimSpace(secret)
	if !strings.HasPrefix(secret, "rks_") || len(secret) < 20 {
		return nil, apperror.New("CONNECTOR_UNAUTHORIZED", "کلید اتصال نامعتبر است", 401)
	}
	hash := sha256.Sum256([]byte(secret))
	var p ConnectorPrincipal
	var scopes, origins []string
	err := s.db.QueryRow(ctx, `SELECT k.id, k.tenant_id, COALESCE(t.subdomain, ''), k.scopes, k.allowed_origins
		FROM storefront_connector_keys k JOIN tenants t ON t.id=k.tenant_id
		WHERE k.key_hash=$1 AND k.revoked_at IS NULL AND (k.expires_at IS NULL OR k.expires_at > NOW()) AND t.is_active`,
		hex.EncodeToString(hash[:])).Scan(&p.KeyID, &p.TenantID, &p.Subdomain, &scopes, &origins)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("CONNECTOR_UNAUTHORIZED", "کلید اتصال نامعتبر است", 401)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	p.Scopes = make(map[string]bool, len(scopes))
	for _, scope := range scopes {
		p.Scopes[scope] = true
	}
	p.AllowedOrigins = make(map[string]bool, len(origins))
	for _, origin := range origins {
		p.AllowedOrigins[origin] = true
	}
	_, _ = s.db.Exec(ctx, `UPDATE storefront_connector_keys SET last_used_at=NOW()
		WHERE id=$1 AND (last_used_at IS NULL OR last_used_at < NOW() - INTERVAL '5 minutes')`, p.KeyID)
	return &p, nil
}

type StorefrontChange struct {
	ResourceType string    `json:"resource_type"`
	ResourceID   string    `json:"resource_id"`
	EventType    string    `json:"event_type"`
	Version      int64     `json:"version"`
	OccurredAt   time.Time `json:"occurred_at"`
}

func (s *Service) ChangeCursor(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	var cursor int64
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM storefront_change_feed WHERE tenant_id=$1`, tenantID).Scan(&cursor); err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return cursor, nil
}

func (s *Service) Changes(ctx context.Context, tenantID uuid.UUID, after int64, limit int) ([]*StorefrontChange, int64, error) {
	if after < 0 {
		return nil, after, rule("SHOP_CHANGE_CURSOR", "نشانگر تغییرات نامعتبر است")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(ctx, `SELECT resource_type, resource_id, event_type, version, occurred_at
		FROM storefront_change_feed WHERE tenant_id=$1 AND version>$2 ORDER BY version LIMIT $3`, tenantID, after, limit)
	if err != nil {
		return nil, after, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*StorefrontChange, 0)
	next := after
	for rows.Next() {
		change := &StorefrontChange{}
		if err := rows.Scan(&change.ResourceType, &change.ResourceID, &change.EventType, &change.Version, &change.OccurredAt); err != nil {
			return nil, after, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, change)
		next = change.Version
	}
	if err := rows.Err(); err != nil {
		return nil, after, apperror.ErrInternal.Wrap(err)
	}
	return out, next, nil
}
