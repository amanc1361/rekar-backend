package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

var (
	templateKeyPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
	templateColorPattern    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	templateFragmentPattern = regexp.MustCompile(`^#[a-zA-Z][a-zA-Z0-9_-]*$`)
)

var builtinTemplateKeys = map[string]bool{
	"classic": true, "minimal": true, "showcase": true,
	"sonora": true, "stride": true, "raivaan": true, "taropood": true,
	"partov": true, "roshan": true, "chaarchob": true,
}

func safeTemplateLink(value string) bool {
	return templateFragmentPattern.MatchString(value) || safeModuleLink(value)
}

type TemplateDesign struct {
	Layout          string `json:"layout"`
	Density         string `json:"density"`
	Radius          string `json:"radius"`
	Header          string `json:"header"`
	Card            string `json:"card"`
	ImageRatio      string `json:"image_ratio"`
	AccentColor     string `json:"accent_color"`
	BackgroundColor string `json:"background_color,omitempty"`
	TextColor       string `json:"text_color,omitempty"`
	Font            string `json:"font,omitempty"`
	HeaderLayout    string `json:"header_layout,omitempty"`
	FooterLayout    string `json:"footer_layout,omitempty"`
	ContentWidth    string `json:"content_width,omitempty"`
	ProductLayout   string `json:"product_layout,omitempty"`
	CategoryLayout  string `json:"category_layout,omitempty"`
}

type TemplateSection struct {
	ID       string                   `json:"id"`
	Kind     string                   `json:"kind,omitempty"`
	Variant  string                   `json:"variant,omitempty"`
	Enabled  bool                     `json:"enabled"`
	Order    int                      `json:"order"`
	Settings *TemplateSectionSettings `json:"settings,omitempty"`
}

type TemplateSectionSettings struct {
	Title      string                `json:"title,omitempty"`
	Subtitle   string                `json:"subtitle,omitempty"`
	CTALabel   string                `json:"cta_label,omitempty"`
	CTAURL     string                `json:"cta_url,omitempty"`
	ImageURL   string                `json:"image_url,omitempty"`
	CategoryID string                `json:"category_id,omitempty"`
	Items      []TemplateSectionItem `json:"items,omitempty"`
}

type TemplateSectionItem struct {
	CategoryID string `json:"category_id,omitempty"`
	Title      string `json:"title"`
	Text       string `json:"text,omitempty"`
	ImageURL   string `json:"image_url,omitempty"`
	URL        string `json:"url,omitempty"`
}

type TemplatePackage struct {
	SchemaVersion int               `json:"schema_version"`
	Key           string            `json:"key"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Version       int               `json:"version"`
	Design        TemplateDesign    `json:"design"`
	Sections      []TemplateSection `json:"sections"`
}

type StorefrontTemplate struct {
	ID                   uuid.UUID        `json:"id"`
	Source               string           `json:"source"`
	Owned                bool             `json:"owned"`
	CreatedAt            time.Time        `json:"created_at"`
	PublishedAt          *time.Time       `json:"published_at,omitempty"`
	HasDraft             bool             `json:"has_draft"`
	InstalledVersion     int              `json:"installed_version,omitempty"`
	UpdateAvailable      bool             `json:"update_available"`
	Compatible           bool             `json:"compatible"`
	CompatibilityMessage string           `json:"compatibility_message,omitempty"`
	MissingDependencies  []string         `json:"missing_dependencies,omitempty"`
	Package              TemplatePackage  `json:"package"`
	PublishedPackage     *TemplatePackage `json:"published_package,omitempty"`
	CatalogMetadata
}

type TemplateVersion struct {
	ID          uuid.UUID       `json:"id"`
	Revision    int             `json:"revision"`
	PublishedAt time.Time       `json:"published_at"`
	Package     TemplatePackage `json:"package"`
}

func decodeTemplatePackage(raw []byte) (*TemplatePackage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var pkg TemplatePackage
	if err := decoder.Decode(&pkg); err != nil {
		return nil, rule("SHOP_TEMPLATE_PACKAGE", "ساختار فایل قالب معتبر نیست")
	}
	if decoder.Decode(&struct{}{}) == nil {
		return nil, rule("SHOP_TEMPLATE_PACKAGE", "فایل قالب فقط باید یک شیء JSON داشته باشد")
	}
	if err := validateTemplatePackage(&pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

func validateTemplatePackage(pkg *TemplatePackage) error {
	pkg.Key = strings.ToLower(strings.TrimSpace(pkg.Key))
	pkg.Name = strings.TrimSpace(pkg.Name)
	pkg.Description = strings.TrimSpace(pkg.Description)
	pkg.Design.AccentColor = strings.ToLower(strings.TrimSpace(pkg.Design.AccentColor))
	if pkg.SchemaVersion != 1 && pkg.SchemaVersion != 2 {
		return rule("SHOP_TEMPLATE_SCHEMA", "نسخه ساختار قالب پشتیبانی نمی‌شود")
	}
	if !templateKeyPattern.MatchString(pkg.Key) || builtinTemplateKeys[pkg.Key] {
		return rule("SHOP_TEMPLATE_KEY", "کلید قالب باید ۲ تا ۶۴ نویسه انگلیسی، عدد یا خط تیره باشد و با قالب‌های سیستمی تداخل نداشته باشد")
	}
	if pkg.Name == "" || len([]rune(pkg.Name)) > 100 || len([]rune(pkg.Description)) > 500 || pkg.Version <= 0 {
		return rule("SHOP_TEMPLATE_METADATA", "نام، توضیحات یا نسخه قالب معتبر نیست")
	}
	allowed := func(value string, values ...string) bool {
		for _, candidate := range values {
			if value == candidate {
				return true
			}
		}
		return false
	}
	if !allowed(pkg.Design.Layout, "classic", "minimal", "showcase", "sonora", "stride", "raivaan", "taropood", "partov", "roshan", "chaarchob") ||
		!allowed(pkg.Design.Density, "compact", "comfortable", "spacious") ||
		!allowed(pkg.Design.Radius, "none", "sm", "md", "lg", "xl") ||
		!allowed(pkg.Design.Header, "solid", "glass") ||
		!allowed(pkg.Design.Card, "bordered", "flat", "elevated") ||
		!allowed(pkg.Design.ImageRatio, "square", "portrait", "landscape") ||
		!templateColorPattern.MatchString(pkg.Design.AccentColor) {
		return rule("SHOP_TEMPLATE_DESIGN", "تنظیمات ظاهری قالب معتبر نیست")
	}
	if (pkg.Design.BackgroundColor != "" && !templateColorPattern.MatchString(pkg.Design.BackgroundColor)) ||
		(pkg.Design.TextColor != "" && !templateColorPattern.MatchString(pkg.Design.TextColor)) {
		return rule("SHOP_TEMPLATE_DESIGN", "رنگ زمینه یا متن معتبر نیست")
	}
	for _, option := range []struct {
		value   string
		choices []string
	}{
		{pkg.Design.Font, []string{"system", "vazir"}},
		{pkg.Design.HeaderLayout, []string{"inline", "centered", "stacked"}},
		{pkg.Design.FooterLayout, []string{"columns", "minimal"}},
		{pkg.Design.ContentWidth, []string{"standard", "wide"}},
		{pkg.Design.ProductLayout, []string{"balanced", "gallery", "editorial"}},
		{pkg.Design.CategoryLayout, []string{"cards", "list"}},
	} {
		if option.value != "" && !allowed(option.value, option.choices...) {
			return rule("SHOP_TEMPLATE_DESIGN", "گزینه طراحی پشتیبانی نمی‌شود")
		}
	}
	maxSections := 10
	if pkg.SchemaVersion == 2 {
		maxSections = 30
	}
	if len(pkg.Sections) == 0 || len(pkg.Sections) > maxSections {
		return rule("SHOP_TEMPLATE_SECTIONS", "بخش‌های قالب معتبر نیست")
	}
	seen := map[string]bool{}
	productsEnabled := false
	singletons := map[string]bool{}
	for _, section := range pkg.Sections {
		kind := section.ID
		if pkg.SchemaVersion == 2 {
			kind = section.Kind
		}
		validKind := allowed(kind, "hero", "search", "products", "featured", "content", "banner")
		if pkg.SchemaVersion == 2 {
			validKind = validKind || allowed(kind, "categories", "collection", "gallery", "benefits")
		}
		if !validKind || (pkg.SchemaVersion == 2 && !templateKeyPattern.MatchString(section.ID)) || seen[section.ID] || section.Order < 0 || section.Order > 100 {
			return rule("SHOP_TEMPLATE_SECTIONS", "شناسه، ترتیب یا تکرار بخش‌های قالب معتبر نیست")
		}
		if (kind == "products" || kind == "search") && singletons[kind] {
			return rule("SHOP_TEMPLATE_SECTIONS", "بخش فهرست محصولات یا جستجو تکراری است")
		}
		singletons[kind] = true
		variants := map[string][]string{"hero": {"split", "cover", "editorial"}, "banner": {"split", "cover", "editorial"}, "content": {"split", "editorial"}, "products": {"grid", "rail", "editorial"}, "featured": {"grid", "rail", "editorial"}, "collection": {"grid", "rail", "editorial"}, "categories": {"cards", "list"}, "gallery": {"grid", "rail"}, "benefits": {"cards", "list"}, "search": {"default"}}
		if section.Variant != "" && !allowed(section.Variant, variants[kind]...) {
			return rule("SHOP_TEMPLATE_SECTIONS", "مدل نمایش بخش معتبر نیست")
		}
		if section.Settings != nil {
			section.Settings.Title = strings.TrimSpace(section.Settings.Title)
			section.Settings.Subtitle = strings.TrimSpace(section.Settings.Subtitle)
			section.Settings.CTALabel = strings.TrimSpace(section.Settings.CTALabel)
			section.Settings.CTAURL = strings.TrimSpace(section.Settings.CTAURL)
			section.Settings.ImageURL = strings.TrimSpace(section.Settings.ImageURL)
			if len([]rune(section.Settings.Title)) > 100 || len([]rune(section.Settings.Subtitle)) > 500 || len([]rune(section.Settings.CTALabel)) > 50 {
				return rule("SHOP_TEMPLATE_SECTION_CONTENT", "متن بخش قالب بیش از حد مجاز است")
			}
			if section.Settings.CTAURL != "" && !safeTemplateLink(section.Settings.CTAURL) {
				return rule("SHOP_TEMPLATE_SECTION_LINK", "پیوند بخش قالب باید HTTPS یا مسیر داخلی باشد")
			}
			if section.Settings.CategoryID != "" {
				if _, err := uuid.Parse(section.Settings.CategoryID); err != nil {
					return rule("SHOP_TEMPLATE_SECTION_CONTENT", "دسته‌بندی معتبر نیست")
				}
			}
			if len(section.Settings.Items) > 12 {
				return rule("SHOP_TEMPLATE_SECTION_CONTENT", "حداکثر ۱۲ مورد در هر بخش مجاز است")
			}
			for _, item := range section.Settings.Items {
				if item.CategoryID != "" {
					if _, err := uuid.Parse(item.CategoryID); err != nil {
						return rule("SHOP_TEMPLATE_SECTION_CONTENT", "دسته‌بندی تصویر معتبر نیست")
					}
				}
				if len([]rune(item.Title)) > 100 || len([]rune(item.Text)) > 500 || (item.URL != "" && !safeTemplateLink(item.URL)) || (item.ImageURL != "" && !safeModuleLink(item.ImageURL)) {
					return rule("SHOP_TEMPLATE_SECTION_CONTENT", "محتوا یا پیوند مورد بخش معتبر نیست")
				}
			}
			if section.Settings.ImageURL != "" && !safeModuleLink(section.Settings.ImageURL) {
				return rule("SHOP_TEMPLATE_SECTION_IMAGE", "تصویر بخش قالب باید نشانی داخلی یا HTTPS معتبر باشد")
			}
		}
		if section.Enabled && (kind == "content" || kind == "banner") && (section.Settings == nil || section.Settings.Title == "") {
			return rule("SHOP_TEMPLATE_SECTION_TITLE", "عنوان بخش محتوایی یا بنر الزامی است")
		}
		if section.Enabled && kind == "collection" && (section.Settings == nil || section.Settings.CategoryID == "") {
			return rule("SHOP_TEMPLATE_SECTION_CONTENT", "دسته‌بندی مجموعه محصولات الزامی است")
		}
		seen[section.ID] = true
		if kind == "products" && section.Enabled {
			productsEnabled = true
		}
	}
	if !productsEnabled {
		return rule("SHOP_TEMPLATE_PRODUCTS", "بخش محصولات باید در قالب فعال باشد")
	}
	sort.Slice(pkg.Sections, func(i, j int) bool { return pkg.Sections[i].Order < pkg.Sections[j].Order })
	return nil
}

func scanStorefrontTemplate(row pgx.Row, tenantID uuid.UUID) (*StorefrontTemplate, error) {
	var out StorefrontTemplate
	var manifest, draftManifest []byte
	var ownerID *uuid.UUID
	if err := row.Scan(&out.ID, &ownerID, &out.Source, &out.CreatedAt, &out.PublishedAt, &manifest, &draftManifest,
		&out.Category, &out.Tags, &out.PreviewImageURL, &out.GalleryImageURLs, &out.ReleaseNotes, &out.MinEngineVersion, &out.MaxEngineVersion, &out.RequiredModuleKeys, &out.Featured); err != nil {
		return nil, err
	}
	var published TemplatePackage
	if err := json.Unmarshal(manifest, &published); err != nil {
		return nil, err
	}
	out.PublishedPackage = &published
	out.Package = published
	if len(draftManifest) > 0 {
		if err := json.Unmarshal(draftManifest, &out.Package); err != nil {
			return nil, err
		}
		out.HasDraft = true
	}
	out.Owned = ownerID != nil && *ownerID == tenantID
	return &out, nil
}

func (s *Service) ListTemplates(ctx context.Context, tenantID uuid.UUID) ([]*StorefrontTemplate, error) {
	rows, err := s.db.Query(ctx, `SELECT id, tenant_id, source, created_at, published_at, manifest,
		CASE WHEN tenant_id=$1 THEN draft_manifest ELSE NULL END,
		catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured
		FROM storefront_templates WHERE tenant_id=$1 OR (tenant_id IS NULL AND (
			catalog_status='published' OR EXISTS (
				SELECT 1 FROM storefront_settings s WHERE s.tenant_id=$1 AND s.template_key=storefront_templates.template_key
			)
		))
		ORDER BY tenant_id NULLS FIRST, name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*StorefrontTemplate, 0)
	for rows.Next() {
		template, err := scanStorefrontTemplate(rows, tenantID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if err := s.decorateTemplateInstallation(ctx, tenantID, template); err != nil {
			return nil, err
		}
		out = append(out, template)
	}
	return out, rows.Err()
}

func (s *Service) decorateTemplateInstallation(ctx context.Context, tenantID uuid.UUID, template *StorefrontTemplate) error {
	if template.Owned {
		template.Compatible = true
		return nil
	}
	template.Compatible, template.CompatibilityMessage, template.MissingDependencies = s.catalogRequirementStatus(ctx, tenantID, template.CatalogMetadata)
	err := s.db.QueryRow(ctx, `SELECT package_version FROM storefront_template_installations WHERE tenant_id=$1 AND template_id=$2`, tenantID, template.ID).Scan(&template.InstalledVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	template.UpdateAvailable = template.Package.Version > template.InstalledVersion
	return nil
}

func (s *Service) ImportTemplate(ctx context.Context, tenantID, userID uuid.UUID, raw []byte) (*StorefrontTemplate, error) {
	pkg, err := decodeTemplatePackage(raw)
	if err != nil {
		return nil, err
	}
	var existingVersion int
	err = s.db.QueryRow(ctx, `SELECT package_version FROM storefront_templates WHERE tenant_id=$1 AND template_key=$2`, tenantID, pkg.Key).Scan(&existingVersion)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err == nil && pkg.Version < existingVersion {
		return nil, rule("SHOP_TEMPLATE_DOWNGRADE", "نسخه قدیمی‌تر قالب را نمی‌توان روی نسخه جدید نصب کرد")
	}
	manifest, err := json.Marshal(pkg)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	template, err := scanStorefrontTemplate(s.db.QueryRow(ctx, `INSERT INTO storefront_templates
		(tenant_id, template_key, name, description, package_version, source, manifest, draft_manifest, created_by)
		VALUES ($1,$2,$3,$4,$5,'imported',$6,$6,$7)
		ON CONFLICT (tenant_id, template_key) WHERE tenant_id IS NOT NULL DO UPDATE SET
			name=EXCLUDED.name, description=EXCLUDED.description, package_version=EXCLUDED.package_version,
			draft_manifest=EXCLUDED.draft_manifest, updated_at=NOW(), created_by=EXCLUDED.created_by
		RETURNING id, tenant_id, source, created_at, published_at, manifest, draft_manifest,
			catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured`, tenantID, pkg.Key, pkg.Name, pkg.Description, pkg.Version, manifest, userID), tenantID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, rule("SHOP_TEMPLATE_EXISTS", "کلید قالب با یک قالب موجود تداخل دارد")
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return template, nil
}

func (s *Service) templateByKey(ctx context.Context, tenantID uuid.UUID, key string) (*StorefrontTemplate, error) {
	// قالب سفارشی مستأجر از manifest منتشرشده خودش خوانده می‌شود.
	template, err := scanStorefrontTemplate(s.db.QueryRow(ctx, `SELECT id, tenant_id, source, created_at, published_at, manifest, NULL::jsonb,
		catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured
		FROM storefront_templates WHERE tenant_id=$1 AND template_key=$2`, tenantID, key), tenantID)
	if err == nil {
		return template, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	// قالب مرکزی همیشه از snapshot نصب‌شده خوانده می‌شود؛ انتشار مرکزی سایت فعال را تغییر نمی‌دهد.
	template, err = scanStorefrontTemplate(s.db.QueryRow(ctx, `SELECT p.id,p.tenant_id,p.source,p.created_at,p.published_at,
		COALESCE(i.manifest_snapshot,p.manifest),NULL::jsonb,p.catalog_category,p.catalog_tags,p.preview_image_url,p.gallery_image_urls,p.release_notes,p.min_engine_version,p.max_engine_version,p.required_module_keys,p.is_featured
		FROM storefront_templates p JOIN storefront_settings s ON s.tenant_id=$1 AND s.template_key=p.template_key
		LEFT JOIN storefront_template_installations i ON i.tenant_id=$1 AND i.template_id=p.id
		WHERE p.tenant_id IS NULL AND p.template_key=$2`, tenantID, key), tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_TEMPLATE_NOT_FOUND", "قالب یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return template, nil
}

func (s *Service) ActivateTemplate(ctx context.Context, tenantID, userID uuid.UUID, id uuid.UUID) (*StorefrontTemplate, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogState(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	var key string
	var ownerID *uuid.UUID
	var manifest, draftManifest []byte
	var meta CatalogMetadata
	if err := tx.QueryRow(ctx, `SELECT tenant_id,template_key,manifest,draft_manifest,min_engine_version,max_engine_version,required_module_keys FROM storefront_templates
		WHERE id=$1 AND (tenant_id=$2 OR (tenant_id IS NULL AND catalog_status='published')) FOR UPDATE`, id, tenantID).
		Scan(&ownerID, &key, &manifest, &draftManifest, &meta.MinEngineVersion, &meta.MaxEngineVersion, &meta.RequiredModuleKeys); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_TEMPLATE_NOT_FOUND", "قالب یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if ownerID != nil && len(draftManifest) > 0 {
		manifest = draftManifest
		if _, err := tx.Exec(ctx, `UPDATE storefront_templates SET manifest=$1, draft_manifest=NULL, published_at=NOW(), updated_at=NOW() WHERE id=$2`, manifest, id); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_template_versions (template_id, tenant_id, revision, manifest, published_by)
			SELECT $1, $2, COALESCE(MAX(revision),0)+1, $3, $4 FROM storefront_template_versions WHERE template_id=$1`, id, tenantID, manifest, userID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if ownerID == nil {
		if err := validateCatalogRequirementsWith(ctx, tx, tenantID, meta); err != nil {
			return nil, err
		}
	}
	var pkg TemplatePackage
	if err := json.Unmarshal(manifest, &pkg); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if ownerID == nil {
		var versionID *uuid.UUID
		var found uuid.UUID
		versionErr := tx.QueryRow(ctx, `SELECT id FROM storefront_template_catalog_versions WHERE template_id=$1 ORDER BY revision DESC LIMIT 1`, id).Scan(&found)
		if versionErr == nil {
			versionID = &found
		} else if !errors.Is(versionErr, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(versionErr)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO storefront_template_installations(tenant_id,template_id,version_id,manifest_snapshot,package_version)
			VALUES($1,$2,$3,$4,$5) ON CONFLICT(tenant_id) DO UPDATE SET template_id=$2,version_id=$3,manifest_snapshot=$4,package_version=$5,updated_at=NOW()`, tenantID, id, versionID, manifest, pkg.Version); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_settings (tenant_id, template_key, theme_color) VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id) DO UPDATE SET template_key=$2, theme_color=$3, updated_at=NOW()`, tenantID, key, pkg.Design.AccentColor); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	template, err := scanStorefrontTemplate(s.db.QueryRow(ctx, `SELECT id, tenant_id, source, created_at, published_at, manifest, draft_manifest,
		catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured
		FROM storefront_templates WHERE id=$1`, id), tenantID)
	if err == nil {
		err = s.decorateTemplateInstallation(ctx, tenantID, template)
	}
	return template, err
}

func (s *Service) ListTemplateVersions(ctx context.Context, tenantID, templateID uuid.UUID) ([]TemplateVersion, error) {
	var owned bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_templates WHERE id=$1 AND tenant_id=$2)`, templateID, tenantID).Scan(&owned); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if !owned {
		return nil, apperror.New("SHOP_TEMPLATE_NOT_FOUND", "قالب سفارشی یافت نشد", 404)
	}
	rows, err := s.db.Query(ctx, `SELECT id, revision, published_at, manifest FROM storefront_template_versions
		WHERE template_id=$1 AND tenant_id=$2 ORDER BY revision DESC`, templateID, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]TemplateVersion, 0)
	for rows.Next() {
		var version TemplateVersion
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

func (s *Service) RestoreTemplateVersion(ctx context.Context, tenantID, templateID, versionID uuid.UUID) (*StorefrontTemplate, error) {
	var manifest []byte
	err := s.db.QueryRow(ctx, `SELECT v.manifest FROM storefront_template_versions v
		JOIN storefront_templates t ON t.id=v.template_id
		WHERE v.id=$1 AND v.template_id=$2 AND v.tenant_id=$3 AND t.tenant_id=$3`, versionID, templateID, tenantID).Scan(&manifest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_TEMPLATE_VERSION_NOT_FOUND", "نسخه قالب یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	var pkg TemplatePackage
	if err := json.Unmarshal(manifest, &pkg); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE storefront_templates SET draft_manifest=$1, package_version=$2, name=$3, description=$4, updated_at=NOW()
		WHERE id=$5 AND tenant_id=$6`, manifest, pkg.Version, pkg.Name, pkg.Description, templateID, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanStorefrontTemplate(s.db.QueryRow(ctx, `SELECT id, tenant_id, source, created_at, published_at, manifest, draft_manifest,
		catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured
		FROM storefront_templates WHERE id=$1 AND tenant_id=$2`, templateID, tenantID), tenantID)
}

func (s *Service) DeleteTemplate(ctx context.Context, tenantID, id uuid.UUID) error {
	var key string
	err := s.db.QueryRow(ctx, `SELECT template_key FROM storefront_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHOP_TEMPLATE_NOT_FOUND", "قالب سفارشی یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	var inUse bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_settings WHERE tenant_id=$1 AND template_key=$2)`, tenantID, key).Scan(&inUse); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if inUse {
		return rule("SHOP_TEMPLATE_IN_USE", "قالب فعال را ابتدا تغییر دهید، سپس حذف کنید")
	}
	_, err = s.db.Exec(ctx, `DELETE FROM storefront_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
