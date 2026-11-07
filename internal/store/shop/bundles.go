package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const storefrontBundleKind = "rekar-storefront-bundle"

type StorefrontBundle struct {
	SchemaVersion int               `json:"schema_version"`
	Kind          string            `json:"kind"`
	Name          string            `json:"name"`
	ExportedAt    time.Time         `json:"exported_at"`
	Templates     []TemplatePackage `json:"templates"`
	Pages         []PagePackage     `json:"pages"`
	Modules       []ModulePackage   `json:"modules"`
}

type BundleImportResult struct {
	Templates int `json:"templates"`
	Pages     int `json:"pages"`
	Modules   int `json:"modules"`
	Media     int `json:"media,omitempty"`
}

type BundlePreviewItem struct {
	Kind            string `json:"kind"`
	Key             string `json:"key"`
	Name            string `json:"name"`
	Action          string `json:"action"`
	IncomingVersion *int   `json:"incoming_version,omitempty"`
	CurrentVersion  *int   `json:"current_version,omitempty"`
	HasLocalDraft   bool   `json:"has_local_draft"`
	Reason          string `json:"reason,omitempty"`
}

type BundlePreview struct {
	SafeToImport   bool                `json:"safe_to_import"`
	Creates        int                 `json:"creates"`
	Updates        int                 `json:"updates"`
	Unchanged      int                 `json:"unchanged"`
	Conflicts      int                 `json:"conflicts"`
	MediaCreates   int                 `json:"media_creates"`
	MediaUnchanged int                 `json:"media_unchanged"`
	Items          []BundlePreviewItem `json:"items"`
}

type bundleQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func decodeStorefrontBundle(raw []byte) (*StorefrontBundle, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var bundle StorefrontBundle
	if err := decoder.Decode(&bundle); err != nil {
		return nil, rule("SHOP_BUNDLE_JSON", "ساختار بسته فروشگاه معتبر نیست")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, rule("SHOP_BUNDLE_JSON", "فایل بسته فقط باید یک شیء JSON داشته باشد")
	}
	bundle.Name = strings.TrimSpace(bundle.Name)
	if bundle.SchemaVersion != 1 || bundle.Kind != storefrontBundleKind || len([]rune(bundle.Name)) > 160 {
		return nil, rule("SHOP_BUNDLE_SCHEMA", "نوع یا نسخه بسته فروشگاه پشتیبانی نمی‌شود")
	}
	if len(bundle.Templates) > 20 || len(bundle.Pages) > 100 || len(bundle.Modules) > 50 {
		return nil, rule("SHOP_BUNDLE_LIMIT", "تعداد اجزای بسته فروشگاه بیش از حد مجاز است")
	}
	templateKeys := map[string]bool{}
	for i := range bundle.Templates {
		if err := validateTemplatePackage(&bundle.Templates[i]); err != nil {
			return nil, err
		}
		if templateKeys[bundle.Templates[i].Key] {
			return nil, rule("SHOP_BUNDLE_DUPLICATE", "کلید قالب تکراری در بسته وجود دارد")
		}
		templateKeys[bundle.Templates[i].Key] = true
	}
	pageSlugs := map[string]bool{}
	for i := range bundle.Pages {
		if err := validatePagePackage(&bundle.Pages[i]); err != nil {
			return nil, err
		}
		if pageSlugs[bundle.Pages[i].Slug] {
			return nil, rule("SHOP_BUNDLE_DUPLICATE", "شناسه صفحه تکراری در بسته وجود دارد")
		}
		pageSlugs[bundle.Pages[i].Slug] = true
	}
	moduleKeys := map[string]bool{}
	for i := range bundle.Modules {
		if err := validateModulePackage(&bundle.Modules[i]); err != nil {
			return nil, err
		}
		if moduleKeys[bundle.Modules[i].Key] {
			return nil, rule("SHOP_BUNDLE_DUPLICATE", "کلید ماژول تکراری در بسته وجود دارد")
		}
		moduleKeys[bundle.Modules[i].Key] = true
	}
	return &bundle, nil
}

func (s *Service) ExportBundle(ctx context.Context, tenantID uuid.UUID) (*StorefrontBundle, error) {
	settings, err := s.Settings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	templates, err := s.ListTemplates(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	pages, err := s.ListPages(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	modules, err := s.ListModules(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	bundle := &StorefrontBundle{
		SchemaVersion: 1,
		Kind:          storefrontBundleKind,
		Name:          settings.DisplayName,
		ExportedAt:    time.Now().UTC(),
		Templates:     make([]TemplatePackage, 0),
		Pages:         make([]PagePackage, 0, len(pages)),
		Modules:       make([]ModulePackage, 0),
	}
	for _, template := range templates {
		if template.Owned {
			bundle.Templates = append(bundle.Templates, template.Package)
		}
	}
	for _, page := range pages {
		bundle.Pages = append(bundle.Pages, page.Package)
	}
	for _, module := range modules {
		if module.Owned {
			bundle.Modules = append(bundle.Modules, module.Package)
		}
	}
	return bundle, nil
}

func jsonDocumentsEqual(left, right []byte) bool {
	var leftValue, rightValue any
	if json.Unmarshal(left, &leftValue) != nil || json.Unmarshal(right, &rightValue) != nil {
		return false
	}
	return reflect.DeepEqual(leftValue, rightValue)
}

func addBundlePreviewItem(preview *BundlePreview, item BundlePreviewItem) {
	preview.Items = append(preview.Items, item)
	switch item.Action {
	case "create":
		preview.Creates++
	case "update":
		preview.Updates++
	case "unchanged":
		preview.Unchanged++
	case "conflict":
		preview.Conflicts++
	}
}

func bundleVersion(value int) *int { return &value }

func buildBundlePreview(ctx context.Context, q bundleQuerier, tenantID uuid.UUID, bundle *StorefrontBundle) (*BundlePreview, error) {
	preview := &BundlePreview{SafeToImport: true, Items: make([]BundlePreviewItem, 0, len(bundle.Templates)+len(bundle.Pages)+len(bundle.Modules))}
	for _, pkg := range bundle.Templates {
		incoming, _ := json.Marshal(pkg)
		item := BundlePreviewItem{Kind: "template", Key: pkg.Key, Name: pkg.Name, IncomingVersion: bundleVersion(pkg.Version), Action: "create"}
		var current []byte
		var version int
		err := q.QueryRow(ctx, `SELECT package_version,COALESCE(draft_manifest,manifest),draft_manifest IS NOT NULL
			FROM storefront_templates WHERE tenant_id=$1 AND template_key=$2`, tenantID, pkg.Key).Scan(&version, &current, &item.HasLocalDraft)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err == nil {
			item.CurrentVersion = bundleVersion(version)
			switch {
			case pkg.Version < version:
				item.Action, item.Reason = "conflict", "نسخه بسته از نسخه نصب‌شده قدیمی‌تر است"
			case pkg.Version == version && !jsonDocumentsEqual(incoming, current):
				item.Action, item.Reason = "conflict", "محتوا با همین شماره نسخه متفاوت است"
			case pkg.Version == version:
				item.Action = "unchanged"
			default:
				item.Action = "update"
			}
		}
		addBundlePreviewItem(preview, item)
	}
	for _, pkg := range bundle.Pages {
		incoming, _ := json.Marshal(pkg)
		item := BundlePreviewItem{Kind: "page", Key: pkg.Slug, Name: pkg.Title, Action: "create"}
		var current []byte
		err := q.QueryRow(ctx, `SELECT COALESCE(draft_manifest,published_manifest),draft_manifest IS NOT NULL
			FROM storefront_pages WHERE tenant_id=$1 AND slug=$2`, tenantID, pkg.Slug).Scan(&current, &item.HasLocalDraft)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err == nil {
			if jsonDocumentsEqual(incoming, current) {
				item.Action = "unchanged"
			} else {
				item.Action = "update"
			}
		}
		addBundlePreviewItem(preview, item)
	}
	for _, pkg := range bundle.Modules {
		incoming, _ := json.Marshal(pkg)
		item := BundlePreviewItem{Kind: "module", Key: pkg.Key, Name: pkg.Name, IncomingVersion: bundleVersion(pkg.Version), Action: "create"}
		var current []byte
		var version int
		err := q.QueryRow(ctx, `SELECT package_version,COALESCE(draft_manifest,manifest),draft_manifest IS NOT NULL
			FROM storefront_module_packages WHERE tenant_id=$1 AND module_key=$2`, tenantID, pkg.Key).Scan(&version, &current, &item.HasLocalDraft)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err == nil {
			item.CurrentVersion = bundleVersion(version)
			switch {
			case pkg.Version < version:
				item.Action, item.Reason = "conflict", "نسخه بسته از نسخه نصب‌شده قدیمی‌تر است"
			case pkg.Version == version && !jsonDocumentsEqual(incoming, current):
				item.Action, item.Reason = "conflict", "محتوا با همین شماره نسخه متفاوت است"
			case pkg.Version == version:
				item.Action = "unchanged"
			default:
				item.Action = "update"
			}
		}
		addBundlePreviewItem(preview, item)
	}
	preview.SafeToImport = preview.Conflicts == 0
	return preview, nil
}

func (s *Service) PreviewBundle(ctx context.Context, tenantID uuid.UUID, raw []byte) (*BundlePreview, error) {
	bundle, err := decodeStorefrontBundle(raw)
	if err != nil {
		return nil, err
	}
	return buildBundlePreview(ctx, s.db, tenantID, bundle)
}

func (s *Service) ImportBundle(ctx context.Context, tenantID, userID uuid.UUID, raw []byte) (*BundleImportResult, error) {
	bundle, err := decodeStorefrontBundle(raw)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	result, err := importBundleTx(ctx, tx, tenantID, userID, bundle)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return result, nil
}

func importBundleTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, bundle *StorefrontBundle) (*BundleImportResult, error) {
	preview, err := buildBundlePreview(ctx, tx, tenantID, bundle)
	if err != nil {
		return nil, err
	}
	if !preview.SafeToImport {
		return nil, rule("SHOP_BUNDLE_CONFLICT", "بسته با نسخه‌های فعلی فروشگاه تعارض دارد؛ ابتدا پیش‌نمایش را بررسی کنید")
	}
	actions := make(map[string]string, len(preview.Items))
	for _, item := range preview.Items {
		actions[item.Kind+"\x00"+item.Key] = item.Action
	}
	result := &BundleImportResult{}
	for _, pkg := range bundle.Templates {
		if actions["template\x00"+pkg.Key] == "unchanged" {
			continue
		}
		manifest, _ := json.Marshal(pkg)
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_templates
			(tenant_id,template_key,name,description,package_version,source,manifest,draft_manifest,created_by)
			VALUES($1,$2,$3,$4,$5,'imported',$6,$6,$7)
			ON CONFLICT(tenant_id,template_key) WHERE tenant_id IS NOT NULL DO UPDATE SET
			name=EXCLUDED.name,description=EXCLUDED.description,package_version=EXCLUDED.package_version,
			draft_manifest=EXCLUDED.draft_manifest,updated_at=NOW(),created_by=EXCLUDED.created_by`,
			tenantID, pkg.Key, pkg.Name, pkg.Description, pkg.Version, manifest, userID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result.Templates++
	}
	for _, pkg := range bundle.Pages {
		if actions["page\x00"+pkg.Slug] == "unchanged" {
			continue
		}
		manifest, _ := json.Marshal(pkg)
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_pages
			(tenant_id,slug,title,published_manifest,draft_manifest,created_by) VALUES($1,$2,$3,$4,$4,$5)
			ON CONFLICT(tenant_id,slug) DO UPDATE SET title=EXCLUDED.title,draft_manifest=EXCLUDED.draft_manifest,updated_at=NOW()`,
			tenantID, pkg.Slug, pkg.Title, manifest, userID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result.Pages++
	}
	for _, pkg := range bundle.Modules {
		if actions["module\x00"+pkg.Key] == "unchanged" {
			continue
		}
		manifest, _ := json.Marshal(pkg)
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_module_packages
			(tenant_id,module_key,name,description,package_version,source,manifest,draft_manifest,created_by)
			VALUES($1,$2,$3,$4,$5,'imported',$6,$6,$7)
			ON CONFLICT(tenant_id,module_key) WHERE tenant_id IS NOT NULL DO UPDATE SET
			name=EXCLUDED.name,description=EXCLUDED.description,package_version=EXCLUDED.package_version,
			draft_manifest=EXCLUDED.draft_manifest,updated_at=NOW(),created_by=EXCLUDED.created_by`,
			tenantID, pkg.Key, pkg.Name, pkg.Description, pkg.Version, manifest, userID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result.Modules++
	}
	return result, nil
}
