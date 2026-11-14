package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

var pageSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
var pageBlockIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type PageBlock struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title,omitempty"`
	Text     string `json:"text,omitempty"`
	Label    string `json:"label,omitempty"`
	URL      string `json:"url,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
}

type PagePackage struct {
	SchemaVersion   int         `json:"schema_version"`
	Slug            string      `json:"slug"`
	Title           string      `json:"title"`
	MetaTitle       string      `json:"meta_title,omitempty"`
	MetaDescription string      `json:"meta_description,omitempty"`
	Blocks          []PageBlock `json:"blocks"`
}

type StorefrontPage struct {
	ID               uuid.UUID    `json:"id"`
	IsPublished      bool         `json:"is_published"`
	HasDraft         bool         `json:"has_draft"`
	CreatedAt        time.Time    `json:"created_at"`
	PublishedAt      *time.Time   `json:"published_at,omitempty"`
	Package          PagePackage  `json:"package"`
	PublishedPackage *PagePackage `json:"published_package,omitempty"`
}

type PageVersion struct {
	ID          uuid.UUID   `json:"id"`
	Revision    int         `json:"revision"`
	PublishedAt time.Time   `json:"published_at"`
	Package     PagePackage `json:"package"`
}

type PublicPageSummary struct {
	Slug            string    `json:"slug"`
	Title           string    `json:"title"`
	MetaDescription string    `json:"meta_description,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (s *Service) PublicPages(ctx context.Context, subdomain string) ([]PublicPageSummary, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT slug, published_manifest->>'title',
		COALESCE(published_manifest->>'meta_description',''), updated_at
		FROM storefront_pages WHERE tenant_id=$1 AND is_published ORDER BY published_manifest->>'title'`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	pages := make([]PublicPageSummary, 0)
	for rows.Next() {
		var page PublicPageSummary
		if err := rows.Scan(&page.Slug, &page.Title, &page.MetaDescription, &page.UpdatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		pages = append(pages, page)
	}
	return pages, rows.Err()
}

func decodePagePackage(raw []byte) (*PagePackage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var pkg PagePackage
	if err := decoder.Decode(&pkg); err != nil {
		return nil, rule("SHOP_PAGE_JSON", "ساختار صفحه معتبر نیست")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, rule("SHOP_PAGE_JSON", "ساختار صفحه فقط باید یک شیء JSON باشد")
	}
	if err := validatePagePackage(&pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

func validatePagePackage(pkg *PagePackage) error {
	pkg.Slug = strings.ToLower(strings.TrimSpace(pkg.Slug))
	pkg.Title = strings.TrimSpace(pkg.Title)
	pkg.MetaTitle = strings.TrimSpace(pkg.MetaTitle)
	pkg.MetaDescription = strings.TrimSpace(pkg.MetaDescription)
	if pkg.SchemaVersion != 1 || !pageSlugPattern.MatchString(pkg.Slug) {
		return rule("SHOP_PAGE_SLUG", "شناسه صفحه باید ۲ تا ۶۴ نویسه انگلیسی، عدد یا خط تیره باشد")
	}
	if pkg.Title == "" || len([]rune(pkg.Title)) > 160 || len([]rune(pkg.MetaTitle)) > 200 || len([]rune(pkg.MetaDescription)) > 500 {
		return rule("SHOP_PAGE_METADATA", "عنوان یا تنظیمات SEO صفحه معتبر نیست")
	}
	if len(pkg.Blocks) == 0 || len(pkg.Blocks) > 30 {
		return rule("SHOP_PAGE_BLOCKS", "صفحه باید ۱ تا ۳۰ بلوک داشته باشد")
	}
	seen := map[string]bool{}
	for i := range pkg.Blocks {
		block := &pkg.Blocks[i]
		block.ID = strings.ToLower(strings.TrimSpace(block.ID))
		block.Title = strings.TrimSpace(block.Title)
		block.Text = strings.TrimSpace(block.Text)
		block.Label = strings.TrimSpace(block.Label)
		block.URL = strings.TrimSpace(block.URL)
		block.ImageURL = strings.TrimSpace(block.ImageURL)
		if !pageBlockIDPattern.MatchString(block.ID) || seen[block.ID] {
			return rule("SHOP_PAGE_BLOCK_ID", "شناسه بلوک صفحه نامعتبر یا تکراری است")
		}
		seen[block.ID] = true
		switch block.Kind {
		case "heading":
			if block.Title == "" || len([]rune(block.Title)) > 160 {
				return rule("SHOP_PAGE_BLOCK", "عنوان بلوک معتبر نیست")
			}
		case "text":
			if block.Text == "" || len([]rune(block.Text)) > 5000 {
				return rule("SHOP_PAGE_BLOCK", "متن بلوک معتبر نیست")
			}
		case "callout":
			if block.Text == "" || len([]rune(block.Title)) > 100 || len([]rune(block.Text)) > 1000 {
				return rule("SHOP_PAGE_BLOCK", "محتوای کادر برجسته معتبر نیست")
			}
		case "cta":
			if block.Label == "" || len([]rune(block.Label)) > 50 || !safeModuleLink(block.URL) {
				return rule("SHOP_PAGE_BLOCK", "دکمه صفحه باید متن و پیوند داخلی یا HTTPS معتبر داشته باشد")
			}
		case "image":
			if !safeModuleLink(block.ImageURL) || len([]rune(block.Title)) > 160 {
				return rule("SHOP_PAGE_BLOCK", "تصویر صفحه باید نشانی داخلی یا HTTPS معتبر داشته باشد")
			}
		default:
			return rule("SHOP_PAGE_BLOCK_KIND", "نوع بلوک صفحه پشتیبانی نمی‌شود")
		}
	}
	return nil
}

func scanStorefrontPage(row pgx.Row) (*StorefrontPage, error) {
	var out StorefrontPage
	var published, draft []byte
	if err := row.Scan(&out.ID, &out.IsPublished, &out.CreatedAt, &out.PublishedAt, &published, &draft); err != nil {
		return nil, err
	}
	var publishedPkg PagePackage
	if err := json.Unmarshal(published, &publishedPkg); err != nil {
		return nil, err
	}
	out.PublishedPackage = &publishedPkg
	out.Package = publishedPkg
	if len(draft) > 0 {
		if err := json.Unmarshal(draft, &out.Package); err != nil {
			return nil, err
		}
		out.HasDraft = true
	}
	return &out, nil
}

const pageSelect = `id,is_published,created_at,published_at,published_manifest,draft_manifest`

func (s *Service) ListPages(ctx context.Context, tenantID uuid.UUID) ([]StorefrontPage, error) {
	rows, err := s.db.Query(ctx, `SELECT `+pageSelect+` FROM storefront_pages WHERE tenant_id=$1 ORDER BY title`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]StorefrontPage, 0)
	for rows.Next() {
		page, err := scanStorefrontPage(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, *page)
	}
	return out, rows.Err()
}

func (s *Service) SavePage(ctx context.Context, tenantID, userID uuid.UUID, raw []byte) (*StorefrontPage, error) {
	pkg, err := decodePagePackage(raw)
	if err != nil {
		return nil, err
	}
	manifest, _ := json.Marshal(pkg)
	page, err := scanStorefrontPage(s.db.QueryRow(ctx, `INSERT INTO storefront_pages
		(tenant_id,slug,title,published_manifest,draft_manifest,created_by) VALUES($1,$2,$3,$4,$4,$5)
		ON CONFLICT(tenant_id,slug) DO UPDATE SET title=EXCLUDED.title,draft_manifest=EXCLUDED.draft_manifest,updated_at=NOW()
		RETURNING `+pageSelect, tenantID, pkg.Slug, pkg.Title, manifest, userID))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return page, nil
}

func (s *Service) PublishPage(ctx context.Context, tenantID, userID, id uuid.UUID) (*StorefrontPage, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	var manifest []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(draft_manifest,published_manifest) FROM storefront_pages WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, id, tenantID).Scan(&manifest); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_PAGE_NOT_FOUND", "صفحه یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE storefront_pages SET published_manifest=$1,draft_manifest=NULL,is_published=TRUE,published_at=NOW(),updated_at=NOW() WHERE id=$2`, manifest, id); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_page_versions(page_id,tenant_id,revision,manifest,published_by)
		SELECT $1,$2,COALESCE(MAX(revision),0)+1,$3,$4 FROM storefront_page_versions WHERE page_id=$1`, id, tenantID, manifest, userID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanStorefrontPage(s.db.QueryRow(ctx, `SELECT `+pageSelect+` FROM storefront_pages WHERE id=$1`, id))
}

func (s *Service) UnpublishPage(ctx context.Context, tenantID, id uuid.UUID) (*StorefrontPage, error) {
	result, err := s.db.Exec(ctx, `UPDATE storefront_pages SET is_published=FALSE,updated_at=NOW() WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if result.RowsAffected() == 0 {
		return nil, apperror.New("SHOP_PAGE_NOT_FOUND", "صفحه یافت نشد", 404)
	}
	return scanStorefrontPage(s.db.QueryRow(ctx, `SELECT `+pageSelect+` FROM storefront_pages WHERE id=$1`, id))
}

func (s *Service) DeletePage(ctx context.Context, tenantID, id uuid.UUID) error {
	var published bool
	if err := s.db.QueryRow(ctx, `SELECT is_published FROM storefront_pages WHERE id=$1 AND tenant_id=$2`, id, tenantID).Scan(&published); errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("SHOP_PAGE_NOT_FOUND", "صفحه یافت نشد", 404)
	} else if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if published {
		return rule("SHOP_PAGE_PUBLISHED", "صفحه منتشرشده را ابتدا از انتشار خارج کنید")
	}
	_, err := s.db.Exec(ctx, `DELETE FROM storefront_pages WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *Service) ListPageVersions(ctx context.Context, tenantID, pageID uuid.UUID) ([]PageVersion, error) {
	rows, err := s.db.Query(ctx, `SELECT v.id,v.revision,v.published_at,v.manifest FROM storefront_page_versions v
		JOIN storefront_pages p ON p.id=v.page_id WHERE v.page_id=$1 AND v.tenant_id=$2 AND p.tenant_id=$2 ORDER BY v.revision DESC`, pageID, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]PageVersion, 0)
	for rows.Next() {
		var version PageVersion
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

func (s *Service) RestorePageVersion(ctx context.Context, tenantID, pageID, versionID uuid.UUID) (*StorefrontPage, error) {
	var manifest []byte
	err := s.db.QueryRow(ctx, `SELECT v.manifest FROM storefront_page_versions v JOIN storefront_pages p ON p.id=v.page_id
		WHERE v.id=$1 AND v.page_id=$2 AND v.tenant_id=$3 AND p.tenant_id=$3`, versionID, pageID, tenantID).Scan(&manifest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_PAGE_VERSION_NOT_FOUND", "نسخه صفحه یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE storefront_pages SET draft_manifest=$1,updated_at=NOW() WHERE id=$2 AND tenant_id=$3`, manifest, pageID, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanStorefrontPage(s.db.QueryRow(ctx, `SELECT `+pageSelect+` FROM storefront_pages WHERE id=$1`, pageID))
}

func (s *Service) PublicPage(ctx context.Context, subdomain, slug string) (*PagePackage, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	var manifest []byte
	err = s.db.QueryRow(ctx, `SELECT published_manifest FROM storefront_pages WHERE tenant_id=$1 AND slug=$2 AND is_published`, tenantID, strings.ToLower(strings.TrimSpace(slug))).Scan(&manifest)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SHOP_PAGE_NOT_FOUND", "صفحه یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	pkg, err := decodePagePackage(manifest)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return pkg, nil
}
