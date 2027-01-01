// Package storage — S3-compatible implementation
//
// با AWS S3، آروان کلاد (Arvan Object Storage)، MinIO، و هر S3-compatible
// provider دیگری کار می‌کند.
//
// تنظیمات نمونه:
//
//	AWS S3:
//	  STORAGE_PROVIDER=s3
//	  STORAGE_S3_REGION=us-east-1
//	  STORAGE_S3_BUCKET=rekar-uploads
//	  STORAGE_S3_ACCESS_KEY=AKIA...
//	  STORAGE_S3_SECRET_KEY=...
//	  STORAGE_PUBLIC_URL=https://rekar-uploads.s3.amazonaws.com
//
//	آروان کلاد:
//	  STORAGE_PROVIDER=s3
//	  STORAGE_S3_ENDPOINT=https://s3.ir-thr-at1.arvanstorage.ir
//	  STORAGE_S3_REGION=ir-thr-at1
//	  STORAGE_S3_BUCKET=rekar-uploads
//	  STORAGE_S3_ACCESS_KEY=...
//	  STORAGE_S3_SECRET_KEY=...
//	  STORAGE_S3_FORCE_PATH_STYLE=true
//	  STORAGE_PUBLIC_URL=https://rekar-uploads.s3.ir-thr-at1.arvanstorage.ir
//
//	MinIO (self-hosted):
//	  STORAGE_PROVIDER=s3
//	  STORAGE_S3_ENDPOINT=http://minio.local:9000
//	  STORAGE_S3_REGION=us-east-1
//	  STORAGE_S3_BUCKET=rekar
//	  STORAGE_S3_ACCESS_KEY=minioadmin
//	  STORAGE_S3_SECRET_KEY=minioadmin
//	  STORAGE_S3_FORCE_PATH_STYLE=true
//	  STORAGE_PUBLIC_URL=https://cdn.example.com/rekar
package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3Config — تنظیمات لازم برای S3-compatible storage
type S3Config struct {
	// Endpoint — اختیاری. برای AWS S3 خالی بگذارید.
	// برای MinIO: "http://minio.local:9000"
	// برای آروان: "https://s3.ir-thr-at1.arvanstorage.ir"
	Endpoint string

	Region string // مثل "us-east-1" یا "ir-thr-at1"
	Bucket string
	// Prefix یک namespace اختیاری داخل bucket است؛ مثل "rekar".
	// تمام objectهای این storage زیر آن ذخیره می‌شوند.
	Prefix    string
	AccessKey string
	SecretKey string

	// PublicRead — اگر false باشد شیء بدون ACL عمومی آپلود می‌شود و
	// خواندنش فقط از طریق Open (استریم توسط خود اپ) ممکن است.
	PublicRead bool

	// ForcePathStyle — برای MinIO و آروان: true
	// برای AWS S3: false (default)
	ForcePathStyle bool

	// PublicURL — base URL برای دسترسی public.
	// مثال: "https://cdn.example.com/rekar" یا "https://bucket.s3.region.amazonaws.com"
	// عکس‌ها در URL = PublicURL + "/" + key قرار می‌گیرند
	PublicURL string
}

type s3Storage struct {
	client     *s3.Client
	bucket     string
	prefix     string
	publicURL  string
	publicRead bool
}

// NewS3 — S3-compatible storage می‌سازد
func NewS3(ctx context.Context, cfg S3Config) (Storage, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("storage: S3 bucket is required")
	}
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("storage: S3 credentials are required")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1" // default
	}
	cleanPrefix := strings.Trim(path.Clean(cfg.Prefix), "/")
	if cleanPrefix == "." {
		cleanPrefix = ""
	}
	if strings.HasPrefix(cleanPrefix, "..") {
		return nil, fmt.Errorf("storage: invalid S3 prefix")
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("storage: load aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		// path-style: bucket در URL path (نه subdomain)
		// لازم برای MinIO و آروان؛ غیرفعال برای AWS S3
		o.UsePathStyle = cfg.ForcePathStyle
	})

	return &s3Storage{
		client:     client,
		bucket:     cfg.Bucket,
		prefix:     cleanPrefix,
		publicURL:  strings.TrimRight(cfg.PublicURL, "/"),
		publicRead: cfg.PublicRead,
	}, nil
}

func (s *s3Storage) Save(
	ctx context.Context, prefix string, originalName string, contentType string, reader io.Reader,
) (string, error) {
	// extension از filename یا content-type
	ext := path.Ext(originalName)
	if ext == "" {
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

	// نام unique
	randBuf := make([]byte, 8)
	if _, err := rand.Read(randBuf); err != nil {
		return "", fmt.Errorf("storage: rand: %w", err)
	}
	uniqueName := hex.EncodeToString(randBuf) + ext

	// sanitize prefix
	cleanPrefix := path.Clean(prefix)
	if strings.HasPrefix(cleanPrefix, "..") || strings.HasPrefix(cleanPrefix, "/") {
		return "", fmt.Errorf("storage: invalid prefix")
	}

	key := path.Join(s.prefix, cleanPrefix, uniqueName)

	// فایل خصوصی (بکاپ/پیوست) حتی روی باکت عمومی هم ACL عمومی نمی‌گیرد و
	// cache عمومی ندارد؛ خواندنش فقط از endpoint احرازشده‌ی خودش ممکن است.
	private := IsPrivateKey(cleanPrefix)
	cacheControl := "public, max-age=31536000, immutable"
	if private {
		cacheControl = "private, no-store"
	}

	// upload
	input := &s3.PutObjectInput{
		Bucket:       aws.String(s.bucket),
		Key:          aws.String(key),
		Body:         reader,
		ContentType:  aws.String(contentType),
		CacheControl: aws.String(cacheControl),
	}

	// ACL عمومی فقط وقتی معنی دارد که باکت واقعاً خواندن ناشناس را اجازه
	// بدهد. روی باکت خصوصی، ست کردنش یا رد می‌شود یا (بدتر) بی‌صدا نادیده
	// گرفته می‌شود و URLها ۴۰۳ می‌دهند.
	if s.publicRead && !private {
		input.ACL = types.ObjectCannedACLPublicRead
	}

	if _, err := s.client.PutObject(ctx, input); err != nil {
		return "", fmt.Errorf("storage: s3 put: %w", err)
	}

	return key, nil
}

func (s *s3Storage) Delete(ctx context.Context, key string) error {
	cleanKey := path.Clean(key)
	if !s.ownsKey(cleanKey) {
		return fmt.Errorf("storage: invalid key")
	}

	input := &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(cleanKey),
	}
	if _, err := s.client.DeleteObject(ctx, input); err != nil {
		return fmt.Errorf("storage: s3 delete: %w", err)
	}
	return nil
}

func (s *s3Storage) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	cleanKey := path.Clean(key)
	if !s.ownsKey(cleanKey) {
		return nil, fmt.Errorf("storage: invalid key")
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(cleanKey),
	})
	if err != nil {
		return nil, fmt.Errorf("storage: s3 get: %w", err)
	}
	return out.Body, nil
}

func (s *s3Storage) URL(key string) string {
	if key == "" {
		return ""
	}
	return s.publicURL + "/" + strings.TrimLeft(path.Clean(key), "/")
}

// ownsKey از دسترسی اتفاقی به namespace برنامه‌های دیگر در یک bucket مشترک جلوگیری می‌کند.
func (s *s3Storage) ownsKey(key string) bool {
	if strings.HasPrefix(key, "..") || strings.HasPrefix(key, "/") {
		return false
	}
	return s.prefix == "" || key == s.prefix || strings.HasPrefix(key, s.prefix+"/")
}
