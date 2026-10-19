-- 000114_auto_voucher_revision
--
-- ویرایش رسید/حواله‌ی قطعی و ثبت مجدد سند حسابداری:
--   ۱. نسخه‌ی سند انبار؛ هر ویرایش قطعی نسخه را بالا می‌برد و موتور ثبت سند
--      موقتِ همان مدرک را با نسخه‌ی بالاتر در جا به‌روز می‌کند (همان شماره)
--   ۲. سند باطل‌شده جای سند تازه‌ی همان مدرک را نمی‌گیرد (ایندکس یکتا فقط
--      روی اسناد زنده: حذف‌نشده و باطل‌نشده)
ALTER TABLE inventory_transactions ADD COLUMN revision INT NOT NULL DEFAULT 1;

DROP INDEX IF EXISTS uq_journal_source_document;
CREATE UNIQUE INDEX uq_journal_source_document ON journal_entries (tenant_id, source_module, source_document_type, source_document_id)
    WHERE source_document_id IS NOT NULL AND deleted_at IS NULL AND status <> 'voided';
