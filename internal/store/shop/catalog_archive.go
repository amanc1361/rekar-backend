package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CatalogArchiveItem struct {
	Kind            string `json:"kind"`
	Key             string `json:"key"`
	Name            string `json:"name"`
	Description     string `json:"description,omitempty"`
	Version         int    `json:"version"`
	ReferencedMedia int    `json:"referenced_media"`
}

type CatalogArchivePreview struct {
	Templates []CatalogArchiveItem `json:"templates"`
	Modules   []CatalogArchiveItem `json:"modules"`
	Media     int                  `json:"media"`
}

type CatalogArchiveImportResult struct {
	Kind     string           `json:"kind"`
	Template *CatalogTemplate `json:"template,omitempty"`
	Module   *CatalogModule   `json:"module,omitempty"`
	Media    int              `json:"media"`
}

type catalogAsset struct {
	ID          uuid.UUID
	ThumbURL    string
	CardURL     string
	LargeURL    string
	StorageKeys []string
	Hashes      map[string]string
}

func catalogPlaceholder(sourceID uuid.UUID, variant string) string {
	return fmt.Sprintf("https://catalog-import.invalid/%s/%s.jpg", sourceID, variant)
}

func hydrateCatalogArchive(archive *parsedStorefrontArchive) (*StorefrontBundle, error) {
	raw := append([]byte(nil), archive.BundleRaw...)
	for _, media := range archive.Manifest.Media {
		urls := make(map[string]string, len(archiveVariantNames))
		for _, variant := range archiveVariantNames {
			urls[variant] = catalogPlaceholder(media.SourceID, variant)
		}
		raw = replaceArchiveTokens(raw, media, urls)
	}
	return decodeStorefrontBundle(raw)
}

func referencedCatalogMedia(raw []byte, archive *parsedStorefrontArchive) []ArchiveMedia {
	out := make([]ArchiveMedia, 0)
	for _, media := range archive.Manifest.Media {
		for _, variant := range archiveVariantNames {
			if bytes.Contains(raw, []byte(catalogPlaceholder(media.SourceID, variant))) {
				out = append(out, media)
				break
			}
		}
	}
	return out
}

func (s *Service) PreviewCatalogArchive(ctx context.Context, raw []byte) (*CatalogArchivePreview, error) {
	_ = ctx
	archive, err := parseStorefrontArchive(raw)
	if err != nil {
		return nil, err
	}
	bundle, err := hydrateCatalogArchive(archive)
	if err != nil {
		return nil, err
	}
	out := &CatalogArchivePreview{Templates: []CatalogArchiveItem{}, Modules: []CatalogArchiveItem{}, Media: len(archive.Manifest.Media)}
	for _, item := range bundle.Templates {
		itemRaw, _ := json.Marshal(item)
		out.Templates = append(out.Templates, CatalogArchiveItem{Kind: "templates", Key: item.Key, Name: item.Name, Description: item.Description, Version: item.Version, ReferencedMedia: len(referencedCatalogMedia(itemRaw, archive))})
	}
	for _, item := range bundle.Modules {
		itemRaw, _ := json.Marshal(item)
		out.Modules = append(out.Modules, CatalogArchiveItem{Kind: "modules", Key: item.Key, Name: item.Name, Description: item.Description, Version: item.Version, ReferencedMedia: len(referencedCatalogMedia(itemRaw, archive))})
	}
	return out, nil
}

func catalogAssetID(media ArchiveMedia) uuid.UUID {
	parts := make([]string, 0, len(archiveVariantNames))
	for _, variant := range archiveVariantNames {
		parts = append(parts, media.Variants[variant].SHA256)
	}
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(strings.Join(parts, ":")))
}

func scanCatalogAsset(row pgx.Row) (*catalogAsset, error) {
	var item catalogAsset
	var keysRaw, hashesRaw []byte
	if err := row.Scan(&item.ID, &item.ThumbURL, &item.CardURL, &item.LargeURL, &keysRaw, &hashesRaw); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(keysRaw, &item.StorageKeys); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(hashesRaw, &item.Hashes); err != nil {
		return nil, err
	}
	return &item, nil
}

func archiveHashes(media ArchiveMedia) map[string]string {
	out := make(map[string]string, len(archiveVariantNames))
	for _, variant := range archiveVariantNames {
		out[variant] = media.Variants[variant].SHA256
	}
	return out
}

func equalHashes(left, right map[string]string) bool {
	for _, variant := range archiveVariantNames {
		if left[variant] == "" || left[variant] != right[variant] {
			return false
		}
	}
	return true
}

func (s *Service) ImportCatalogArchive(ctx context.Context, adminID uuid.UUID, raw []byte, kind, key string, meta CatalogMetadata) (*CatalogArchiveImportResult, error) {
	if s.files == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	if kind != "templates" && kind != "modules" {
		return nil, apperror.ErrInvalidID
	}
	key = strings.TrimSpace(key)
	archive, err := parseStorefrontArchive(raw)
	if err != nil {
		return nil, err
	}
	bundle, err := hydrateCatalogArchive(archive)
	if err != nil {
		return nil, err
	}
	var selectedRaw []byte
	if kind == "templates" {
		for _, item := range bundle.Templates {
			if item.Key == key {
				selectedRaw, _ = json.Marshal(item)
				break
			}
		}
	} else {
		for _, item := range bundle.Modules {
			if item.Key == key {
				selectedRaw, _ = json.Marshal(item)
				break
			}
		}
	}
	if len(selectedRaw) == 0 {
		return nil, apperror.New("SHOP_CATALOG_ARCHIVE_ITEM", "قالب یا ماژول انتخاب‌شده داخل بسته یافت نشد", 404)
	}
	mediaItems := referencedCatalogMedia(selectedRaw, archive)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockStorefrontCatalogAdmin(ctx, tx); err != nil {
		return nil, err
	}
	createdKeys := make([]string, 0)
	committed := false
	defer func() {
		if !committed {
			for _, storageKey := range createdKeys {
				_ = s.files.Delete(ctx, storageKey)
			}
		}
	}()
	createdMedia := 0
	for _, media := range mediaItems {
		id := catalogAssetID(media)
		asset, scanErr := scanCatalogAsset(tx.QueryRow(ctx, `SELECT id,thumb_url,card_url,large_url,storage_keys,hashes FROM storefront_catalog_assets WHERE id=$1`, id))
		if scanErr == nil {
			if !equalHashes(asset.Hashes, archiveHashes(media)) {
				return nil, rule("SHOP_CATALOG_MEDIA_CONFLICT", "محتوای تصویر مرکزی با شناسه موجود سازگار نیست")
			}
		} else if !errors.Is(scanErr, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(scanErr)
		} else {
			keys := make([]string, 0, 3)
			urls := make(map[string]string, 3)
			for _, variant := range archiveVariantNames {
				data := archive.Files[media.Variants[variant].Path]
				storageKey, saveErr := s.files.Save(ctx, fmt.Sprintf("storefront/catalog/media/%s", id), variant+".jpg", "image/jpeg", bytes.NewReader(data))
				if saveErr != nil {
					return nil, apperror.ErrInternal.Wrap(saveErr)
				}
				keys = append(keys, storageKey)
				createdKeys = append(createdKeys, storageKey)
				urls[variant] = s.files.URL(storageKey)
			}
			if !safeModuleLink(urls["thumb"]) || !safeModuleLink(urls["card"]) || !safeModuleLink(urls["large"]) {
				return nil, apperror.New("SHOP_MEDIA_PUBLIC_URL", "نشانی عمومی ذخیره‌سازی برای تصاویر فروشگاه پیکربندی نشده است", 503)
			}
			keysRaw, _ := json.Marshal(keys)
			hashesRaw, _ := json.Marshal(archiveHashes(media))
			asset, err = scanCatalogAsset(tx.QueryRow(ctx, `INSERT INTO storefront_catalog_assets
				(id,original_name,alt_text,thumb_url,card_url,large_url,storage_keys,hashes,width,height,size_bytes,created_by)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
				RETURNING id,thumb_url,card_url,large_url,storage_keys,hashes`, id, media.OriginalName, media.AltText, urls["thumb"], urls["card"], urls["large"], keysRaw, hashesRaw, media.Width, media.Height, media.SizeBytes, adminID))
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
			createdMedia++
		}
		urls := map[string]string{"thumb": asset.ThumbURL, "card": asset.CardURL, "large": asset.LargeURL}
		for _, variant := range archiveVariantNames {
			selectedRaw = bytes.ReplaceAll(selectedRaw, []byte(catalogPlaceholder(media.SourceID, variant)), []byte(urls[variant]))
		}
		if meta.PreviewImageURL == "" {
			meta.PreviewImageURL = asset.CardURL
		}
		if len(meta.GalleryImageURLs) < 6 {
			meta.GalleryImageURLs = append(meta.GalleryImageURLs, asset.LargeURL)
		}
	}
	input := CatalogPackageInput{Package: selectedRaw, CatalogMetadata: meta}
	result := &CatalogArchiveImportResult{Kind: kind, Media: createdMedia}
	if kind == "templates" {
		result.Template, err = saveCatalogTemplate(ctx, tx, adminID, input)
	} else {
		result.Module, err = saveCatalogModule(ctx, tx, adminID, input)
	}
	if err != nil {
		return nil, err
	}
	var auditItem catalogAuditItem
	var itemID uuid.UUID
	if kind == "templates" {
		itemID = result.Template.ID
		auditItem = catalogAuditItem{Key: result.Template.Package.Key, Name: result.Template.Package.Name, Version: result.Template.Package.Version}
	} else {
		itemID = result.Module.ID
		auditItem = catalogAuditItem{Key: result.Module.Package.Key, Name: result.Module.Package.Name, Version: result.Module.Package.Version}
	}
	if err := recordCatalogAudit(ctx, tx, adminID, "archive_imported", kind, itemID, auditItem, map[string]int{"media": createdMedia}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	committed = true
	return result, nil
}
