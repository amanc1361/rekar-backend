// Package storage — abstraction for file uploads
//
// In phase 4.2: local filesystem implementation.
// In future: can be swapped for S3/MinIO with same interface.
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// privatePrefixes — پوشه‌هایی که فایل خصوصی شرکت در آن‌هاست (بکاپ، پیوست
// تیکت/سند/فاکتور/دارایی ثابت). این‌ها هرگز روی مسیر عمومی /static/uploads
// سرو نمی‌شوند و روی S3 هم ACL عمومی نمی‌گیرند؛ دسترسی فقط از endpoint
// احرازشده‌ی خودشان است. تنها پیشوندهای عمومی فعلی products و storefront
// (تصویر محصول/فروشگاه) هستند.
var privatePrefixes = map[string]bool{
	"backups":             true,
	"ticket-attachments":  true,
	"sales-attachments":   true,
	"fixed-assets":        true,
	"journal-attachments": true,
	"purchase-invoices":   true,
	"sale-invoices":       true,
	"proforma-invoices":   true,
	"purchase-returns":    true,
	"sale-returns":        true,
}

// IsPrivateKey — آیا در مسیر کلید، یکی از پوشه‌های خصوصی هست؟ کلید S3 ممکن
// است پیشوند namespace (مثل rekar/) داشته باشد، پس همه‌ی بخش‌های مسیر
// بررسی می‌شوند، نه فقط بخش اول.
func IsPrivateKey(key string) bool {
	clean := path.Clean("/" + strings.ReplaceAll(key, "\\", "/"))
	for _, seg := range strings.Split(clean, "/") {
		if privatePrefixes[seg] {
			return true
		}
	}
	return false
}

// Storage — interface برای ذخیره فایل
type Storage interface {
	// Save یک فایل را ذخیره می‌کند و کلید (relative path) را برمی‌گرداند
	Save(ctx context.Context, prefix string, filename string, contentType string, reader io.Reader) (key string, err error)

	// Delete یک فایل را حذف می‌کند
	Delete(ctx context.Context, key string) error

	// Open — فایل را برای خواندن باز می‌کند (برای restore/دانلود سمت سرور)
	Open(ctx context.Context, key string) (io.ReadCloser, error)

	// URL — public URL برای دسترسی به فایل
	URL(key string) string
}

// localStorage — ذخیره روی filesystem
type localStorage struct {
	rootDir   string // directory برای ذخیره
	publicURL string // URL prefix برای serve
}

// NewLocal — ذخیره روی filesystem
//
//	rootDir: مسیر فیزیکی، مثل "/var/lib/rekar/uploads"
//	publicURL: prefix URL، مثل "/static/uploads"
func NewLocal(rootDir, publicURL string) (Storage, error) {
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, fmt.Errorf("create root dir: %w", err)
	}
	return &localStorage{
		rootDir:   rootDir,
		publicURL: strings.TrimRight(publicURL, "/"),
	}, nil
}

func (s *localStorage) Save(
	ctx context.Context, prefix string, originalName string, contentType string, reader io.Reader,
) (string, error) {
	// random suffix to avoid collisions + preserve extension
	ext := filepath.Ext(originalName)
	if ext == "" {
		// try from content type
		switch contentType {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/webp":
			ext = ".webp"
		case "image/gif":
			ext = ".gif"
		default:
			ext = ".bin"
		}
	}

	randBuf := make([]byte, 8)
	if _, err := rand.Read(randBuf); err != nil {
		return "", fmt.Errorf("rand: %w", err)
	}
	uniqueName := hex.EncodeToString(randBuf) + ext

	// sanitize prefix (e.g. "products/<tenant_id>")
	cleanPrefix := filepath.Clean(prefix)
	if strings.HasPrefix(cleanPrefix, "..") || strings.HasPrefix(cleanPrefix, "/") {
		return "", fmt.Errorf("invalid prefix")
	}

	dir := filepath.Join(s.rootDir, cleanPrefix)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir: %w", err)
	}

	fullPath := filepath.Join(dir, uniqueName)
	f, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	if _, err := io.Copy(f, reader); err != nil {
		_ = os.Remove(fullPath)
		return "", fmt.Errorf("write file: %w", err)
	}

	key := filepath.ToSlash(filepath.Join(cleanPrefix, uniqueName))
	return key, nil
}

func (s *localStorage) Delete(ctx context.Context, key string) error {
	cleanKey := filepath.Clean(key)
	if strings.HasPrefix(cleanKey, "..") || strings.HasPrefix(cleanKey, "/") {
		return fmt.Errorf("invalid key")
	}
	fullPath := filepath.Join(s.rootDir, cleanKey)
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete file: %w", err)
	}
	return nil
}

func (s *localStorage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	cleanKey := filepath.Clean(key)
	if strings.HasPrefix(cleanKey, "..") || strings.HasPrefix(cleanKey, "/") {
		return nil, fmt.Errorf("invalid key")
	}
	fullPath := filepath.Join(s.rootDir, cleanKey)
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	return f, nil
}

func (s *localStorage) URL(key string) string {
	if key == "" {
		return ""
	}
	return s.publicURL + "/" + strings.TrimLeft(filepath.ToSlash(key), "/")
}

// RootDir — برای serve کردن فایل‌ها (مورد استفاده static file server)
func (s *localStorage) RootDir() string { return s.rootDir }
