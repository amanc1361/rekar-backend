-- 000099_drop_removed_accounting_features
-- حذف جدول‌های بخش‌هایی که طبق تصمیم مالک محصول از ماژول حسابداری
-- برداشته شدند: تعدیلات پایان دوره، تجدید ارزیابی ارز، و جزئیات پروژه.
-- کد backend و frontend این بخش‌ها پیش‌تر حذف شده است.
--
-- جدول‌های بانک (bank_accounts، bank_statements، …) عمداً می‌مانند:
-- متعلق به ماژول خزانه‌اند و چک و صندوق فروشگاهی به آن‌ها وابسته‌اند.
-- جدول‌های تفصیلی شناور هم می‌مانند تا جایگزینی‌شان با تفصیلی جدید در
-- ماژول‌های فروش، خرید و ویزیتور هماهنگ انجام شود.

DROP TABLE IF EXISTS adjustment_schedules;
DROP TABLE IF EXISTS adjusting_entries;
DROP TABLE IF EXISTS fx_revaluation_lines;
DROP TABLE IF EXISTS fx_revaluations;
DROP TABLE IF EXISTS project_details;

-- قاعده‌ی اعلان «تعدیلات معوق» دیگر پیاده‌سازی ندارد
DELETE FROM alert_rules WHERE rule_type = 'pending_adjustments';
