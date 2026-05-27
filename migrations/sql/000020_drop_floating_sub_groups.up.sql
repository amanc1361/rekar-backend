-- ─────────────────────────────────────────────────────────────────
-- 000020: حذف گروه‌بندی تفصیلی شناور
-- ─────────────────────────────────────────────────────────────────
-- این feature ساده‌سازی شد. تفصیلی‌ها مستقیم زیر dimension type قرار می‌گیرند.

-- ابتدا ستون group_id از floating_subs حذف می‌شود
ALTER TABLE floating_subs DROP COLUMN IF EXISTS group_id;

-- سپس جدول groups
DROP TABLE IF EXISTS floating_sub_groups;
