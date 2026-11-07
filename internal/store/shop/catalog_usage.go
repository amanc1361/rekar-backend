package shop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type catalogStateQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func lockStorefrontCatalogState(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text,0))`, tenantID.String()); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func catalogVersionRequirements(metadataRaw []byte, fallback []string) []string {
	if len(metadataRaw) == 0 {
		return fallback
	}
	var metadata CatalogMetadata
	if json.Unmarshal(metadataRaw, &metadata) != nil || metadata.RequiredModuleKeys == nil {
		return fallback
	}
	return metadata.RequiredModuleKeys
}

func includesModuleKey(keys []string, target string) bool {
	for _, key := range keys {
		if key == target {
			return true
		}
	}
	return false
}

// moduleRequiredBy reads requirements from the tenant's actually pinned
// template/module versions, so a newer marketplace release cannot incorrectly
// block disabling a dependency that the installed version does not use.
func (s *Service) moduleRequiredBy(ctx context.Context, tenantID uuid.UUID, moduleKey string) ([]string, error) {
	return moduleRequiredByWith(ctx, s.db, tenantID, moduleKey)
}

func moduleRequiredByWith(ctx context.Context, q catalogStateQuerier, tenantID uuid.UUID, moduleKey string) ([]string, error) {
	requiredBy := make([]string, 0)
	var templateName string
	var templateMetadata []byte
	var templateFallback []string
	err := q.QueryRow(ctx, `SELECT t.name,v.catalog_metadata,t.required_module_keys
		FROM storefront_settings s
		JOIN storefront_template_installations i ON i.tenant_id=s.tenant_id
		JOIN storefront_templates t ON t.id=i.template_id AND t.template_key=s.template_key AND t.tenant_id IS NULL
		LEFT JOIN storefront_template_catalog_versions v ON v.id=i.version_id
		WHERE s.tenant_id=$1`, tenantID).Scan(&templateName, &templateMetadata, &templateFallback)
	if err == nil && includesModuleKey(catalogVersionRequirements(templateMetadata, templateFallback), moduleKey) {
		requiredBy = append(requiredBy, "قالب «"+templateName+"»")
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	rows, err := q.Query(ctx, `SELECT p.name,p.module_key,v.catalog_metadata,p.required_module_keys
		FROM storefront_module_installations i
		JOIN storefront_module_packages p ON p.id=i.package_id
		LEFT JOIN storefront_module_catalog_versions v ON v.id=i.version_id
		WHERE i.tenant_id=$1 AND i.enabled AND p.module_key<>$2`, tenantID, moduleKey)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name, key string
		var metadataRaw []byte
		var fallback []string
		if err := rows.Scan(&name, &key, &metadataRaw, &fallback); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if includesModuleKey(catalogVersionRequirements(metadataRaw, fallback), moduleKey) {
			requiredBy = append(requiredBy, "ماژول «"+name+"»")
		}
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return requiredBy, nil
}

func (s *Service) validateModuleCanDisable(ctx context.Context, tenantID uuid.UUID, moduleKey string) error {
	return validateModuleCanDisableWith(ctx, s.db, tenantID, moduleKey)
}

func validateModuleCanDisableWith(ctx context.Context, q catalogStateQuerier, tenantID uuid.UUID, moduleKey string) error {
	requiredBy, err := moduleRequiredByWith(ctx, q, tenantID, moduleKey)
	if err != nil {
		return err
	}
	if len(requiredBy) == 0 {
		return nil
	}
	return apperror.New("SHOP_MODULE_IN_USE", "این ماژول پیش‌نیاز "+strings.Join(requiredBy, " و ")+" است؛ ابتدا بسته وابسته را تغییر دهید یا غیرفعال کنید", 409)
}
