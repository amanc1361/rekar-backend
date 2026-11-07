package shop

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

var catalogCategoryPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,49}$`)

const storefrontEngineVersion = 1

type CatalogMetadata struct {
	Category           string   `json:"category"`
	Tags               []string `json:"tags"`
	PreviewImageURL    string   `json:"preview_image_url"`
	GalleryImageURLs   []string `json:"gallery_image_urls"`
	ReleaseNotes       string   `json:"release_notes"`
	MinEngineVersion   int      `json:"min_engine_version"`
	MaxEngineVersion   *int     `json:"max_engine_version,omitempty"`
	RequiredModuleKeys []string `json:"required_module_keys"`
	Featured           bool     `json:"featured"`
}

type CatalogPackageInput struct {
	Package json.RawMessage `json:"package"`
	CatalogMetadata
}

type CatalogTemplate struct {
	ID                 uuid.UUID        `json:"id"`
	Status             string           `json:"status"`
	Category           string           `json:"category"`
	Tags               []string         `json:"tags"`
	PreviewImageURL    string           `json:"preview_image_url"`
	GalleryImageURLs   []string         `json:"gallery_image_urls"`
	ReleaseNotes       string           `json:"release_notes"`
	MinEngineVersion   int              `json:"min_engine_version"`
	MaxEngineVersion   *int             `json:"max_engine_version,omitempty"`
	RequiredModuleKeys []string         `json:"required_module_keys"`
	Featured           bool             `json:"featured"`
	Protected          bool             `json:"protected"`
	HasDraft           bool             `json:"has_draft"`
	PublishedAt        *time.Time       `json:"published_at,omitempty"`
	Package            TemplatePackage  `json:"package"`
	PublishedPackage   *TemplatePackage `json:"published_package,omitempty"`
}

type CatalogModule struct {
	ID                 uuid.UUID      `json:"id"`
	Status             string         `json:"status"`
	Category           string         `json:"category"`
	Tags               []string       `json:"tags"`
	PreviewImageURL    string         `json:"preview_image_url"`
	GalleryImageURLs   []string       `json:"gallery_image_urls"`
	ReleaseNotes       string         `json:"release_notes"`
	MinEngineVersion   int            `json:"min_engine_version"`
	MaxEngineVersion   *int           `json:"max_engine_version,omitempty"`
	RequiredModuleKeys []string       `json:"required_module_keys"`
	RequiredBy         []string       `json:"required_by,omitempty"`
	Featured           bool           `json:"featured"`
	HasDraft           bool           `json:"has_draft"`
	PublishedAt        *time.Time     `json:"published_at,omitempty"`
	Package            ModulePackage  `json:"package"`
	PublishedPackage   *ModulePackage `json:"published_package,omitempty"`
}

type StorefrontCatalog struct {
	Templates   []CatalogTemplate   `json:"templates"`
	Modules     []CatalogModule     `json:"modules"`
	AuditEvents []CatalogAuditEvent `json:"audit_events"`
}

type CatalogVersion struct {
	ID           uuid.UUID       `json:"id"`
	Revision     int             `json:"revision"`
	PublishedAt  time.Time       `json:"published_at"`
	ReleaseNotes string          `json:"release_notes"`
	Package      json.RawMessage `json:"package"`
	CatalogMetadata
}

type catalogQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Service) catalogRequirementStatus(ctx context.Context, tenantID uuid.UUID, meta CatalogMetadata) (bool, string, []string) {
	return catalogRequirementStatusWith(ctx, s.db, tenantID, meta)
}

func catalogRequirementStatusWith(ctx context.Context, q catalogStateQuerier, tenantID uuid.UUID, meta CatalogMetadata) (bool, string, []string) {
	if meta.MinEngineVersion > storefrontEngineVersion {
		return false, "این بسته به نسخه جدیدتر موتور فروشگاه نیاز دارد", nil
	}
	if meta.MaxEngineVersion != nil && storefrontEngineVersion > *meta.MaxEngineVersion {
		return false, "این بسته با نسخه فعلی موتور فروشگاه سازگار نیست", nil
	}
	if len(meta.RequiredModuleKeys) == 0 {
		return true, "", nil
	}
	rows, err := q.Query(ctx, `SELECT DISTINCT p.module_key FROM storefront_module_installations i
		JOIN storefront_module_packages p ON p.id=i.package_id WHERE i.tenant_id=$1 AND i.enabled AND p.module_key=ANY($2)`, tenantID, meta.RequiredModuleKeys)
	if err != nil {
		return false, "بررسی پیش‌نیازهای بسته ممکن نیست", append([]string(nil), meta.RequiredModuleKeys...)
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return false, "بررسی پیش‌نیازهای بسته ممکن نیست", append([]string(nil), meta.RequiredModuleKeys...)
		}
		found[key] = true
	}
	if err := rows.Err(); err != nil {
		return false, "بررسی پیش‌نیازهای بسته ممکن نیست", append([]string(nil), meta.RequiredModuleKeys...)
	}
	missing := make([]string, 0)
	for _, key := range meta.RequiredModuleKeys {
		if !found[key] {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return false, "ابتدا ماژول‌های پیش‌نیاز را فعال کنید", missing
	}
	return true, "", nil
}

func (s *Service) validateCatalogRequirements(ctx context.Context, tenantID uuid.UUID, meta CatalogMetadata) error {
	return validateCatalogRequirementsWith(ctx, s.db, tenantID, meta)
}

func validateCatalogRequirementsWith(ctx context.Context, q catalogStateQuerier, tenantID uuid.UUID, meta CatalogMetadata) error {
	compatible, message, missing := catalogRequirementStatusWith(ctx, q, tenantID, meta)
	if compatible {
		return nil
	}
	if len(missing) > 0 {
		return apperror.New("SHOP_CATALOG_DEPENDENCIES", message+": "+strings.Join(missing, "، "), 422)
	}
	return apperror.New("SHOP_CATALOG_INCOMPATIBLE", message, 422)
}

func normalizeCatalogMetadata(meta *CatalogMetadata) error {
	meta.Category = strings.ToLower(strings.TrimSpace(meta.Category))
	if meta.Category == "" {
		meta.Category = "general"
	}
	if !catalogCategoryPattern.MatchString(meta.Category) {
		return rule("SHOP_CATALOG_CATEGORY", "دسته‌بندی کتابخانه معتبر نیست")
	}
	meta.PreviewImageURL = strings.TrimSpace(meta.PreviewImageURL)
	if meta.PreviewImageURL != "" && !safeModuleLink(meta.PreviewImageURL) {
		return rule("SHOP_CATALOG_PREVIEW", "نشانی تصویر پیش‌نمایش معتبر نیست")
	}
	if len(meta.GalleryImageURLs) > 6 {
		return rule("SHOP_CATALOG_GALLERY", "حداکثر ۶ تصویر برای گالری بسته مجاز است")
	}
	gallerySeen := map[string]bool{}
	gallery := make([]string, 0, len(meta.GalleryImageURLs))
	for _, value := range meta.GalleryImageURLs {
		url := strings.TrimSpace(value)
		if url == "" || gallerySeen[url] {
			continue
		}
		if !safeModuleLink(url) {
			return rule("SHOP_CATALOG_GALLERY", "یکی از نشانی‌های گالری بسته معتبر نیست")
		}
		gallerySeen[url] = true
		gallery = append(gallery, url)
	}
	meta.GalleryImageURLs = gallery
	meta.ReleaseNotes = strings.TrimSpace(meta.ReleaseNotes)
	if len([]rune(meta.ReleaseNotes)) > 1000 {
		return rule("SHOP_CATALOG_RELEASE_NOTES", "توضیحات نسخه حداکثر ۱۰۰۰ نویسه است")
	}
	if meta.MinEngineVersion == 0 {
		meta.MinEngineVersion = storefrontEngineVersion
	}
	if meta.MinEngineVersion < 1 || meta.MinEngineVersion > 100 || (meta.MaxEngineVersion != nil && (*meta.MaxEngineVersion < meta.MinEngineVersion || *meta.MaxEngineVersion > 100)) {
		return rule("SHOP_CATALOG_ENGINE_VERSION", "محدوده نسخه موتور فروشگاه معتبر نیست")
	}
	if len(meta.RequiredModuleKeys) > 10 {
		return rule("SHOP_CATALOG_DEPENDENCIES", "هر بسته حداکثر ۱۰ ماژول پیش‌نیاز دارد")
	}
	dependencySeen := map[string]bool{}
	dependencies := make([]string, 0, len(meta.RequiredModuleKeys))
	for _, value := range meta.RequiredModuleKeys {
		key := strings.ToLower(strings.TrimSpace(value))
		if key == "" || dependencySeen[key] {
			continue
		}
		if !moduleKeyPattern.MatchString(key) {
			return rule("SHOP_CATALOG_DEPENDENCIES", "کلید یکی از ماژول‌های پیش‌نیاز معتبر نیست")
		}
		dependencySeen[key] = true
		dependencies = append(dependencies, key)
	}
	meta.RequiredModuleKeys = dependencies
	if len(meta.Tags) > 10 {
		return rule("SHOP_CATALOG_TAGS", "حداکثر ۱۰ برچسب مجاز است")
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(meta.Tags))
	for _, value := range meta.Tags {
		tag := strings.ToLower(strings.TrimSpace(value))
		if tag == "" || len([]rune(tag)) > 30 || seen[tag] {
			continue
		}
		seen[tag] = true
		clean = append(clean, tag)
	}
	meta.Tags = clean
	return nil
}

func scanCatalogTemplate(row pgx.Row) (*CatalogTemplate, error) {
	var out CatalogTemplate
	var manifest, draft, draftMetadata []byte
	if err := row.Scan(&out.ID, &out.Status, &out.Category, &out.Tags, &out.PreviewImageURL, &out.GalleryImageURLs, &out.ReleaseNotes, &out.MinEngineVersion, &out.MaxEngineVersion, &out.RequiredModuleKeys, &out.Featured, &out.PublishedAt, &manifest, &draft, &draftMetadata); err != nil {
		return nil, err
	}
	var published TemplatePackage
	if err := json.Unmarshal(manifest, &published); err != nil {
		return nil, err
	}
	out.PublishedPackage = &published
	out.Package = published
	out.Protected = builtinTemplateKeys[published.Key]
	if len(draft) > 0 {
		if err := json.Unmarshal(draft, &out.Package); err != nil {
			return nil, err
		}
		out.HasDraft = true
	}
	if len(draftMetadata) > 0 {
		var meta CatalogMetadata
		if err := json.Unmarshal(draftMetadata, &meta); err != nil {
			return nil, err
		}
		if meta.MinEngineVersion == 0 {
			meta.MinEngineVersion = storefrontEngineVersion
		}
		out.Category, out.Tags, out.PreviewImageURL, out.GalleryImageURLs, out.ReleaseNotes, out.MinEngineVersion, out.MaxEngineVersion, out.RequiredModuleKeys, out.Featured = meta.Category, meta.Tags, meta.PreviewImageURL, meta.GalleryImageURLs, meta.ReleaseNotes, meta.MinEngineVersion, meta.MaxEngineVersion, meta.RequiredModuleKeys, meta.Featured
	}
	return &out, nil
}

func scanCatalogModule(row pgx.Row) (*CatalogModule, error) {
	var out CatalogModule
	var manifest, draft, draftMetadata []byte
	if err := row.Scan(&out.ID, &out.Status, &out.Category, &out.Tags, &out.PreviewImageURL, &out.GalleryImageURLs, &out.ReleaseNotes, &out.MinEngineVersion, &out.MaxEngineVersion, &out.RequiredModuleKeys, &out.Featured, &out.PublishedAt, &manifest, &draft, &draftMetadata); err != nil {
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
	if len(draftMetadata) > 0 {
		var meta CatalogMetadata
		if err := json.Unmarshal(draftMetadata, &meta); err != nil {
			return nil, err
		}
		if meta.MinEngineVersion == 0 {
			meta.MinEngineVersion = storefrontEngineVersion
		}
		out.Category, out.Tags, out.PreviewImageURL, out.GalleryImageURLs, out.ReleaseNotes, out.MinEngineVersion, out.MaxEngineVersion, out.RequiredModuleKeys, out.Featured = meta.Category, meta.Tags, meta.PreviewImageURL, meta.GalleryImageURLs, meta.ReleaseNotes, meta.MinEngineVersion, meta.MaxEngineVersion, meta.RequiredModuleKeys, meta.Featured
	}
	return &out, nil
}

const catalogTemplateSelect = `id,catalog_status,catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured,published_at,manifest,draft_manifest,draft_catalog_metadata`
const catalogModuleSelect = `id,catalog_status,catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured,published_at,manifest,draft_manifest,draft_catalog_metadata`

func (s *Service) StorefrontCatalog(ctx context.Context) (*StorefrontCatalog, error) {
	out := &StorefrontCatalog{Templates: []CatalogTemplate{}, Modules: []CatalogModule{}}
	templates, err := s.db.Query(ctx, `SELECT `+catalogTemplateSelect+` FROM storefront_templates WHERE tenant_id IS NULL ORDER BY is_featured DESC,name`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer templates.Close()
	for templates.Next() {
		item, err := scanCatalogTemplate(templates)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out.Templates = append(out.Templates, *item)
	}
	if err := templates.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	modules, err := s.db.Query(ctx, `SELECT `+catalogModuleSelect+` FROM storefront_module_packages WHERE tenant_id IS NULL ORDER BY is_featured DESC,name`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer modules.Close()
	for modules.Next() {
		item, err := scanCatalogModule(modules)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		item.RequiredBy, err = catalogModuleRequiredBy(ctx, s.db, item.Package.Key)
		if err != nil {
			return nil, err
		}
		out.Modules = append(out.Modules, *item)
	}
	if err := modules.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	modules.Close()
	out.AuditEvents, err = s.ListCatalogAudit(ctx, 50)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) SaveCatalogTemplate(ctx context.Context, adminID uuid.UUID, in CatalogPackageInput) (*CatalogTemplate, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return nil, err
	}
	item, err := saveCatalogTemplate(ctx, tx, adminID, in)
	if err != nil {
		return nil, err
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "draft_saved", "templates", item.ID, catalogAuditItem{Key: item.Package.Key, Name: item.Package.Name, Version: item.Package.Version}, map[string]string{"source": "editor"}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return item, nil
}

func saveCatalogTemplate(ctx context.Context, q catalogQuerier, adminID uuid.UUID, in CatalogPackageInput) (*CatalogTemplate, error) {
	if err := normalizeCatalogMetadata(&in.CatalogMetadata); err != nil {
		return nil, err
	}
	pkg, err := decodeTemplatePackage(in.Package)
	if err != nil {
		return nil, err
	}
	manifest, _ := json.Marshal(pkg)
	metadataRaw, _ := json.Marshal(in.CatalogMetadata)
	var publishedRaw, draftRaw []byte
	err = q.QueryRow(ctx, `SELECT manifest,draft_manifest FROM storefront_templates WHERE tenant_id IS NULL AND template_key=$1`, pkg.Key).Scan(&publishedRaw, &draftRaw)
	if err == nil {
		var published TemplatePackage
		if json.Unmarshal(publishedRaw, &published) != nil {
			return nil, apperror.ErrInternal
		}
		if pkg.Version <= published.Version && len(draftRaw) == 0 {
			return nil, rule("SHOP_CATALOG_VERSION", "نسخه جدید قالب باید از نسخه منتشرشده بزرگ‌تر باشد")
		}
		if len(draftRaw) > 0 {
			var draft TemplatePackage
			if json.Unmarshal(draftRaw, &draft) == nil && pkg.Version < draft.Version {
				return nil, rule("SHOP_CATALOG_VERSION", "نسخه پیش‌نویس قالب قابل کاهش نیست")
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	item, err := scanCatalogTemplate(q.QueryRow(ctx, `INSERT INTO storefront_templates
		(tenant_id,template_key,name,description,package_version,source,manifest,draft_manifest,created_by,catalog_status,catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured,draft_catalog_metadata)
		VALUES(NULL,$1,$2,$3,$4,'builtin',$5,$5,NULL,'draft',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT(template_key) WHERE tenant_id IS NULL DO UPDATE SET
			name=EXCLUDED.name,description=EXCLUDED.description,package_version=EXCLUDED.package_version,draft_manifest=EXCLUDED.draft_manifest,
			draft_catalog_metadata=EXCLUDED.draft_catalog_metadata,updated_at=NOW()
		RETURNING `+catalogTemplateSelect, pkg.Key, pkg.Name, pkg.Description, pkg.Version, manifest, in.Category, in.Tags, in.PreviewImageURL, in.GalleryImageURLs, in.ReleaseNotes, in.MinEngineVersion, in.MaxEngineVersion, in.RequiredModuleKeys, in.Featured, metadataRaw))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	_ = adminID
	return item, nil
}

func (s *Service) SaveCatalogModule(ctx context.Context, adminID uuid.UUID, in CatalogPackageInput) (*CatalogModule, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return nil, err
	}
	item, err := saveCatalogModule(ctx, tx, adminID, in)
	if err != nil {
		return nil, err
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "draft_saved", "modules", item.ID, catalogAuditItem{Key: item.Package.Key, Name: item.Package.Name, Version: item.Package.Version}, map[string]string{"source": "editor"}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return item, nil
}

func saveCatalogModule(ctx context.Context, q catalogQuerier, adminID uuid.UUID, in CatalogPackageInput) (*CatalogModule, error) {
	if err := normalizeCatalogMetadata(&in.CatalogMetadata); err != nil {
		return nil, err
	}
	pkg, err := decodeModulePackage(in.Package)
	if err != nil {
		return nil, err
	}
	for _, dependency := range in.RequiredModuleKeys {
		if dependency == pkg.Key {
			return nil, rule("SHOP_CATALOG_DEPENDENCY_CYCLE", "ماژول نمی‌تواند به خودش وابسته باشد")
		}
	}
	manifest, _ := json.Marshal(pkg)
	metadataRaw, _ := json.Marshal(in.CatalogMetadata)
	var publishedRaw, draftRaw []byte
	err = q.QueryRow(ctx, `SELECT manifest,draft_manifest FROM storefront_module_packages WHERE tenant_id IS NULL AND module_key=$1`, pkg.Key).Scan(&publishedRaw, &draftRaw)
	if err == nil {
		var published ModulePackage
		if json.Unmarshal(publishedRaw, &published) != nil {
			return nil, apperror.ErrInternal
		}
		if pkg.Version <= published.Version && len(draftRaw) == 0 {
			return nil, rule("SHOP_CATALOG_VERSION", "نسخه جدید ماژول باید از نسخه منتشرشده بزرگ‌تر باشد")
		}
		if len(draftRaw) > 0 {
			var draft ModulePackage
			if json.Unmarshal(draftRaw, &draft) == nil && pkg.Version < draft.Version {
				return nil, rule("SHOP_CATALOG_VERSION", "نسخه پیش‌نویس ماژول قابل کاهش نیست")
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	item, err := scanCatalogModule(q.QueryRow(ctx, `INSERT INTO storefront_module_packages
		(tenant_id,module_key,name,description,package_version,source,manifest,draft_manifest,created_by,catalog_status,catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured,draft_catalog_metadata)
		VALUES(NULL,$1,$2,$3,$4,'builtin',$5,$5,NULL,'draft',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		ON CONFLICT(module_key) WHERE tenant_id IS NULL DO UPDATE SET
			name=EXCLUDED.name,description=EXCLUDED.description,package_version=EXCLUDED.package_version,draft_manifest=EXCLUDED.draft_manifest,
			draft_catalog_metadata=EXCLUDED.draft_catalog_metadata,updated_at=NOW()
		RETURNING `+catalogModuleSelect, pkg.Key, pkg.Name, pkg.Description, pkg.Version, manifest, in.Category, in.Tags, in.PreviewImageURL, in.GalleryImageURLs, in.ReleaseNotes, in.MinEngineVersion, in.MaxEngineVersion, in.RequiredModuleKeys, in.Featured, metadataRaw))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	_ = adminID
	return item, nil
}

func (s *Service) PublishCatalogItem(ctx context.Context, adminID, id uuid.UUID, kind string) error {
	table, versionTable, fk := catalogTables(kind)
	if table == "" {
		return apperror.ErrInvalidID
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return err
	}
	var draft []byte
	var draftMetadata []byte
	var meta CatalogMetadata
	keyColumn := "template_key"
	if kind == "modules" {
		keyColumn = "module_key"
	}
	var ownKey string
	if err := tx.QueryRow(ctx, `SELECT `+keyColumn+`,draft_manifest,draft_catalog_metadata,catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured FROM `+table+` WHERE id=$1 AND tenant_id IS NULL FOR UPDATE`, id).
		Scan(&ownKey, &draft, &draftMetadata, &meta.Category, &meta.Tags, &meta.PreviewImageURL, &meta.GalleryImageURLs, &meta.ReleaseNotes, &meta.MinEngineVersion, &meta.MaxEngineVersion, &meta.RequiredModuleKeys, &meta.Featured); errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
	} else if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if len(draftMetadata) > 0 {
		if json.Unmarshal(draftMetadata, &meta) != nil {
			return apperror.ErrInternal
		}
	}
	if err := normalizeCatalogMetadata(&meta); err != nil {
		return err
	}
	if err := validateCatalogPublication(ctx, tx, kind, ownKey, meta); err != nil {
		return err
	}
	if len(draft) == 0 {
		_, err = tx.Exec(ctx, `UPDATE `+table+` SET catalog_status='published',updated_at=NOW() WHERE id=$1`, id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE `+table+` SET manifest=$2,draft_manifest=NULL,catalog_status='published',published_at=NOW(),
			catalog_category=$3,catalog_tags=$4,preview_image_url=$5,gallery_image_urls=$6,release_notes=$7,min_engine_version=$8,max_engine_version=$9,required_module_keys=$10,is_featured=$11,draft_catalog_metadata=NULL,updated_at=NOW() WHERE id=$1`,
			id, draft, meta.Category, meta.Tags, meta.PreviewImageURL, meta.GalleryImageURLs, meta.ReleaseNotes, meta.MinEngineVersion, meta.MaxEngineVersion, meta.RequiredModuleKeys, meta.Featured)
		if err == nil {
			metadataRaw, _ := json.Marshal(meta)
			_, err = tx.Exec(ctx, `INSERT INTO `+versionTable+` (`+fk+`,revision,manifest,published_by,release_notes,catalog_metadata)
				SELECT $1,COALESCE(MAX(revision),0)+1,$2,$3,$4,$5 FROM `+versionTable+` WHERE `+fk+`=$1`, id, draft, adminID, meta.ReleaseNotes, metadataRaw)
		}
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	auditItem, err := loadCatalogAuditItem(ctx, tx, kind, id)
	if err != nil {
		return err
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "published", kind, id, auditItem, map[string]any{}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *Service) ArchiveCatalogItem(ctx context.Context, adminID, id uuid.UUID, kind string) error {
	table, _, _ := catalogTables(kind)
	if table == "" {
		return apperror.ErrInvalidID
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return err
	}
	if kind == "templates" {
		var key string
		if err := tx.QueryRow(ctx, `SELECT template_key FROM storefront_templates WHERE id=$1 AND tenant_id IS NULL`, id).Scan(&key); errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
		} else if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if builtinTemplateKeys[key] {
			return rule("SHOP_CATALOG_SYSTEM_TEMPLATE", "قالب پایه سیستمی قابل آرشیو نیست")
		}
	} else {
		var key string
		if err := tx.QueryRow(ctx, `SELECT module_key FROM storefront_module_packages WHERE id=$1 AND tenant_id IS NULL`, id).Scan(&key); errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
		} else if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		requiredBy, err := catalogModuleRequiredBy(ctx, tx, key)
		if err != nil {
			return err
		}
		if len(requiredBy) > 0 {
			return apperror.New("SHOP_CATALOG_IN_USE", "این ماژول هنوز پیش‌نیاز بسته‌های منتشرشده است: "+strings.Join(requiredBy, "، "), 409)
		}
	}
	result, err := tx.Exec(ctx, `UPDATE `+table+` SET catalog_status='archived',updated_at=NOW() WHERE id=$1 AND tenant_id IS NULL`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if result.RowsAffected() == 0 {
		return apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
	}
	auditItem, err := loadCatalogAuditItem(ctx, tx, kind, id)
	if err != nil {
		return err
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "archived", kind, id, auditItem, map[string]any{}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *Service) DiscardCatalogDraft(ctx context.Context, adminID, id uuid.UUID, kind string) error {
	table, versionTable, fk := catalogTables(kind)
	if table == "" {
		return apperror.ErrInvalidID
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return err
	}
	var status string
	var versions int
	if err := tx.QueryRow(ctx, `SELECT p.catalog_status,(SELECT COUNT(*) FROM `+versionTable+` v WHERE v.`+fk+`=p.id) FROM `+table+` p WHERE p.id=$1 AND p.tenant_id IS NULL FOR UPDATE`, id).Scan(&status, &versions); errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
	} else if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	auditItem, err := loadCatalogAuditItem(ctx, tx, kind, id)
	if err != nil {
		return err
	}
	if status == "draft" && versions == 0 {
		_, err = tx.Exec(ctx, `DELETE FROM `+table+` WHERE id=$1`, id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE `+table+` SET draft_manifest=NULL,draft_catalog_metadata=NULL,
			name=manifest->>'name',description=COALESCE(manifest->>'description',''),package_version=(manifest->>'version')::int,updated_at=NOW() WHERE id=$1`, id)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "draft_discarded", kind, id, auditItem, map[string]any{}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *Service) ListCatalogVersions(ctx context.Context, id uuid.UUID, kind string) ([]CatalogVersion, error) {
	table, versionTable, fk := catalogTables(kind)
	if table == "" {
		return nil, apperror.ErrInvalidID
	}
	rows, err := s.db.Query(ctx, `SELECT v.id,v.revision,v.published_at,v.release_notes,v.manifest,v.catalog_metadata FROM `+versionTable+` v
		JOIN `+table+` p ON p.id=v.`+fk+` WHERE v.`+fk+`=$1 AND p.tenant_id IS NULL ORDER BY v.revision DESC`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]CatalogVersion, 0)
	for rows.Next() {
		var item CatalogVersion
		var metadataRaw []byte
		if err := rows.Scan(&item.ID, &item.Revision, &item.PublishedAt, &item.ReleaseNotes, &item.Package, &metadataRaw); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if len(metadataRaw) > 0 {
			_ = json.Unmarshal(metadataRaw, &item.CatalogMetadata)
		}
		if item.MinEngineVersion == 0 {
			item.MinEngineVersion = storefrontEngineVersion
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) ListMarketplaceCatalogVersions(ctx context.Context, tenantID, id uuid.UUID, kind string) ([]CatalogVersion, error) {
	var available bool
	var err error
	switch kind {
	case "templates":
		err = s.db.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM storefront_templates p WHERE p.id=$1 AND p.tenant_id IS NULL AND
			(p.catalog_status='published' OR EXISTS(SELECT 1 FROM storefront_settings s WHERE s.tenant_id=$2 AND s.template_key=p.template_key))
		)`, id, tenantID).Scan(&available)
	case "modules":
		err = s.db.QueryRow(ctx, `SELECT EXISTS(
			SELECT 1 FROM storefront_module_packages p WHERE p.id=$1 AND p.tenant_id IS NULL AND
			(p.catalog_status='published' OR EXISTS(SELECT 1 FROM storefront_module_installations i WHERE i.tenant_id=$2 AND i.package_id=p.id))
		)`, id, tenantID).Scan(&available)
	default:
		return nil, apperror.ErrInvalidID
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if !available {
		return nil, apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
	}
	return s.ListCatalogVersions(ctx, id, kind)
}

func (s *Service) InstallMarketplaceTemplateVersion(ctx context.Context, tenantID, templateID, versionID uuid.UUID) (*StorefrontTemplate, error) {
	if _, err := s.ListMarketplaceCatalogVersions(ctx, tenantID, templateID, "templates"); err != nil {
		return nil, err
	}
	var manifest, metadataRaw []byte
	if err := s.db.QueryRow(ctx, `SELECT manifest,catalog_metadata FROM storefront_template_catalog_versions WHERE id=$1 AND template_id=$2`, versionID, templateID).Scan(&manifest, &metadataRaw); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_CATALOG_VERSION_NOT_FOUND", "نسخه قالب یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	pkg, err := decodeTemplatePackage(manifest)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	var meta CatalogMetadata
	_ = json.Unmarshal(metadataRaw, &meta)
	if meta.MinEngineVersion == 0 {
		meta.MinEngineVersion = storefrontEngineVersion
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogState(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	if err := validateCatalogRequirementsWith(ctx, tx, tenantID, meta); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_template_installations(tenant_id,template_id,version_id,manifest_snapshot,package_version)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(tenant_id) DO UPDATE SET template_id=$2,version_id=$3,manifest_snapshot=$4,package_version=$5,updated_at=NOW()`, tenantID, templateID, versionID, manifest, pkg.Version); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_settings(tenant_id,template_key,theme_color) VALUES($1,$2,$3)
		ON CONFLICT(tenant_id) DO UPDATE SET template_key=$2,theme_color=$3,updated_at=NOW()`, tenantID, pkg.Key, pkg.Design.AccentColor); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	template, err := scanStorefrontTemplate(s.db.QueryRow(ctx, `SELECT id,tenant_id,source,created_at,published_at,manifest,NULL::jsonb,
		catalog_category,catalog_tags,preview_image_url,gallery_image_urls,release_notes,min_engine_version,max_engine_version,required_module_keys,is_featured FROM storefront_templates WHERE id=$1`, templateID), tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	template.InstalledVersion = pkg.Version
	template.UpdateAvailable = template.Package.Version > pkg.Version
	template.Compatible = true
	return template, nil
}

func (s *Service) InstallMarketplaceModuleVersion(ctx context.Context, tenantID, moduleID, versionID uuid.UUID) (*StorefrontModule, error) {
	if _, err := s.ListMarketplaceCatalogVersions(ctx, tenantID, moduleID, "modules"); err != nil {
		return nil, err
	}
	var manifest, metadataRaw []byte
	if err := s.db.QueryRow(ctx, `SELECT manifest,catalog_metadata FROM storefront_module_catalog_versions WHERE id=$1 AND module_id=$2`, versionID, moduleID).Scan(&manifest, &metadataRaw); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_CATALOG_VERSION_NOT_FOUND", "نسخه ماژول یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	pkg, err := decodeModulePackage(manifest)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	var meta CatalogMetadata
	_ = json.Unmarshal(metadataRaw, &meta)
	if meta.MinEngineVersion == 0 {
		meta.MinEngineVersion = storefrontEngineVersion
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogState(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	if err := validateCatalogRequirementsWith(ctx, tx, tenantID, meta); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_module_installations(tenant_id,package_id,enabled,sort_order,version_id,manifest_snapshot,package_version)
		VALUES($1,$2,TRUE,0,$3,$4,$5) ON CONFLICT(tenant_id,package_id) DO UPDATE SET enabled=TRUE,version_id=$3,manifest_snapshot=$4,package_version=$5,updated_at=NOW()`,
		tenantID, moduleID, versionID, manifest, pkg.Version); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	module, err := scanStorefrontModule(s.db.QueryRow(ctx, `SELECT `+moduleSelect+` FROM storefront_module_packages p
		LEFT JOIN storefront_module_installations i ON i.package_id=p.id AND i.tenant_id=$2 WHERE p.id=$1`, moduleID, tenantID), tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	module.InstalledVersion = pkg.Version
	module.UpdateAvailable = module.Package.Version > pkg.Version
	module.Compatible = true
	return module, nil
}

func (s *Service) RestoreCatalogVersion(ctx context.Context, adminID, itemID, versionID uuid.UUID, kind string) error {
	table, versionTable, fk := catalogTables(kind)
	if table == "" {
		return apperror.ErrInvalidID
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return err
	}
	var raw, metadataRaw []byte
	var currentVersion int
	if err := tx.QueryRow(ctx, `SELECT v.manifest,v.catalog_metadata,p.package_version FROM `+versionTable+` v JOIN `+table+` p ON p.id=v.`+fk+`
		WHERE v.id=$1 AND v.`+fk+`=$2 AND p.tenant_id IS NULL FOR UPDATE OF p`, versionID, itemID).Scan(&raw, &metadataRaw, &currentVersion); errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHOP_CATALOG_VERSION_NOT_FOUND", "نسخه کتابخانه یافت نشد", 404)
	} else if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	var name, description string
	if kind == "templates" {
		var pkg TemplatePackage
		if err := json.Unmarshal(raw, &pkg); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		pkg.Version = currentVersion + 1
		name, description = pkg.Name, pkg.Description
		raw, _ = json.Marshal(pkg)
	} else {
		var pkg ModulePackage
		if err := json.Unmarshal(raw, &pkg); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		pkg.Version = currentVersion + 1
		name, description = pkg.Name, pkg.Description
		raw, _ = json.Marshal(pkg)
	}
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET name=$2,description=$3,package_version=$4,draft_manifest=$5,draft_catalog_metadata=$6,updated_at=NOW() WHERE id=$1`, itemID, name, description, currentVersion+1, raw, metadataRaw); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	auditItem, err := loadCatalogAuditItem(ctx, tx, kind, itemID)
	if err != nil {
		return err
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "version_restored", kind, itemID, auditItem, map[string]string{"version_id": versionID.String()}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func catalogTables(kind string) (table, versions, fk string) {
	switch kind {
	case "templates":
		return "storefront_templates", "storefront_template_catalog_versions", "template_id"
	case "modules":
		return "storefront_module_packages", "storefront_module_catalog_versions", "module_id"
	default:
		return "", "", ""
	}
}
