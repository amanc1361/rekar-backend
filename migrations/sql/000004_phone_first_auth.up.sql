BEGIN;

-- ── phone اجباری، email اختیاری ──────────────────────────────────
-- فرض: هنوز کاربری نیست — اگر هست، باید migration data جداگانه نوشت

-- email حالا nullable است
ALTER TABLE users ALTER COLUMN email DROP NOT NULL;

-- phone اجباری و یکتا
ALTER TABLE users ALTER COLUMN phone SET NOT NULL;

-- ایندکس phone برای جستجوی سریع
CREATE INDEX IF NOT EXISTS idx_users_phone ON users(phone);

-- زمان تایید موبایل
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone_verified_at TIMESTAMPTZ;

-- جلوگیری از وضعیت ناسازگار: is_verified بدون phone_verified_at
ALTER TABLE users
    ADD CONSTRAINT chk_phone_verified_consistency
    CHECK (
        (is_verified = true AND phone_verified_at IS NOT NULL) OR
        (is_verified = false)
    );

COMMIT;
