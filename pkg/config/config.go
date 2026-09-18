package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	App     AppConfig
	DB      DBConfig
	Redis   RedisConfig
	JWT     JWTConfig
	Log     LogConfig
	CORS    CORSConfig
	SMS     SMSConfig
	OTP     OTPConfig
	Storage StorageConfig
}

// StorageConfig — تنظیمات ذخیره فایل (Phase 4.2)
//
// Provider:
//   - "local" (default): ذخیره روی filesystem
//   - "s3": S3-compatible (AWS S3, آروان کلاد, MinIO)
type StorageConfig struct {
	// Provider — "local" یا "s3"
	Provider string

	// ── Local FS ─────────────────────────────────────────────
	LocalDir  string // مسیر فیزیکی برای provider=local
	PublicURL string // prefix URL برای دسترسی public

	// ── S3 ───────────────────────────────────────────────────
	S3Endpoint       string // خالی برای AWS S3
	S3Region         string
	S3Bucket         string
	S3Prefix         string // namespace داخل bucket مشترک، مثل "rekar"
	S3AccessKey      string
	S3SecretKey      string
	S3ForcePathStyle bool // true برای MinIO/آروان
	// S3PublicRead — آیا باکت اجازه‌ی خواندن ناشناس می‌دهد؟
	//   false (پیش‌فرض): باکت خصوصی می‌ماند و خود اپ فایل‌ها را روی
	//     /static/uploads/ استریم می‌کند. تنها حالتی که با باکت خصوصی کار می‌کند.
	//   true: فایل‌ها با ACL=public-read آپلود می‌شوند و URL مستقیم به باکت می‌خورد.
	S3PublicRead bool
}

type AppConfig struct {
	Env           string
	Port          string
	Name          string
	Version       string
	IsProd        bool
	FrontendURL   string
	BackupDataDir string
	SMTPHost      string
	SMTPPort      string
	SMTPUser      string
	SMTPPass      string
	SMTPFrom      string
}

type DBConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxConns        int
	MinConns        int
	ConnMaxLifetime time.Duration
	DSN             string
}

type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

type JWTConfig struct {
	Secret        string
	AccessExpiry  time.Duration
	RefreshExpiry time.Duration
}

type LogConfig struct {
	Level  string
	Format string
}

type CORSConfig struct {
	AllowedOrigins []string
}

// SMSConfig تنظیمات SMS provider
type SMSConfig struct {
	Provider   string // "smsir" | "mock"
	APIKey     string
	TemplateID int
	ParamName  string
	LineNumber string // خط ارسال برای پیام متنی (SMS_LINE_NUMBER)
}

// OTPConfig تنظیمات OTP
type OTPConfig struct {
	CodeTTL        time.Duration
	ResendCooldown time.Duration
	HourlyLimit    int
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{}

	cfg.App.Env = env("APP_ENV", "development")
	cfg.App.Port = env("APP_PORT", "8080")
	cfg.App.Name = env("APP_NAME", "rekar")
	cfg.App.Version = env("APP_VERSION", "1.0.0")
	cfg.App.IsProd = cfg.App.Env == "production"
	cfg.App.FrontendURL = env("FRONTEND_URL", "http://localhost:3000")
	cfg.App.BackupDataDir = env("BACKUP_DATA_DIR", "/data/backups")
	cfg.App.SMTPHost = env("SMTP_HOST", "")
	cfg.App.SMTPPort = env("SMTP_PORT", "587")
	cfg.App.SMTPUser = env("SMTP_USER", "")
	cfg.App.SMTPPass = env("SMTP_PASS", "")
	cfg.App.SMTPFrom = env("SMTP_FROM", "")

	cfg.DB.Host = env("DB_HOST", "localhost")
	cfg.DB.Port = env("DB_PORT", "5432")
	cfg.DB.User = env("DB_USER", "postgres")
	cfg.DB.Password = env("DB_PASSWORD", "")
	cfg.DB.Name = env("DB_NAME", "rekar")
	cfg.DB.SSLMode = env("DB_SSLMODE", "disable")
	cfg.DB.MaxConns = envInt("DB_MAX_CONNS", 25)
	cfg.DB.MinConns = envInt("DB_MIN_CONNS", 5)
	cfg.DB.ConnMaxLifetime = envDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute)
	cfg.DB.DSN = fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s pool_max_conns=%d pool_min_conns=%d",
		cfg.DB.Host, cfg.DB.Port, cfg.DB.User, cfg.DB.Password,
		cfg.DB.Name, cfg.DB.SSLMode, cfg.DB.MaxConns, cfg.DB.MinConns,
	)

	cfg.Redis.Addr = fmt.Sprintf("%s:%s", env("REDIS_HOST", "localhost"), env("REDIS_PORT", "6379"))
	cfg.Redis.Password = env("REDIS_PASSWORD", "")
	cfg.Redis.DB = envInt("REDIS_DB", 0)

	cfg.JWT.Secret = env("JWT_SECRET", "")
	cfg.JWT.AccessExpiry = envDuration("JWT_ACCESS_EXPIRY", 15*time.Minute)
	cfg.JWT.RefreshExpiry = envDuration("JWT_REFRESH_EXPIRY", 7*24*time.Hour)

	cfg.Log.Level = env("LOG_LEVEL", "info")
	cfg.Log.Format = env("LOG_FORMAT", "console")

	rawOrigins := env("CORS_ALLOWED_ORIGINS", "")
	if rawOrigins == "" {
		cfg.CORS.AllowedOrigins = []string{"*"}
	} else {
		for _, o := range strings.Split(rawOrigins, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				cfg.CORS.AllowedOrigins = append(cfg.CORS.AllowedOrigins, o)
			}
		}
	}

	// SMS
	cfg.SMS.Provider = env("SMS_PROVIDER", "mock")
	cfg.SMS.APIKey = env("SMS_API_KEY", "")
	cfg.SMS.TemplateID = envInt("SMS_TEMPLATE_ID", 0)
	cfg.SMS.ParamName = env("SMS_PARAM_NAME", "Code")
	cfg.SMS.LineNumber = env("SMS_LINE_NUMBER", "")

	// OTP
	cfg.OTP.CodeTTL = envDuration("OTP_CODE_TTL", 2*time.Minute)
	cfg.OTP.ResendCooldown = envDuration("OTP_RESEND_COOLDOWN", 60*time.Second)
	cfg.OTP.HourlyLimit = envInt("OTP_HOURLY_LIMIT", 5)

	// Storage (Phase 4.2)
	cfg.Storage.Provider = env("STORAGE_PROVIDER", "local")
	cfg.Storage.LocalDir = env("STORAGE_LOCAL_DIR", "/var/lib/rekar/uploads")
	cfg.Storage.PublicURL = env("STORAGE_PUBLIC_URL", "/static/uploads")
	// S3-specific
	cfg.Storage.S3Endpoint = env("STORAGE_S3_ENDPOINT", "")
	cfg.Storage.S3Region = env("STORAGE_S3_REGION", "us-east-1")
	cfg.Storage.S3Bucket = env("STORAGE_S3_BUCKET", "")
	cfg.Storage.S3Prefix = env("STORAGE_S3_PREFIX", "")
	cfg.Storage.S3AccessKey = env("STORAGE_S3_ACCESS_KEY", "")
	cfg.Storage.S3SecretKey = env("STORAGE_S3_SECRET_KEY", "")
	cfg.Storage.S3ForcePathStyle = env("STORAGE_S3_FORCE_PATH_STYLE", "false") == "true"
	cfg.Storage.S3PublicRead = env("STORAGE_S3_PUBLIC_READ", "false") == "true"

	// validations
	if cfg.JWT.Secret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}
	if cfg.SMS.Provider == "smsir" {
		if cfg.SMS.APIKey == "" {
			return nil, fmt.Errorf("SMS_API_KEY is required when SMS_PROVIDER=smsir")
		}
		if cfg.SMS.TemplateID == 0 {
			return nil, fmt.Errorf("SMS_TEMPLATE_ID is required when SMS_PROVIDER=smsir")
		}
	}

	return cfg, nil
}

func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	return cfg
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
