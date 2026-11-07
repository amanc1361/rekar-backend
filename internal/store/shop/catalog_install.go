package shop

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const maxCatalogDependencyClosure = 25

type CatalogInstallResult struct {
	Kind                  string              `json:"kind"`
	InstalledDependencies []string            `json:"installed_dependencies"`
	Template              *StorefrontTemplate `json:"template,omitempty"`
	Module                *StorefrontModule   `json:"module,omitempty"`
}

type catalogModuleInstall struct {
	ID       uuid.UUID
	Package  ModulePackage
	Manifest []byte
	Metadata CatalogMetadata
}

// InstallMarketplaceCatalogItem installs all missing central-module dependencies
// and the requested latest package in one transaction. A failed dependency leaves
// the tenant's active storefront unchanged.
func (s *Service) InstallMarketplaceCatalogItem(ctx context.Context, tenantID, id uuid.UUID, kind string) (*CatalogInstallResult, error) {
	var targetManifest []byte
	var targetMeta CatalogMetadata
	var targetKey string
	var targetModule *catalogModuleInstall
	switch kind {
	case "templates":
		if err := s.db.QueryRow(ctx, `SELECT template_key,manifest,min_engine_version,max_engine_version,required_module_keys
			FROM storefront_templates WHERE id=$1 AND tenant_id IS NULL AND catalog_status='published'`, id).
			Scan(&targetKey, &targetManifest, &targetMeta.MinEngineVersion, &targetMeta.MaxEngineVersion, &targetMeta.RequiredModuleKeys); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SHOP_CATALOG_NOT_FOUND", "قالب کتابخانه یافت نشد", 404)
		} else if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if _, err := decodeTemplatePackage(targetManifest); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	case "modules":
		var module catalogModuleInstall
		if err := s.db.QueryRow(ctx, `SELECT id,module_key,manifest,min_engine_version,max_engine_version,required_module_keys
			FROM storefront_module_packages WHERE id=$1 AND tenant_id IS NULL AND catalog_status='published'`, id).
			Scan(&module.ID, &targetKey, &module.Manifest, &module.Metadata.MinEngineVersion, &module.Metadata.MaxEngineVersion, &module.Metadata.RequiredModuleKeys); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("SHOP_CATALOG_NOT_FOUND", "ماژول کتابخانه یافت نشد", 404)
		} else if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		pkg, err := decodeModulePackage(module.Manifest)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		module.Package = *pkg
		targetManifest, targetMeta, targetModule = module.Manifest, module.Metadata, &module
	default:
		return nil, apperror.ErrInvalidID
	}
	if err := validateCatalogEngine(targetMeta); err != nil {
		return nil, err
	}

	enabledRows, err := s.db.Query(ctx, `SELECT p.module_key FROM storefront_module_installations i
		JOIN storefront_module_packages p ON p.id=i.package_id WHERE i.tenant_id=$1 AND i.enabled`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	enabled := map[string]bool{}
	for enabledRows.Next() {
		var key string
		if err := enabledRows.Scan(&key); err != nil {
			enabledRows.Close()
			return nil, apperror.ErrInternal.Wrap(err)
		}
		enabled[key] = true
	}
	if err := enabledRows.Err(); err != nil {
		enabledRows.Close()
		return nil, apperror.ErrInternal.Wrap(err)
	}
	enabledRows.Close()

	state := map[string]uint8{}
	if kind == "modules" {
		state[targetKey] = 1
	}
	resolved := make([]catalogModuleInstall, 0)
	discovered := 0
	var resolve func(string) error
	resolve = func(key string) error {
		if enabled[key] {
			return nil
		}
		switch state[key] {
		case 1:
			return apperror.New("SHOP_CATALOG_DEPENDENCY_CYCLE", "وابستگی حلقوی بین ماژول‌های فروشگاه شناسایی شد", 422)
		case 2:
			return nil
		}
		discovered++
		if discovered > maxCatalogDependencyClosure {
			return apperror.New("SHOP_CATALOG_DEPENDENCY_LIMIT", "تعداد پیش‌نیازهای زنجیره‌ای بسته بیش از حد مجاز است", 422)
		}
		state[key] = 1
		var module catalogModuleInstall
		if err := s.db.QueryRow(ctx, `SELECT id,manifest,min_engine_version,max_engine_version,required_module_keys
			FROM storefront_module_packages WHERE tenant_id IS NULL AND module_key=$1 AND catalog_status='published'`, key).
			Scan(&module.ID, &module.Manifest, &module.Metadata.MinEngineVersion, &module.Metadata.MaxEngineVersion, &module.Metadata.RequiredModuleKeys); errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SHOP_CATALOG_DEPENDENCY_NOT_FOUND", "ماژول پیش‌نیاز «"+key+"» در کتابخانه منتشر نشده است", 422)
		} else if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		pkg, err := decodeModulePackage(module.Manifest)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		module.Package = *pkg
		if err := validateCatalogEngine(module.Metadata); err != nil {
			return err
		}
		for _, dependency := range module.Metadata.RequiredModuleKeys {
			if err := resolve(dependency); err != nil {
				return err
			}
		}
		state[key] = 2
		resolved = append(resolved, module)
		return nil
	}
	for _, dependency := range targetMeta.RequiredModuleKeys {
		if err := resolve(dependency); err != nil {
			return nil, err
		}
	}
	if kind == "modules" {
		state[targetKey] = 2
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogState(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	var nextOrder int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order),-1)+1 FROM storefront_module_installations WHERE tenant_id=$1`, tenantID).Scan(&nextOrder); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if nextOrder > 100 {
		nextOrder = 100
	}
	installedKeys := make([]string, 0, len(resolved))
	for _, dependency := range resolved {
		if err := installCatalogModuleTx(ctx, tx, tenantID, dependency, nextOrder, false); err != nil {
			return nil, err
		}
		installedKeys = append(installedKeys, dependency.Package.Key)
		if nextOrder < 100 {
			nextOrder++
		}
	}
	if err := validateCatalogRequirementsWith(ctx, tx, tenantID, targetMeta); err != nil {
		return nil, err
	}
	if kind == "modules" {
		if err := installCatalogModuleTx(ctx, tx, tenantID, *targetModule, nextOrder, true); err != nil {
			return nil, err
		}
	} else {
		pkg, _ := decodeTemplatePackage(targetManifest)
		var versionID *uuid.UUID
		var found uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM storefront_template_catalog_versions WHERE template_id=$1 ORDER BY revision DESC LIMIT 1`, id).Scan(&found); err == nil {
			versionID = &found
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_template_installations(tenant_id,template_id,version_id,manifest_snapshot,package_version)
			VALUES($1,$2,$3,$4,$5) ON CONFLICT(tenant_id) DO UPDATE SET template_id=$2,version_id=$3,manifest_snapshot=$4,package_version=$5,updated_at=NOW()`, tenantID, id, versionID, targetManifest, pkg.Version); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_settings(tenant_id,template_key,theme_color) VALUES($1,$2,$3)
			ON CONFLICT(tenant_id) DO UPDATE SET template_key=$2,theme_color=$3,updated_at=NOW()`, tenantID, pkg.Key, pkg.Design.AccentColor); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	result := &CatalogInstallResult{Kind: kind, InstalledDependencies: installedKeys}
	if kind == "templates" {
		items, err := s.ListTemplates(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.ID == id {
				result.Template = item
				break
			}
		}
	} else {
		items, err := s.ListModules(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		for index := range items {
			if items[index].ID == id {
				result.Module = &items[index]
				break
			}
		}
	}
	return result, nil
}

func validateCatalogEngine(meta CatalogMetadata) error {
	if meta.MinEngineVersion > storefrontEngineVersion {
		return apperror.New("SHOP_CATALOG_INCOMPATIBLE", "یکی از بسته‌ها به نسخه جدیدتر موتور فروشگاه نیاز دارد", 422)
	}
	if meta.MaxEngineVersion != nil && storefrontEngineVersion > *meta.MaxEngineVersion {
		return apperror.New("SHOP_CATALOG_INCOMPATIBLE", "یکی از بسته‌ها با نسخه فعلی موتور فروشگاه سازگار نیست", 422)
	}
	return nil
}

func installCatalogModuleTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module catalogModuleInstall, order int, forceLatest bool) error {
	var versionID *uuid.UUID
	var found uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM storefront_module_catalog_versions WHERE module_id=$1 ORDER BY revision DESC LIMIT 1`, module.ID).Scan(&found); err == nil {
		versionID = &found
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return apperror.ErrInternal.Wrap(err)
	}
	if forceLatest {
		_, err := tx.Exec(ctx, `INSERT INTO storefront_module_installations(tenant_id,package_id,enabled,sort_order,version_id,manifest_snapshot,package_version)
			VALUES($1,$2,true,$3,$4,$5,$6) ON CONFLICT(tenant_id,package_id) DO UPDATE SET enabled=true,version_id=$4,manifest_snapshot=$5,package_version=$6,updated_at=NOW()`,
			tenantID, module.ID, order, versionID, module.Manifest, module.Package.Version)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO storefront_module_installations(tenant_id,package_id,enabled,sort_order,version_id,manifest_snapshot,package_version)
		VALUES($1,$2,true,$3,$4,$5,$6) ON CONFLICT(tenant_id,package_id) DO UPDATE SET enabled=true,
		version_id=COALESCE(storefront_module_installations.version_id,$4),manifest_snapshot=COALESCE(storefront_module_installations.manifest_snapshot,$5),
		package_version=COALESCE(storefront_module_installations.package_version,$6),updated_at=NOW()`,
		tenantID, module.ID, order, versionID, module.Manifest, module.Package.Version)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
