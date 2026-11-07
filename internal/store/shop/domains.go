package shop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const domainVerificationPrefix = "rekar-verification="

var hostnamePattern = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

type txtResolver interface {
	LookupTXT(context.Context, string) ([]string, error)
}

type StorefrontDomain struct {
	ID                uuid.UUID  `json:"id"`
	Hostname          string     `json:"hostname"`
	Status            string     `json:"status"`
	VerificationName  string     `json:"verification_name"`
	VerificationValue string     `json:"verification_value"`
	VerifiedAt        *time.Time `json:"verified_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

type DomainRoutingSettings struct {
	PlatformHosts        []string `json:"platform_hosts"`
	StorefrontBaseDomain string   `json:"storefront_base_domain"`
	CNAMETarget          string   `json:"cname_target"`
}

type HostResolution struct {
	Kind                 string `json:"kind"`
	Subdomain            string `json:"subdomain,omitempty"`
	StorefrontBaseDomain string `json:"storefront_base_domain"`
	CNAMETarget          string `json:"cname_target"`
}

func normalizeCustomHostname(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if strings.Contains(host, "://") || strings.ContainsAny(host, "/?#:@") || net.ParseIP(host) != nil || !hostnamePattern.MatchString(host) {
		return "", rule("SHOP_DOMAIN_INVALID", "دامنه معتبر نیست؛ فقط نام دامنه را بدون http و مسیر وارد کنید")
	}
	return host, nil
}

func (s *Service) DomainRoutingSettings(ctx context.Context) (*DomainRoutingSettings, error) {
	settings := &DomainRoutingSettings{}
	err := s.db.QueryRow(ctx, `SELECT platform_hosts, storefront_base_domain, cname_target FROM storefront_domain_routing_settings WHERE singleton`).Scan(&settings.PlatformHosts, &settings.StorefrontBaseDomain, &settings.CNAMETarget)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return settings, nil
}

func normalizeRoutingSettings(input DomainRoutingSettings) (*DomainRoutingSettings, error) {
	base, err := normalizeCustomHostname(input.StorefrontBaseDomain)
	if err != nil {
		return nil, rule("SHOP_BASE_DOMAIN_INVALID", "دامنه پایه فروشگاه‌ها معتبر نیست")
	}
	cname, err := normalizeCustomHostname(input.CNAMETarget)
	if err != nil {
		return nil, rule("SHOP_CNAME_INVALID", "مقصد CNAME معتبر نیست")
	}
	seen := map[string]bool{}
	hosts := make([]string, 0, len(input.PlatformHosts))
	for _, raw := range input.PlatformHosts {
		host, err := normalizeCustomHostname(raw)
		if err != nil {
			return nil, rule("SHOP_PLATFORM_HOST_INVALID", "یکی از دامنه‌های اصلی پلتفرم معتبر نیست")
		}
		if !seen[host] {
			seen[host] = true
			hosts = append(hosts, host)
		}
	}
	if len(hosts) == 0 {
		return nil, rule("SHOP_PLATFORM_HOST_REQUIRED", "حداقل یک دامنه اصلی پلتفرم لازم است")
	}
	return &DomainRoutingSettings{PlatformHosts: hosts, StorefrontBaseDomain: base, CNAMETarget: cname}, nil
}

func (s *Service) SaveDomainRoutingSettings(ctx context.Context, input DomainRoutingSettings, adminID uuid.UUID) (*DomainRoutingSettings, error) {
	settings, err := normalizeRoutingSettings(input)
	if err != nil {
		return nil, err
	}
	_, err = s.db.Exec(ctx, `UPDATE storefront_domain_routing_settings SET platform_hosts=$1, storefront_base_domain=$2, cname_target=$3, updated_at=NOW(), updated_by=$4 WHERE singleton`, settings.PlatformHosts, settings.StorefrontBaseDomain, settings.CNAMETarget, adminID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return settings, nil
}

func verificationRecord(host, token string) (string, string) {
	return "_rekar-verification." + host, domainVerificationPrefix + token
}

func scanStorefrontDomain(row pgx.Row) (*StorefrontDomain, error) {
	var d StorefrontDomain
	var token string
	if err := row.Scan(&d.ID, &d.Hostname, &d.Status, &token, &d.VerifiedAt, &d.CreatedAt); err != nil {
		return nil, err
	}
	d.VerificationName, d.VerificationValue = verificationRecord(d.Hostname, token)
	return &d, nil
}

func (s *Service) ListDomains(ctx context.Context, tenantID uuid.UUID) ([]*StorefrontDomain, error) {
	rows, err := s.db.Query(ctx, `SELECT id, hostname, status, verification_token, verified_at, created_at FROM storefront_domains WHERE tenant_id = $1 ORDER BY created_at`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*StorefrontDomain, 0)
	for rows.Next() {
		d, err := scanStorefrontDomain(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) CreateDomain(ctx context.Context, tenantID uuid.UUID, raw string) (*StorefrontDomain, error) {
	host, err := normalizeCustomHostname(raw)
	if err != nil {
		return nil, err
	}
	var hasSubdomain bool
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(subdomain, '') <> '' FROM tenants WHERE id = $1`, tenantID).Scan(&hasSubdomain); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if !hasSubdomain {
		return nil, rule("SHOP_SUBDOMAIN_REQUIRED", "ابتدا زیردامنه فروشگاه را تنظیم کنید")
	}
	routing, err := s.DomainRoutingSettings(ctx)
	if err != nil {
		return nil, err
	}
	for _, platformHost := range routing.PlatformHosts {
		if host == platformHost {
			return nil, rule("SHOP_DOMAIN_RESERVED", "این دامنه برای پلتفرم رزرو شده است")
		}
	}
	if host == routing.StorefrontBaseDomain || strings.HasSuffix(host, "."+routing.StorefrontBaseDomain) {
		return nil, rule("SHOP_DOMAIN_RESERVED", "دامنه پایه فروشگاه‌ها قابل ثبت به‌عنوان دامنه اختصاصی نیست")
	}
	tokenBytes := make([]byte, 24)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	d, err := scanStorefrontDomain(s.db.QueryRow(ctx, `INSERT INTO storefront_domains (tenant_id, hostname, verification_token) VALUES ($1, $2, $3) RETURNING id, hostname, status, verification_token, verified_at, created_at`, tenantID, host, hex.EncodeToString(tokenBytes)))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, rule("SHOP_DOMAIN_EXISTS", "این دامنه قبلاً ثبت شده است")
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return d, nil
}

func (s *Service) DeleteDomain(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM storefront_domains WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("NOT_FOUND", "دامنه یافت نشد", 404)
	}
	return nil
}

func (s *Service) VerifyDomain(ctx context.Context, tenantID, id uuid.UUID) (*StorefrontDomain, error) {
	d, err := scanStorefrontDomain(s.db.QueryRow(ctx, `SELECT id, hostname, status, verification_token, verified_at, created_at FROM storefront_domains WHERE id = $1 AND tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "دامنه یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if d.Status == "verified" {
		return d, nil
	}
	records, lookupErr := s.resolver.LookupTXT(ctx, d.VerificationName)
	if lookupErr != nil {
		return nil, rule("SHOP_DOMAIN_DNS", "رکورد TXT هنوز در DNS قابل مشاهده نیست")
	}
	found := false
	for _, record := range records {
		if strings.TrimSpace(record) == d.VerificationValue {
			found = true
			break
		}
	}
	if !found {
		return nil, rule("SHOP_DOMAIN_NOT_VERIFIED", "مقدار رکورد TXT با مقدار اعلام‌شده مطابقت ندارد")
	}
	return scanStorefrontDomain(s.db.QueryRow(ctx, `UPDATE storefront_domains SET status = 'verified', verified_at = NOW(), updated_at = NOW() WHERE id = $1 AND tenant_id = $2 RETURNING id, hostname, status, verification_token, verified_at, created_at`, id, tenantID))
}

func (s *Service) ResolveDomain(ctx context.Context, raw string) (string, error) {
	host, err := normalizeCustomHostname(raw)
	if err != nil {
		return "", errShopNotFound
	}
	var subdomain string
	err = s.db.QueryRow(ctx, `SELECT t.subdomain FROM storefront_domains d JOIN tenants t ON t.id = d.tenant_id AND t.is_active JOIN storefront_settings ss ON ss.tenant_id = t.id AND ss.is_enabled WHERE d.hostname = $1 AND d.status = 'verified' AND t.subdomain IS NOT NULL`, host).Scan(&subdomain)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errShopNotFound
	}
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return subdomain, nil
}

func (s *Service) ResolveHost(ctx context.Context, raw string) (*HostResolution, error) {
	host, err := normalizeCustomHostname(raw)
	if err != nil {
		return nil, errShopNotFound
	}
	routing, err := s.DomainRoutingSettings(ctx)
	if err != nil {
		return nil, err
	}
	result := &HostResolution{StorefrontBaseDomain: routing.StorefrontBaseDomain, CNAMETarget: routing.CNAMETarget}
	for _, platformHost := range routing.PlatformHosts {
		if host == platformHost {
			result.Kind = "platform"
			return result, nil
		}
	}
	if strings.HasSuffix(host, "."+routing.StorefrontBaseDomain) {
		sub := strings.TrimSuffix(host, "."+routing.StorefrontBaseDomain)
		if sub == "" || strings.Contains(sub, ".") {
			return nil, errShopNotFound
		}
		var exists bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tenants t JOIN storefront_settings ss ON ss.tenant_id = t.id WHERE lower(t.subdomain) = lower($1) AND t.is_active AND ss.is_enabled)`, sub).Scan(&exists); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if !exists {
			return nil, errShopNotFound
		}
		result.Kind, result.Subdomain = "storefront", sub
		return result, nil
	}
	sub, err := s.ResolveDomain(ctx, host)
	if err != nil {
		return nil, err
	}
	result.Kind, result.Subdomain = "storefront", sub
	return result, nil
}
