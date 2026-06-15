// Seed script — برای راه‌اندازی محیط development
//
// اجرا:
//   go run cmd/seed/main.go
//
// این script:
//   ۱. یک user admin می‌سازد (یا اگر هست به‌روزرسانی می‌کند)
//   ۲. یک tenant می‌سازد
//   ۳. user را به‌عنوان owner به tenant اضافه می‌کند
//   ۴. یک cashier نمونه می‌سازد
//   ۵. UUID های مهم را چاپ می‌کند
//
// از متغیرهای محیط استفاده می‌کند (همان متغیرهای server):
//   DATABASE_URL یا DB_HOST/DB_PORT/...
//
// قابل تنظیم با env (همه اختیاری، پیش‌فرض dev دارند):
//   SEED_USER_EMAIL    (پیش‌فرض: admin@rekar.local)
//   SEED_USER_PHONE    (پیش‌فرض: 09123456789)
//   SEED_USER_PASSWORD (پیش‌فرض: rekar1234)
//   SEED_USER_NAME     (پیش‌فرض: مدیر فروشگاه)
//   SEED_TENANT_NAME   (پیش‌فرض: فروشگاه نمونه)
//   SEED_CASHIER_NAME  (پیش‌فرض: علی رضایی)
//   SEED_CASHIER_CODE  (پیش‌فرض: 01)
//   SEED_CASHIER_PIN   (پیش‌فرض: 1234)

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/pkg/config"
	"golang.org/x/crypto/bcrypt"
)

type seedConfig struct {
	UserEmail    string
	UserPhone    string
	UserPassword string
	UserName     string
	TenantName   string
	CashierName  string
	CashierCode  string
	CashierPIN   string
}

func loadSeedConfig() seedConfig {
	return seedConfig{
		UserEmail:    getEnv("SEED_USER_EMAIL", "admin@rekar.local"),
		UserPhone:    getEnv("SEED_USER_PHONE", "09123456789"),
		UserPassword: getEnv("SEED_USER_PASSWORD", "rekar1234"),
		UserName:     getEnv("SEED_USER_NAME", "مدیر فروشگاه"),
		TenantName:   getEnv("SEED_TENANT_NAME", "فروشگاه نمونه"),
		CashierName:  getEnv("SEED_CASHIER_NAME", "علی رضایی"),
		CashierCode:  getEnv("SEED_CASHIER_CODE", "01"),
		CashierPIN:   getEnv("SEED_CASHIER_PIN", "1234"),
	}
}

func main() {
	cfg := config.MustLoad()
	sc := loadSeedConfig()

	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn(cfg))
	if err != nil {
		exitf("اتصال به دیتابیس برقرار نشد: %v", err)
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		exitf("ping دیتابیس ناموفق: %v", err)
	}

	fmt.Println("══════════════════════════════════════════════════")
	fmt.Println("    🌱 Rekar — Seed Development Data")
	fmt.Println("══════════════════════════════════════════════════")

	// ─── 1. User ───────────────────────────────────────────────────
	userID, userCreated, err := upsertUser(ctx, db, sc)
	if err != nil {
		exitf("خطا در ساخت user: %v", err)
	}
	logStep("کاربر", userCreated, userID, fmt.Sprintf("%s · %s", sc.UserName, sc.UserEmail))

	// ─── 2. Tenant ─────────────────────────────────────────────────
	tenantID, tenantCreated, err := upsertTenant(ctx, db, sc.TenantName, userID)
	if err != nil {
		exitf("خطا در ساخت tenant: %v", err)
	}
	logStep("فروشگاه", tenantCreated, tenantID, sc.TenantName)

	// ─── 3. Tenant settings + Membership ───────────────────────────
	if err := ensureTenantSettings(ctx, db, tenantID); err != nil {
		exitf("خطا در ساخت tenant_settings: %v", err)
	}
	memberID, err := ensureTenantMembership(ctx, db, tenantID, userID)
	if err != nil {
		exitf("خطا در عضویت: %v", err)
	}
	fmt.Printf("   ✓ عضویت owner ثبت شد (tenant_user_id=%s)\n", memberID)

	// ─── 4. POS register پیش‌فرض ───────────────────────────────────
	registerID, err := ensureDefaultRegister(ctx, db, tenantID)
	if err != nil {
		exitf("خطا در ساخت register: %v", err)
	}
	fmt.Printf("   ✓ صندوق پیش‌فرض ساخته شد (id=%s)\n", registerID)

	// ─── 5. Cashier ────────────────────────────────────────────────
	cashierID, cashierCreated, err := upsertCashier(ctx, db, tenantID, userID, sc)
	if err != nil {
		exitf("خطا در ساخت cashier: %v", err)
	}
	logStep("صندوقدار", cashierCreated, cashierID, fmt.Sprintf("%s · کد %s", sc.CashierName, sc.CashierCode))

	// ─── خلاصه نهایی ───────────────────────────────────────────────
	fmt.Println()
	fmt.Println("══════════════════════════════════════════════════")
	fmt.Println("    ✅ تکمیل شد")
	fmt.Println("══════════════════════════════════════════════════")
	fmt.Println()
	fmt.Println("📋 اطلاعات ورود مدیر (پنل ادمین rekar-frontend):")
	fmt.Printf("   ایمیل:   %s\n", sc.UserEmail)
	fmt.Printf("   تلفن:    %s\n", sc.UserPhone)
	fmt.Printf("   رمز:     %s\n", sc.UserPassword)
	fmt.Println()
	fmt.Println("📋 اطلاعات ورود صندوقدار (POS rekar-pos):")
	fmt.Printf("   کد:      %s\n", sc.CashierCode)
	fmt.Printf("   PIN:     %s\n", sc.CashierPIN)
	fmt.Println()
	fmt.Println("🔑 UUID فروشگاه (در rekar-pos/.env.local قرار دهید):")
	fmt.Println()
	fmt.Printf("   NEXT_PUBLIC_DEFAULT_TENANT_ID=%s\n", tenantID)
	fmt.Println()
}

// ═══════════════════════════════════════════════════════════════════
// Helpers — Step functions
// ═══════════════════════════════════════════════════════════════════

func upsertUser(ctx context.Context, db *pgxpool.Pool, sc seedConfig) (uuid.UUID, bool, error) {
	// چک می‌کند آیا user موجود است (بر اساس email)
	var existingID uuid.UUID
	err := db.QueryRow(ctx,
		`SELECT id FROM users WHERE email = $1`, sc.UserEmail).Scan(&existingID)
	if err == nil {
		// آپدیت رمز و فعال‌سازی
		hash, hErr := bcrypt.GenerateFromPassword([]byte(sc.UserPassword), bcrypt.DefaultCost)
		if hErr != nil {
			return uuid.Nil, false, hErr
		}
		_, err = db.Exec(ctx, `
			UPDATE users
			SET password_hash = $2,
			    is_active = TRUE,
			    is_verified = TRUE,
			    phone_verified_at = COALESCE(phone_verified_at, NOW()),
			    full_name = $3,
			    phone = $4,
			    updated_at = NOW()
			WHERE id = $1`,
			existingID, string(hash), sc.UserName, sc.UserPhone)
		return existingID, false, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(sc.UserPassword), bcrypt.DefaultCost)
	if err != nil {
		return uuid.Nil, false, err
	}
	var newID uuid.UUID
	err = db.QueryRow(ctx, `
		INSERT INTO users (email, phone, password_hash, full_name,
		                   is_active, is_verified, phone_verified_at)
		VALUES ($1, $2, $3, $4, TRUE, TRUE, NOW())
		RETURNING id`,
		sc.UserEmail, sc.UserPhone, string(hash), sc.UserName).Scan(&newID)
	return newID, true, err
}

func upsertTenant(ctx context.Context, db *pgxpool.Pool, name string, ownerID uuid.UUID) (uuid.UUID, bool, error) {
	// آیا قبلاً tenant با همین اسم وجود دارد برای این owner؟
	var existingID uuid.UUID
	err := db.QueryRow(ctx,
		`SELECT id FROM tenants WHERE owner_id = $1 AND name = $2`,
		ownerID, name).Scan(&existingID)
	if err == nil {
		return existingID, false, nil
	}

	var newID uuid.UUID
	err = db.QueryRow(ctx, `
		INSERT INTO tenants (owner_id, name, is_active)
		VALUES ($1, $2, TRUE)
		RETURNING id`,
		ownerID, name).Scan(&newID)
	return newID, true, err
}

func ensureTenantSettings(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID) error {
	_, err := db.Exec(ctx, `
		INSERT INTO tenant_settings (tenant_id)
		VALUES ($1)
		ON CONFLICT (tenant_id) DO NOTHING`, tenantID)
	return err
}

func ensureTenantMembership(ctx context.Context, db *pgxpool.Pool, tenantID, userID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT id FROM tenant_users WHERE tenant_id = $1 AND user_id = $2`,
		tenantID, userID).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = db.QueryRow(ctx, `
		INSERT INTO tenant_users (tenant_id, user_id, is_owner, is_active)
		VALUES ($1, $2, TRUE, TRUE)
		RETURNING id`,
		tenantID, userID).Scan(&id)
	return id, err
}

func ensureDefaultRegister(ctx context.Context, db *pgxpool.Pool, tenantID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.QueryRow(ctx, `
		SELECT id FROM pos_registers
		WHERE tenant_id = $1 AND is_active = TRUE
		ORDER BY created_at ASC LIMIT 1`, tenantID).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = db.QueryRow(ctx, `
		INSERT INTO pos_registers (tenant_id, name, code)
		VALUES ($1, 'صندوق اصلی', 'R01')
		RETURNING id`, tenantID).Scan(&id)
	return id, err
}

func upsertCashier(ctx context.Context, db *pgxpool.Pool, tenantID, createdBy uuid.UUID, sc seedConfig) (uuid.UUID, bool, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(sc.CashierPIN), bcrypt.DefaultCost)
	if err != nil {
		return uuid.Nil, false, err
	}

	var existingID uuid.UUID
	err = db.QueryRow(ctx,
		`SELECT id FROM pos_cashiers WHERE tenant_id = $1 AND display_code = $2`,
		tenantID, sc.CashierCode).Scan(&existingID)
	if err == nil {
		// آپدیت PIN
		_, err = db.Exec(ctx, `
			UPDATE pos_cashiers SET pin_hash = $2, is_active = TRUE,
			       full_name = $3, updated_at = NOW()
			WHERE id = $1`,
			existingID, string(hash), sc.CashierName)
		return existingID, false, err
	}

	var newID uuid.UUID
	err = db.QueryRow(ctx, `
		INSERT INTO pos_cashiers (tenant_id, full_name, display_code, pin_hash,
		                          is_active, created_by)
		VALUES ($1, $2, $3, $4, TRUE, $5)
		RETURNING id`,
		tenantID, sc.CashierName, sc.CashierCode, string(hash), createdBy).Scan(&newID)
	return newID, true, err
}

// ═══════════════════════════════════════════════════════════════════
// Small helpers
// ═══════════════════════════════════════════════════════════════════

func dsn(cfg *config.Config) string {
	d := cfg.DB
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		d.User, d.Password, d.Host, d.Port, d.Name, d.SSLMode)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func logStep(label string, created bool, id uuid.UUID, detail string) {
	status := "↻ به‌روزرسانی شد"
	if created {
		status = "✨ ساخته شد"
	}
	fmt.Printf("   %s %s — %s\n", status, label, detail)
	fmt.Printf("     id=%s\n", id)
}

func exitf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "❌ "+format+"\n", args...)
	os.Exit(1)
}
