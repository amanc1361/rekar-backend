package shop

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"io"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	storefrontArchiveKind      = "rekar-storefront-archive"
	maxStorefrontArchiveBytes  = 64 << 20
	maxStorefrontArchiveMedia  = 50
	maxStorefrontArchiveEntry  = 16 << 20
	maxStorefrontArchiveFiles  = 2 + maxStorefrontArchiveMedia*3
	storefrontArchiveMediaRoot = "media"
)

var archiveVariantNames = []string{"thumb", "card", "large"}

type ArchiveVariant struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SourceURL string `json:"source_url"`
}

type ArchiveMedia struct {
	SourceID     uuid.UUID                 `json:"source_id"`
	OriginalName string                    `json:"original_name"`
	AltText      string                    `json:"alt_text"`
	Width        int                       `json:"width"`
	Height       int                       `json:"height"`
	SizeBytes    int64                     `json:"size_bytes"`
	Variants     map[string]ArchiveVariant `json:"variants"`
}

type StorefrontArchiveManifest struct {
	SchemaVersion int            `json:"schema_version"`
	Kind          string         `json:"kind"`
	Media         []ArchiveMedia `json:"media"`
}

type parsedStorefrontArchive struct {
	Manifest  StorefrontArchiveManifest
	BundleRaw []byte
	Files     map[string][]byte
}

func archiveToken(id uuid.UUID, variant string) string {
	return fmt.Sprintf("rekar-media://%s/%s", id, variant)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readStorageFile(ctx context.Context, files interface {
	Open(context.Context, string) (io.ReadCloser, error)
}, key string) ([]byte, error) {
	reader, err := files.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxStorefrontArchiveEntry+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxStorefrontArchiveEntry {
		return nil, rule("SHOP_ARCHIVE_MEDIA_SIZE", "حجم یکی از تصاویر بسته بیش از حد مجاز است")
	}
	return data, nil
}

func (s *Service) ExportBundleArchive(ctx context.Context, tenantID uuid.UUID) ([]byte, error) {
	if s.files == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	bundle, err := s.ExportBundle(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	bundleRaw, _ := json.Marshal(bundle)
	media, err := s.ListMedia(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	manifest := StorefrontArchiveManifest{SchemaVersion: 1, Kind: storefrontArchiveKind, Media: make([]ArchiveMedia, 0)}
	assets := make(map[string][]byte)
	for _, item := range media {
		urls := []string{item.ThumbURL, item.CardURL, item.LargeURL}
		used := false
		for _, url := range urls {
			used = used || (url != "" && bytes.Contains(bundleRaw, []byte(url)))
		}
		if !used {
			continue
		}
		if len(manifest.Media) >= maxStorefrontArchiveMedia {
			return nil, rule("SHOP_ARCHIVE_MEDIA_LIMIT", "هر بسته حداکثر ۵۰ تصویر استفاده‌شده دارد")
		}
		if len(item.StorageKeys) != len(archiveVariantNames) {
			return nil, apperror.New("SHOP_ARCHIVE_MEDIA_KEYS", "اطلاعات ذخیره‌سازی یکی از تصاویر کامل نیست", 422)
		}
		entry := ArchiveMedia{SourceID: item.ID, OriginalName: item.OriginalName, AltText: item.AltText, Width: item.Width, Height: item.Height, SizeBytes: item.SizeBytes, Variants: make(map[string]ArchiveVariant, 3)}
		for index, variant := range archiveVariantNames {
			data, err := readStorageFile(ctx, s.files, item.StorageKeys[index])
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
			assetPath := fmt.Sprintf("%s/%s/%s.jpg", storefrontArchiveMediaRoot, item.ID, variant)
			assets[assetPath] = data
			entry.Variants[variant] = ArchiveVariant{Path: assetPath, SHA256: sha256Hex(data), SourceURL: urls[index]}
			bundleRaw = bytes.ReplaceAll(bundleRaw, []byte(urls[index]), []byte(archiveToken(item.ID, variant)))
		}
		manifest.Media = append(manifest.Media, entry)
	}
	manifestRaw, _ := json.Marshal(manifest)
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	write := func(name string, data []byte) error {
		entry, err := writer.Create(name)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	if err := write("archive.json", manifestRaw); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := write("bundle.json", bundleRaw); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for _, mediaItem := range manifest.Media {
		for _, variant := range archiveVariantNames {
			spec := mediaItem.Variants[variant]
			if err := write(spec.Path, assets[spec.Path]); err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if output.Len() > maxStorefrontArchiveBytes {
		return nil, rule("SHOP_ARCHIVE_SIZE", "حجم بسته کامل فروشگاه حداکثر ۶۴ مگابایت است")
	}
	return output.Bytes(), nil
}

func decodeArchiveManifest(raw []byte) (*StorefrontArchiveManifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var manifest StorefrontArchiveManifest
	if err := decoder.Decode(&manifest); err != nil {
		return nil, rule("SHOP_ARCHIVE_MANIFEST", "فهرست رسانه‌های بسته معتبر نیست")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, rule("SHOP_ARCHIVE_MANIFEST", "فهرست رسانه‌های بسته فقط باید یک شیء JSON داشته باشد")
	}
	if manifest.SchemaVersion != 1 || manifest.Kind != storefrontArchiveKind || len(manifest.Media) > maxStorefrontArchiveMedia {
		return nil, rule("SHOP_ARCHIVE_SCHEMA", "نوع، نسخه یا تعداد رسانه‌های بسته پشتیبانی نمی‌شود")
	}
	return &manifest, nil
}

func parseStorefrontArchive(raw []byte) (*parsedStorefrontArchive, error) {
	if len(raw) == 0 || len(raw) > maxStorefrontArchiveBytes {
		return nil, rule("SHOP_ARCHIVE_SIZE", "حجم بسته کامل فروشگاه حداکثر ۶۴ مگابایت است")
	}
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(reader.File) > maxStorefrontArchiveFiles {
		return nil, rule("SHOP_ARCHIVE_ZIP", "فایل ZIP بسته فروشگاه معتبر نیست")
	}
	entries := make(map[string][]byte, len(reader.File))
	var total int64
	for _, file := range reader.File {
		name := file.Name
		if file.FileInfo().IsDir() || path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") {
			return nil, rule("SHOP_ARCHIVE_PATH", "یکی از مسیرهای داخل بسته ناامن است")
		}
		if _, duplicate := entries[name]; duplicate {
			return nil, rule("SHOP_ARCHIVE_DUPLICATE", "مسیر تکراری داخل بسته وجود دارد")
		}
		if file.UncompressedSize64 > maxStorefrontArchiveEntry {
			return nil, rule("SHOP_ARCHIVE_ENTRY_SIZE", "حجم یکی از فایل‌های داخل بسته بیش از حد مجاز است")
		}
		opened, err := file.Open()
		if err != nil {
			return nil, rule("SHOP_ARCHIVE_ZIP", "خواندن یکی از فایل‌های بسته ممکن نیست")
		}
		data, readErr := io.ReadAll(io.LimitReader(opened, maxStorefrontArchiveEntry+1))
		closeErr := opened.Close()
		if readErr != nil || closeErr != nil || len(data) > maxStorefrontArchiveEntry {
			return nil, rule("SHOP_ARCHIVE_ENTRY_SIZE", "خواندن یکی از فایل‌های بسته ممکن نیست")
		}
		total += int64(len(data))
		if total > maxStorefrontArchiveBytes {
			return nil, rule("SHOP_ARCHIVE_EXPANDED_SIZE", "حجم بازشده بسته بیش از حد مجاز است")
		}
		entries[name] = data
	}
	manifest, err := decodeArchiveManifest(entries["archive.json"])
	if err != nil {
		return nil, err
	}
	bundleRaw := entries["bundle.json"]
	if len(bundleRaw) == 0 || len(bundleRaw) > 512<<10 {
		return nil, rule("SHOP_BUNDLE_SIZE", "حجم اطلاعات قالب بسته حداکثر ۵۱۲ کیلوبایت است")
	}
	expected := map[string]bool{"archive.json": true, "bundle.json": true}
	seenIDs := make(map[uuid.UUID]bool, len(manifest.Media))
	for index := range manifest.Media {
		item := &manifest.Media[index]
		item.OriginalName = cleanMediaName(item.OriginalName)
		alt, err := cleanMediaAlt(item.AltText)
		if err != nil {
			return nil, err
		}
		item.AltText = alt
		if item.SourceID == uuid.Nil || seenIDs[item.SourceID] || len(item.Variants) != 3 || item.Width <= 0 || item.Height <= 0 || item.Width*item.Height > 40_000_000 || item.SizeBytes < 0 {
			return nil, rule("SHOP_ARCHIVE_MEDIA", "اطلاعات یکی از تصاویر بسته معتبر نیست")
		}
		seenIDs[item.SourceID] = true
		for _, variant := range archiveVariantNames {
			spec, ok := item.Variants[variant]
			data, exists := entries[spec.Path]
			spec.SHA256 = strings.ToLower(spec.SHA256)
			if !ok || !exists || path.Clean(spec.Path) != spec.Path || !strings.HasPrefix(spec.Path, storefrontArchiveMediaRoot+"/") || len(spec.SHA256) != 64 || sha256Hex(data) != spec.SHA256 || !safeModuleLink(spec.SourceURL) {
				return nil, rule("SHOP_ARCHIVE_MEDIA", "فایل یا امضای یکی از تصاویر بسته معتبر نیست")
			}
			config, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || format != "jpeg" || config.Width <= 0 || config.Height <= 0 || config.Width*config.Height > 40_000_000 {
				return nil, rule("SHOP_ARCHIVE_MEDIA", "یکی از فایل‌های رسانه‌ای تصویر JPEG معتبر نیست")
			}
			expected[spec.Path] = true
			item.Variants[variant] = spec
		}
	}
	if len(expected) != len(entries) {
		return nil, rule("SHOP_ARCHIVE_EXTRA_FILE", "فایل ناشناخته داخل بسته فروشگاه وجود دارد")
	}
	return &parsedStorefrontArchive{Manifest: *manifest, BundleRaw: bundleRaw, Files: entries}, nil
}

func destinationMediaID(tenantID, sourceID uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(tenantID, []byte(sourceID.String()))
}

func verifyExistingArchiveMedia(ctx context.Context, files interface {
	Open(context.Context, string) (io.ReadCloser, error)
}, item *StorefrontMedia, spec ArchiveMedia, archiveFiles map[string][]byte) error {
	if len(item.StorageKeys) != 3 {
		return rule("SHOP_ARCHIVE_MEDIA_CONFLICT", "نسخه موجود یکی از تصاویر قابل تطبیق نیست")
	}
	for index, variant := range archiveVariantNames {
		data, err := readStorageFile(ctx, files, item.StorageKeys[index])
		if err != nil || sha256Hex(data) != spec.Variants[variant].SHA256 {
			return rule("SHOP_ARCHIVE_MEDIA_CONFLICT", "شناسه یک تصویر موجود است اما محتوای آن متفاوت است")
		}
	}
	return nil
}

func replaceArchiveTokens(raw []byte, media ArchiveMedia, urls map[string]string) []byte {
	for _, variant := range archiveVariantNames {
		raw = bytes.ReplaceAll(raw, []byte(archiveToken(media.SourceID, variant)), []byte(urls[variant]))
	}
	return raw
}

func (s *Service) PreviewBundleArchive(ctx context.Context, tenantID uuid.UUID, raw []byte) (*BundlePreview, error) {
	if s.files == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	archive, err := parseStorefrontArchive(raw)
	if err != nil {
		return nil, err
	}
	hydrated := append([]byte(nil), archive.BundleRaw...)
	mediaCreates, mediaUnchanged := 0, 0
	for _, spec := range archive.Manifest.Media {
		id := destinationMediaID(tenantID, spec.SourceID)
		item, err := scanMedia(s.db.QueryRow(ctx, `SELECT `+mediaColumns+` FROM storefront_media WHERE tenant_id=$1 AND id=$2`, tenantID, id))
		urls := make(map[string]string, 3)
		if errors.Is(err, pgx.ErrNoRows) {
			mediaCreates++
			for _, variant := range archiveVariantNames {
				urls[variant] = fmt.Sprintf("https://portable.invalid/%s/%s/%s.jpg", tenantID, id, variant)
			}
		} else if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		} else {
			if err := verifyExistingArchiveMedia(ctx, s.files, item, spec, archive.Files); err != nil {
				return nil, err
			}
			mediaUnchanged++
			urls = map[string]string{"thumb": item.ThumbURL, "card": item.CardURL, "large": item.LargeURL}
		}
		hydrated = replaceArchiveTokens(hydrated, spec, urls)
	}
	bundle, err := decodeStorefrontBundle(hydrated)
	if err != nil {
		return nil, err
	}
	preview, err := buildBundlePreview(ctx, s.db, tenantID, bundle)
	if err != nil {
		return nil, err
	}
	preview.MediaCreates = mediaCreates
	preview.MediaUnchanged = mediaUnchanged
	return preview, nil
}

func (s *Service) ImportBundleArchive(ctx context.Context, tenantID, userID uuid.UUID, raw []byte) (*BundleImportResult, error) {
	if s.files == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	archive, err := parseStorefrontArchive(raw)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	createdKeys := make([]string, 0)
	cleanup := func() {
		for _, key := range createdKeys {
			_ = s.files.Delete(ctx, key)
		}
	}
	committed := false
	defer func() {
		if !committed {
			cleanup()
		}
	}()
	hydrated := append([]byte(nil), archive.BundleRaw...)
	mediaCreated := 0
	for _, spec := range archive.Manifest.Media {
		id := destinationMediaID(tenantID, spec.SourceID)
		item, scanErr := scanMedia(tx.QueryRow(ctx, `SELECT `+mediaColumns+` FROM storefront_media WHERE tenant_id=$1 AND id=$2`, tenantID, id))
		if scanErr == nil {
			if err := verifyExistingArchiveMedia(ctx, s.files, item, spec, archive.Files); err != nil {
				return nil, err
			}
			hydrated = replaceArchiveTokens(hydrated, spec, map[string]string{"thumb": item.ThumbURL, "card": item.CardURL, "large": item.LargeURL})
			continue
		}
		if !errors.Is(scanErr, pgx.ErrNoRows) {
			return nil, apperror.ErrInternal.Wrap(scanErr)
		}
		keys := make([]string, 0, 3)
		urls := make(map[string]string, 3)
		for _, variant := range archiveVariantNames {
			asset := archive.Files[spec.Variants[variant].Path]
			key, err := s.files.Save(ctx, fmt.Sprintf("storefront/%s/media/%s", tenantID, id), variant+".jpg", "image/jpeg", bytes.NewReader(asset))
			if err != nil {
				return nil, apperror.ErrInternal.Wrap(err)
			}
			keys = append(keys, key)
			createdKeys = append(createdKeys, key)
			urls[variant] = s.files.URL(key)
		}
		if !safeModuleLink(urls["large"]) || urls["thumb"] == "" || urls["card"] == "" {
			return nil, apperror.New("SHOP_MEDIA_PUBLIC_URL", "نشانی عمومی ذخیره‌سازی برای تصاویر فروشگاه پیکربندی نشده است", 503)
		}
		keysJSON, _ := json.Marshal(keys)
		item, err = scanMedia(tx.QueryRow(ctx, `INSERT INTO storefront_media
			(id,tenant_id,original_name,alt_text,thumb_url,card_url,large_url,storage_keys,width,height,size_bytes,created_by)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING `+mediaColumns,
			id, tenantID, spec.OriginalName, spec.AltText, urls["thumb"], urls["card"], urls["large"], keysJSON, spec.Width, spec.Height, spec.SizeBytes, userID))
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		mediaCreated++
		hydrated = replaceArchiveTokens(hydrated, spec, urls)
	}
	bundle, err := decodeStorefrontBundle(hydrated)
	if err != nil {
		return nil, err
	}
	result, err := importBundleTx(ctx, tx, tenantID, userID, bundle)
	if err != nil {
		return nil, err
	}
	result.Media = mediaCreated
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	committed = true
	return result, nil
}
