package shop

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type catalogDependencyInfo struct {
	Name     string
	Metadata CatalogMetadata
}

func lockStorefrontCatalogAdmin(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(734662910204)`); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func dependencyRangeCovers(parent, dependency CatalogMetadata) bool {
	if dependency.MinEngineVersion > parent.MinEngineVersion {
		return false
	}
	if parent.MaxEngineVersion == nil {
		return dependency.MaxEngineVersion == nil
	}
	return dependency.MaxEngineVersion == nil || *dependency.MaxEngineVersion >= *parent.MaxEngineVersion
}

func validateCatalogPublication(ctx context.Context, q catalogStateQuerier, kind, ownKey string, metadata CatalogMetadata) error {
	cache := map[string]catalogDependencyInfo{}
	load := func(key string) (catalogDependencyInfo, error) {
		if item, ok := cache[key]; ok {
			return item, nil
		}
		var item catalogDependencyInfo
		err := q.QueryRow(ctx, `SELECT name,min_engine_version,max_engine_version,required_module_keys
			FROM storefront_module_packages WHERE tenant_id IS NULL AND module_key=$1 AND catalog_status='published'`, key).
			Scan(&item.Name, &item.Metadata.MinEngineVersion, &item.Metadata.MaxEngineVersion, &item.Metadata.RequiredModuleKeys)
		if errors.Is(err, pgx.ErrNoRows) {
			return item, apperror.New("SHOP_CATALOG_DEPENDENCY_UNPUBLISHED", "ماژول پیش‌نیاز «"+key+"» هنوز در کتابخانه منتشر نشده است", 422)
		}
		if err != nil {
			return item, apperror.ErrInternal.Wrap(err)
		}
		cache[key] = item
		return item, nil
	}

	state := map[string]uint8{}
	if kind == "modules" {
		state[ownKey] = 1
	}
	discovered := 0
	var visit func(string, CatalogMetadata) error
	visit = func(key string, parent CatalogMetadata) error {
		if state[key] == 1 {
			return apperror.New("SHOP_CATALOG_DEPENDENCY_CYCLE", "وابستگی حلقوی بین ماژول‌های کتابخانه شناسایی شد", 422)
		}
		item, err := load(key)
		if err != nil {
			return err
		}
		if !dependencyRangeCovers(parent, item.Metadata) {
			return apperror.New("SHOP_CATALOG_DEPENDENCY_RANGE", "محدوده نسخه موتور ماژول پیش‌نیاز «"+key+"» تمام محدوده بسته را پوشش نمی‌دهد", 422)
		}
		if state[key] == 2 {
			return nil
		}
		discovered++
		if discovered > maxCatalogDependencyClosure {
			return apperror.New("SHOP_CATALOG_DEPENDENCY_LIMIT", "تعداد پیش‌نیازهای زنجیره‌ای بسته بیش از حد مجاز است", 422)
		}
		state[key] = 1
		for _, dependency := range item.Metadata.RequiredModuleKeys {
			if err := visit(dependency, item.Metadata); err != nil {
				return err
			}
		}
		state[key] = 2
		return nil
	}
	for _, dependency := range metadata.RequiredModuleKeys {
		if err := visit(dependency, metadata); err != nil {
			return err
		}
	}
	return nil
}

func catalogModuleRequiredBy(ctx context.Context, q catalogStateQuerier, moduleKey string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT label FROM (
		SELECT 'قالب «'||name||'»' AS label,name AS sort_name FROM storefront_templates
			WHERE tenant_id IS NULL AND catalog_status='published' AND $1=ANY(required_module_keys)
		UNION ALL
		SELECT 'ماژول «'||name||'»' AS label,name AS sort_name FROM storefront_module_packages
			WHERE tenant_id IS NULL AND catalog_status='published' AND module_key<>$1 AND $1=ANY(required_module_keys)
	) dependencies ORDER BY sort_name`, moduleKey)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var label string
		if err := rows.Scan(&label); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, label)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}
