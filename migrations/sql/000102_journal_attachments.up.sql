-- 000102_journal_attachments
-- پیوست سند حسابداری: چند فایل، مجموع حداکثر ۵۰۰ کیلوبایت برای هر سند.
--
-- فایل در ذخیره‌ساز مشترک (محلی یا S3) نگه داشته می‌شود و اینجا فقط کلید
-- آن. لینک عمومی ذخیره نمی‌شود: دانلود از endpoint احرازشده انجام می‌شود
-- چون پیوست سند حسابداری (فاکتور، قرارداد، صورت‌حساب بانکی) نباید با
-- داشتن لینک برای هر کسی باز شود.
--
-- افزودن و حذف فقط وقتی سند پیش‌نویس یا موقت است؛ سند قطعی فقط مشاهده.
CREATE TABLE IF NOT EXISTS journal_entry_attachments (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    entry_id      UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    file_name     VARCHAR(255) NOT NULL,
    content_type  VARCHAR(120) NOT NULL,
    size_bytes    INT NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 512000),
    storage_key   TEXT NOT NULL,
    uploaded_by   UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_journal_attachments_entry ON journal_entry_attachments (tenant_id, entry_id);
