-- 000163_pos_legacy_cleanup
-- حذف جدول‌های صندوق قدیمی (کد آن حذف شد؛ صندوق جدید در internal/store/pos با جدول‌های cash_registers/register_* —
-- migration 162). داده‌ی واقعی نیست.
DROP TABLE IF EXISTS pos_payments, pos_sales, pos_sessions, pos_registers, pos_cashiers CASCADE;
