-- شناسه‌ی دسته‌ی ایمپورت روی سرسند
-- هر اجرای ایمپورت اسناد یک import_batch_id یکتا می‌گیرد که روی همه‌ی
-- سندهای همان اجرا حک می‌شود. با این ستون می‌توان کل یک دسته‌ی ایمپورت
-- (مثلاً یک ایمپورت نصفه‌مانده به‌خاطر timeout) را یکجا لیست و حذف کرد.
ALTER TABLE journal_entries
    ADD COLUMN IF NOT EXISTS import_batch_id UUID;

-- ایندکس partial برای لیست/حذف سریعِ سندهای یک دسته‌ی ایمپورت
CREATE INDEX IF NOT EXISTS idx_journal_entries_import_batch
    ON journal_entries (tenant_id, import_batch_id)
    WHERE import_batch_id IS NOT NULL;
