-- شماره سند (document_number) باید فقط بین اسناد «فعال» (حذف‌نشده) یکتا باشد.
--
-- چرا: قید یکتای قبلی شامل ردیف‌های soft-delete هم می‌شد، بنابراین شماره‌ی یک
-- سندِ حذف‌شده همچنان «اشغال» می‌ماند و امکان فشرده‌سازی/شماره‌گذاری مجدد و بستن
-- گپ را از بین می‌برد (تلاش برای انتساب آن شماره به سند فعالِ دیگر → نقض یکتایی).
-- با تبدیل قید به ایندکس یکتای جزئی (partial unique) روی deleted_at IS NULL،
-- شماره‌ی آزادشده توسط حذف دوباره قابل استفاده می‌شود.

-- 1) حذف قید یکتای کاملِ قبلی روی (tenant_id, fiscal_year_id, document_number)
--    نام قید به‌صورت خودکار توسط PostgreSQL ساخته شده؛ آن را پویا پیدا و حذف می‌کنیم.
DO $$
DECLARE
	cname text;
BEGIN
	SELECT c.conname INTO cname
	FROM pg_constraint c
	WHERE c.conrelid = 'journal_entries'::regclass
	  AND c.contype = 'u'
	  AND (
		SELECT array_agg(a.attname::text ORDER BY a.attname::text)
		FROM unnest(c.conkey) AS k
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k
	  ) = ARRAY['document_number', 'fiscal_year_id', 'tenant_id'];
	IF cname IS NOT NULL THEN
		EXECUTE format('ALTER TABLE journal_entries DROP CONSTRAINT %I', cname);
	END IF;
END $$;

-- 2) ایندکس یکتای جزئی — فقط اسناد حذف‌نشده
CREATE UNIQUE INDEX IF NOT EXISTS uq_entries_doc_num_active
	ON journal_entries (tenant_id, fiscal_year_id, document_number)
	WHERE deleted_at IS NULL;
