package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/imageproc"
)

const maxStorefrontMedia = 200

type StorefrontMedia struct {
	ID           uuid.UUID `json:"id"`
	OriginalName string    `json:"original_name"`
	AltText      string    `json:"alt_text"`
	ThumbURL     string    `json:"thumb_url"`
	CardURL      string    `json:"card_url"`
	LargeURL     string    `json:"large_url"`
	Width        int       `json:"width"`
	Height       int       `json:"height"`
	SizeBytes    int64     `json:"size_bytes"`
	CreatedAt    time.Time `json:"created_at"`
	StorageKeys  []string  `json:"-"`
}

const mediaColumns = `id,original_name,alt_text,thumb_url,card_url,large_url,width,height,size_bytes,created_at,storage_keys`

func scanMedia(row pgx.Row) (*StorefrontMedia, error) {
	var out StorefrontMedia
	var keys []byte
	if err := row.Scan(&out.ID, &out.OriginalName, &out.AltText, &out.ThumbURL, &out.CardURL, &out.LargeURL, &out.Width, &out.Height, &out.SizeBytes, &out.CreatedAt, &keys); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(keys, &out.StorageKeys); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) ListMedia(ctx context.Context, tenantID uuid.UUID) ([]StorefrontMedia, error) {
	rows, err := s.db.Query(ctx, `SELECT `+mediaColumns+` FROM storefront_media WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]StorefrontMedia, 0)
	for rows.Next() {
		item, err := scanMedia(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}

func cleanMediaName(name string) string {
	name = strings.TrimSpace(filepath.Base(name))
	if name == "." || name == "" {
		return "image"
	}
	if utf8.RuneCountInString(name) > 255 {
		name = string([]rune(name)[:255])
	}
	return name
}

func cleanMediaAlt(alt string) (string, error) {
	alt = strings.TrimSpace(alt)
	if utf8.RuneCountInString(alt) > 300 {
		return "", rule("SHOP_MEDIA_ALT", "متن جایگزین تصویر حداکثر ۳۰۰ نویسه است")
	}
	return alt, nil
}

func (s *Service) UploadMedia(ctx context.Context, tenantID, userID uuid.UUID, filename, alt string, size int64, reader io.Reader) (*StorefrontMedia, error) {
	if s.files == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	alt, err := cleanMediaAlt(alt)
	if err != nil {
		return nil, err
	}
	var count int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM storefront_media WHERE tenant_id=$1`, tenantID).Scan(&count); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if count >= maxStorefrontMedia {
		return nil, rule("SHOP_MEDIA_LIMIT", "هر فروشگاه حداکثر ۲۰۰ تصویر در کتابخانه رسانه دارد")
	}
	variants, err := imageproc.Process(reader, imageproc.DefaultSizes)
	if err != nil {
		return nil, apperror.New("SHOP_MEDIA_INVALID", err.Error(), 400)
	}
	id := uuid.New()
	prefix := fmt.Sprintf("storefront/%s/media/%s", tenantID, id)
	keys := make([]string, 0, len(variants))
	urls := make(map[string]string, len(variants))
	var width, height int
	cleanup := func() {
		for _, key := range keys {
			_ = s.files.Delete(ctx, key)
		}
	}
	for _, variant := range variants {
		key, err := s.files.Save(ctx, prefix, variant.Name+".jpg", variant.Type, bytes.NewReader(variant.Data))
		if err != nil {
			cleanup()
			return nil, apperror.ErrInternal.Wrap(err)
		}
		keys = append(keys, key)
		urls[variant.Name] = s.files.URL(key)
		if variant.Name == "large" {
			width, height = variant.Width, variant.Height
		}
	}
	if !safeModuleLink(urls["large"]) || urls["thumb"] == "" || urls["card"] == "" {
		cleanup()
		return nil, apperror.New("SHOP_MEDIA_PUBLIC_URL", "نشانی عمومی ذخیره‌سازی برای تصاویر فروشگاه پیکربندی نشده است", 503)
	}
	keysJSON, _ := json.Marshal(keys)
	item, err := scanMedia(s.db.QueryRow(ctx, `INSERT INTO storefront_media
		(id,tenant_id,original_name,alt_text,thumb_url,card_url,large_url,storage_keys,width,height,size_bytes,created_by)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING `+mediaColumns,
		id, tenantID, cleanMediaName(filename), alt, urls["thumb"], urls["card"], urls["large"], keysJSON, width, height, size, userID))
	if err != nil {
		cleanup()
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return item, nil
}

func (s *Service) UpdateMediaAlt(ctx context.Context, tenantID, id uuid.UUID, alt string) (*StorefrontMedia, error) {
	alt, err := cleanMediaAlt(alt)
	if err != nil {
		return nil, err
	}
	item, err := scanMedia(s.db.QueryRow(ctx, `UPDATE storefront_media SET alt_text=$1 WHERE tenant_id=$2 AND id=$3 RETURNING `+mediaColumns, alt, tenantID, id))
	if err == pgx.ErrNoRows {
		return nil, apperror.New("SHOP_MEDIA_NOT_FOUND", "تصویر یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return item, nil
}

func (s *Service) DeleteMedia(ctx context.Context, tenantID, id uuid.UUID) error {
	if s.files == nil {
		return apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	item, err := scanMedia(s.db.QueryRow(ctx, `SELECT `+mediaColumns+` FROM storefront_media WHERE tenant_id=$1 AND id=$2`, tenantID, id))
	if err == pgx.ErrNoRows {
		return apperror.New("SHOP_MEDIA_NOT_FOUND", "تصویر یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	var used bool
	err = s.db.QueryRow(ctx, `SELECT
		EXISTS(SELECT 1 FROM storefront_pages WHERE tenant_id=$1 AND
			(strpos(published_manifest::text,$2)>0 OR strpos(COALESCE(draft_manifest::text,''),$2)>0)) OR
		EXISTS(SELECT 1 FROM storefront_templates WHERE tenant_id=$1 AND
			(strpos(manifest::text,$2)>0 OR strpos(COALESCE(draft_manifest::text,''),$2)>0)) OR
		EXISTS(SELECT 1 FROM storefront_settings WHERE tenant_id=$1 AND (logo_url=$2 OR cover_url=$2))`, tenantID, item.LargeURL).Scan(&used)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if used {
		return rule("SHOP_MEDIA_IN_USE", "این تصویر در فروشگاه استفاده شده و تا زمان حذف از صفحه یا قالب قابل حذف نیست")
	}
	for _, key := range item.StorageKeys {
		if err := s.files.Delete(ctx, key); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM storefront_media WHERE tenant_id=$1 AND id=$2`, tenantID, id); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
