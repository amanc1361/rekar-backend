package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ModulePackage struct {
	SchemaVersion int             `json:"schema_version"`
	Key           string          `json:"key"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Version       int             `json:"version"`
	Slot          string          `json:"slot"`
	Kind          string          `json:"kind"`
	Config        json.RawMessage `json:"config"`
}

type StorefrontModule struct {
	ID                   uuid.UUID      `json:"id"`
	Source               string         `json:"source"`
	Owned                bool           `json:"owned"`
	Enabled              bool           `json:"enabled"`
	SortOrder            int            `json:"sort_order"`
	HasDraft             bool           `json:"has_draft"`
	InstalledVersion     int            `json:"installed_version,omitempty"`
	UpdateAvailable      bool           `json:"update_available"`
	Compatible           bool           `json:"compatible"`
	CompatibilityMessage string         `json:"compatibility_message,omitempty"`
	MissingDependencies  []string       `json:"missing_dependencies,omitempty"`
	RequiredBy           []string       `json:"required_by,omitempty"`
	PublishedAt          *time.Time     `json:"published_at,omitempty"`
	Package              ModulePackage  `json:"package"`
	PublishedPackage     *ModulePackage `json:"published_package,omitempty"`
	CatalogMetadata
}

type ModuleVersion struct {
	ID          uuid.UUID     `json:"id"`
	Revision    int           `json:"revision"`
	PublishedAt time.Time     `json:"published_at"`
	Package     ModulePackage `json:"package"`
}

type AnnouncementConfig struct {
	Text            string `json:"text"`
	Link            string `json:"link"`
	BackgroundColor string `json:"background_color"`
	TextColor       string `json:"text_color"`
}
type BenefitItem struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	Icon  string `json:"icon"`
}
type BenefitsConfig struct {
	Items []BenefitItem `json:"items"`
}
type ContactConfig struct {
	Label string `json:"label"`
	URL   string `json:"url"`
	Icon  string `json:"icon"`
}

var moduleKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)
var safePhoneLink = regexp.MustCompile(`^tel:\+?[0-9]{7,15}$`)

func strictConfig(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if err := d.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("extra json")
	}
	return nil
}

func validateModulePackage(p *ModulePackage) error {
	p.Key = strings.ToLower(strings.TrimSpace(p.Key))
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	if p.SchemaVersion != 1 {
		return rule("SHOP_MODULE_SCHEMA", "نسخه ساختار ماژول پشتیبانی نمی‌شود")
	}
	if !moduleKeyPattern.MatchString(p.Key) {
		return rule("SHOP_MODULE_KEY", "کلید ماژول باید ۲ تا ۶۴ نویسه انگلیسی، عدد یا خط تیره باشد")
	}
	if p.Name == "" || len([]rune(p.Name)) > 100 || len([]rune(p.Description)) > 500 || p.Version < 1 {
		return rule("SHOP_MODULE_METADATA", "مشخصات ماژول معتبر نیست")
	}
	if p.Slot != "before_catalog" && p.Slot != "after_catalog" && p.Slot != "floating" {
		return rule("SHOP_MODULE_SLOT", "محل نمایش ماژول معتبر نیست")
	}
	switch p.Kind {
	case "announcement":
		var c AnnouncementConfig
		if strictConfig(p.Config, &c) != nil {
			return rule("SHOP_MODULE_CONFIG", "تنظیمات نوار اعلان معتبر نیست")
		}
		c.Text = strings.TrimSpace(c.Text)
		if c.Text == "" || len([]rune(c.Text)) > 200 || !templateColorPattern.MatchString(strings.ToLower(c.BackgroundColor)) || !templateColorPattern.MatchString(strings.ToLower(c.TextColor)) {
			return rule("SHOP_MODULE_CONFIG", "متن یا رنگ نوار اعلان معتبر نیست")
		}
		if c.Link != "" && !safeModuleLink(c.Link) {
			return rule("SHOP_MODULE_LINK", "پیوند ماژول باید HTTPS یا مسیر داخلی باشد")
		}
	case "benefits":
		var c BenefitsConfig
		if strictConfig(p.Config, &c) != nil || len(c.Items) < 1 || len(c.Items) > 4 {
			return rule("SHOP_MODULE_CONFIG", "ماژول مزیت‌ها باید ۱ تا ۴ مورد معتبر داشته باشد")
		}
		icons := map[string]bool{"truck": true, "shield": true, "headphones": true, "refresh": true, "star": true}
		for _, item := range c.Items {
			if strings.TrimSpace(item.Title) == "" || len([]rune(item.Title)) > 60 || len([]rune(item.Text)) > 160 || !icons[item.Icon] {
				return rule("SHOP_MODULE_CONFIG", "یکی از مزیت‌های فروشگاه معتبر نیست")
			}
		}
	case "contact":
		var c ContactConfig
		if strictConfig(p.Config, &c) != nil || strings.TrimSpace(c.Label) == "" || len([]rune(c.Label)) > 50 || (c.Icon != "phone" && c.Icon != "message") || !(safePhoneLink.MatchString(c.URL) || safeHTTPSLink(c.URL)) {
			return rule("SHOP_MODULE_CONFIG", "تنظیمات دکمه تماس معتبر نیست")
		}
		if p.Slot != "floating" {
			return rule("SHOP_MODULE_SLOT", "دکمه تماس فقط در محل شناور قابل نمایش است")
		}
	default:
		return rule("SHOP_MODULE_KIND", "نوع ماژول پشتیبانی نمی‌شود")
	}
	return nil
}

func safeHTTPSLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}
func safeModuleLink(s string) bool {
	return strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") || safeHTTPSLink(s)
}

func decodeModulePackage(raw []byte) (*ModulePackage, error) {
	var p ModulePackage
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(&struct{}{}) != io.EOF {
		return nil, rule("SHOP_MODULE_JSON", "فایل ماژول باید یک شیء JSON معتبر باشد")
	}
	if err := validateModulePackage(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

const moduleSelect = `p.id,p.tenant_id,p.source,p.manifest,CASE WHEN p.tenant_id IS NOT NULL THEN p.draft_manifest ELSE NULL END,COALESCE(i.enabled,false),COALESCE(i.sort_order,0),p.published_at,p.catalog_category,p.catalog_tags,p.preview_image_url,p.gallery_image_urls,p.release_notes,p.min_engine_version,p.max_engine_version,p.required_module_keys,p.is_featured`

func scanStorefrontModule(row pgx.Row, tenantID uuid.UUID) (*StorefrontModule, error) {
	var out StorefrontModule
	var owner *uuid.UUID
	var manifest, draft []byte
	if err := row.Scan(&out.ID, &owner, &out.Source, &manifest, &draft, &out.Enabled, &out.SortOrder, &out.PublishedAt,
		&out.Category, &out.Tags, &out.PreviewImageURL, &out.GalleryImageURLs, &out.ReleaseNotes, &out.MinEngineVersion, &out.MaxEngineVersion, &out.RequiredModuleKeys, &out.Featured); err != nil {
		return nil, err
	}
	var published ModulePackage
	if err := json.Unmarshal(manifest, &published); err != nil {
		return nil, err
	}
	out.PublishedPackage = &published
	out.Package = published
	if len(draft) > 0 {
		if err := json.Unmarshal(draft, &out.Package); err != nil {
			return nil, err
		}
		out.HasDraft = true
	}
	out.Owned = owner != nil && *owner == tenantID
	return &out, nil
}

func (s *Service) ListModules(ctx context.Context, tenantID uuid.UUID) ([]StorefrontModule, error) {
	rows, err := s.db.Query(ctx, `SELECT `+moduleSelect+`
	 FROM storefront_module_packages p LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$1
	 WHERE p.tenant_id=$1 OR (p.tenant_id IS NULL AND (p.catalog_status='published' OR i.package_id IS NOT NULL))
	 ORDER BY i.enabled DESC,i.sort_order,p.name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []StorefrontModule{}
	for rows.Next() {
		module, err := scanStorefrontModule(rows, tenantID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err := s.decorateModuleInstallation(ctx, tenantID, module); err != nil {
			return nil, err
		}
		out = append(out, *module)
	}
	return out, rows.Err()
}

func (s *Service) decorateModuleInstallation(ctx context.Context, tenantID uuid.UUID, module *StorefrontModule) error {
	if module.Owned {
		module.Compatible = true
	} else {
		module.Compatible, module.CompatibilityMessage, module.MissingDependencies = s.catalogRequirementStatus(ctx, tenantID, module.CatalogMetadata)
		err := s.db.QueryRow(ctx, `SELECT package_version FROM storefront_module_installations WHERE tenant_id=$1 AND package_id=$2`, tenantID, module.ID).Scan(&module.InstalledVersion)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return apperror.ErrInternal.Wrap(err)
		}
		if err == nil {
			module.UpdateAvailable = module.Package.Version > module.InstalledVersion
		}
	}
	if module.Enabled {
		requiredBy, err := s.moduleRequiredBy(ctx, tenantID, module.Package.Key)
		if err != nil {
			return err
		}
		module.RequiredBy = requiredBy
	}
	return nil
}

func (s *Service) ImportModule(ctx context.Context, tenantID, userID uuid.UUID, raw []byte) (*StorefrontModule, error) {
	p, err := decodeModulePackage(raw)
	if err != nil {
		return nil, err
	}
	var old int
	err = s.db.QueryRow(ctx, `SELECT package_version FROM storefront_module_packages WHERE tenant_id=$1 AND module_key=$2`, tenantID, p.Key).Scan(&old)
	if err == nil && p.Version < old {
		return nil, rule("SHOP_MODULE_DOWNGRADE", "نسخه قدیمی‌تر ماژول قابل نصب نیست")
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	manifest, _ := json.Marshal(p)
	module, err := scanStorefrontModule(s.db.QueryRow(ctx, `INSERT INTO storefront_module_packages(tenant_id,module_key,name,description,package_version,source,manifest,draft_manifest,created_by)
	 VALUES($1,$2,$3,$4,$5,'imported',$6,$6,$7)
	 ON CONFLICT(tenant_id,module_key) WHERE tenant_id IS NOT NULL DO UPDATE SET name=EXCLUDED.name,description=EXCLUDED.description,package_version=EXCLUDED.package_version,draft_manifest=EXCLUDED.draft_manifest,updated_at=NOW(),created_by=EXCLUDED.created_by
	 RETURNING id,tenant_id,source,manifest,draft_manifest,false,0,published_at,catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured`, tenantID, p.Key, p.Name, p.Description, p.Version, manifest, userID), tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return module, nil
}

func (s *Service) SetModuleState(ctx context.Context, tenantID, id uuid.UUID, enabled bool, order int) (*StorefrontModule, error) {
	if order < 0 || order > 100 {
		return nil, rule("SHOP_MODULE_ORDER", "ترتیب نمایش ماژول معتبر نیست")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogState(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	var draft, manifest []byte
	var ownerID *uuid.UUID
	var currentlyEnabled bool
	var meta CatalogMetadata
	if err := tx.QueryRow(ctx, `SELECT p.tenant_id,p.draft_manifest,p.manifest,p.min_engine_version,p.max_engine_version,p.required_module_keys,COALESCE(i.enabled,false) FROM storefront_module_packages p
		LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$2
		WHERE p.id=$1 AND (p.tenant_id=$2 OR (p.tenant_id IS NULL AND (p.catalog_status='published' OR i.package_id IS NOT NULL)))`, id, tenantID).
		Scan(&ownerID, &draft, &manifest, &meta.MinEngineVersion, &meta.MaxEngineVersion, &meta.RequiredModuleKeys, &currentlyEnabled); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_MODULE_NOT_FOUND", "ماژول یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if enabled && len(draft) > 0 {
		return nil, rule("SHOP_MODULE_DRAFT", "پیش‌نویس ماژول را پیش از فعال‌سازی منتشر کنید")
	}
	if enabled && ownerID == nil {
		if err := validateCatalogRequirementsWith(ctx, tx, tenantID, meta); err != nil {
			return nil, err
		}
	}
	if !enabled && currentlyEnabled {
		var pkg ModulePackage
		if err := json.Unmarshal(manifest, &pkg); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err := validateModuleCanDisableWith(ctx, tx, tenantID, pkg.Key); err != nil {
			return nil, err
		}
	}
	var versionID *uuid.UUID
	var packageVersion *int
	var snapshot any
	if ownerID == nil {
		pkg, decodeErr := decodeModulePackage(manifest)
		if decodeErr != nil {
			return nil, apperror.ErrInternal.Wrap(decodeErr)
		}
		packageVersion = &pkg.Version
		snapshot = manifest
		var found uuid.UUID
		if versionErr := tx.QueryRow(ctx, `SELECT id FROM storefront_module_catalog_versions WHERE module_id=$1 ORDER BY revision DESC LIMIT 1`, id).Scan(&found); versionErr == nil {
			versionID = &found
		} else if !errors.Is(versionErr, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(versionErr)
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO storefront_module_installations(tenant_id,package_id,enabled,sort_order,version_id,manifest_snapshot,package_version)
		VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(tenant_id,package_id) DO UPDATE SET enabled=$3,sort_order=$4,
		version_id=CASE WHEN $3 AND $6::jsonb IS NOT NULL THEN $5 ELSE storefront_module_installations.version_id END,
		manifest_snapshot=CASE WHEN $3 THEN COALESCE($6,storefront_module_installations.manifest_snapshot) ELSE storefront_module_installations.manifest_snapshot END,
		package_version=CASE WHEN $3 THEN COALESCE($7,storefront_module_installations.package_version) ELSE storefront_module_installations.package_version END,updated_at=NOW()`, tenantID, id, enabled, order, versionID, snapshot, packageVersion)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	module, err := scanStorefrontModule(s.db.QueryRow(ctx, `SELECT `+moduleSelect+` FROM storefront_module_packages p
	 LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$2 WHERE p.id=$1`, id, tenantID), tenantID)
	if err == nil {
		err = s.decorateModuleInstallation(ctx, tenantID, module)
	}
	return module, err
}

func (s *Service) PublishModule(ctx context.Context, tenantID, userID, id uuid.UUID) (*StorefrontModule, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	var draft []byte
	if err := tx.QueryRow(ctx, `SELECT draft_manifest FROM storefront_module_packages WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, id, tenantID).Scan(&draft); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_MODULE_NOT_FOUND", "ماژول سفارشی یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if len(draft) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE storefront_module_packages SET manifest=$1,draft_manifest=NULL,published_at=NOW(),updated_at=NOW() WHERE id=$2`, draft, id); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_module_versions(module_id,tenant_id,revision,manifest,published_by)
		 SELECT $1,$2,COALESCE(MAX(revision),0)+1,$3,$4 FROM storefront_module_versions WHERE module_id=$1`, id, tenantID, draft, userID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanStorefrontModule(s.db.QueryRow(ctx, `SELECT `+moduleSelect+` FROM storefront_module_packages p
	 LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$2 WHERE p.id=$1`, id, tenantID), tenantID)
}

func (s *Service) ListModuleVersions(ctx context.Context, tenantID, moduleID uuid.UUID) ([]ModuleVersion, error) {
	rows, err := s.db.Query(ctx, `SELECT v.id,v.revision,v.published_at,v.manifest FROM storefront_module_versions v
	 JOIN storefront_module_packages p ON p.id=v.module_id WHERE v.module_id=$1 AND v.tenant_id=$2 AND p.tenant_id=$2 ORDER BY v.revision DESC`, moduleID, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]ModuleVersion, 0)
	for rows.Next() {
		var version ModuleVersion
		var manifest []byte
		if err := rows.Scan(&version.ID, &version.Revision, &version.PublishedAt, &manifest); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err := json.Unmarshal(manifest, &version.Package); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, version)
	}
	return out, rows.Err()
}

func (s *Service) RestoreModuleVersion(ctx context.Context, tenantID, moduleID, versionID uuid.UUID) (*StorefrontModule, error) {
	var manifest []byte
	err := s.db.QueryRow(ctx, `SELECT v.manifest FROM storefront_module_versions v JOIN storefront_module_packages p ON p.id=v.module_id
	 WHERE v.id=$1 AND v.module_id=$2 AND v.tenant_id=$3 AND p.tenant_id=$3`, versionID, moduleID, tenantID).Scan(&manifest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_MODULE_VERSION_NOT_FOUND", "نسخه ماژول یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	pkg, err := decodeModulePackage(manifest)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE storefront_module_packages SET draft_manifest=$1,package_version=$2,name=$3,description=$4,updated_at=NOW()
	 WHERE id=$5 AND tenant_id=$6`, manifest, pkg.Version, pkg.Name, pkg.Description, moduleID, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanStorefrontModule(s.db.QueryRow(ctx, `SELECT `+moduleSelect+` FROM storefront_module_packages p
	 LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$2 WHERE p.id=$1`, moduleID, tenantID), tenantID)
}

func (s *Service) DeleteModule(ctx context.Context, tenantID, id uuid.UUID) error {
	var active bool
	err := s.db.QueryRow(ctx, `SELECT COALESCE(i.enabled,false) FROM storefront_module_packages p LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$2 WHERE p.id=$1 AND p.tenant_id=$2`, id, tenantID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHOP_MODULE_NOT_FOUND", "ماژول سفارشی یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if active {
		return rule("SHOP_MODULE_IN_USE", "ماژول فعال را ابتدا غیرفعال کنید")
	}
	_, err = s.db.Exec(ctx, `DELETE FROM storefront_module_packages WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	return err
}

func (s *Service) publicModules(ctx context.Context, tenantID uuid.UUID) ([]ModulePackage, error) {
	rows, err := s.db.Query(ctx, `SELECT COALESCE(i.manifest_snapshot,p.manifest) FROM storefront_module_installations i JOIN storefront_module_packages p ON p.id=i.package_id WHERE i.tenant_id=$1 AND i.enabled ORDER BY i.sort_order,p.name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModulePackage{}
	for rows.Next() {
		var raw []byte
		var p ModulePackage
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &p) != nil {
			continue
		}
		if validateModulePackage(&p) == nil {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}
