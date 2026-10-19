-- 000125_services_code_unit_text
--
-- خدمات: کد مثل طرف حساب (پیشنهاد «بیشترین کد عددی + ۱»، قابل ویرایش) — بدون حالت
-- اتوماتیک/دستی و بدون شمارنده؛ واحد شمارش متن آزاد (پیشنهاد از واحدهای ثبت‌شده‌ی قبلی).

ALTER TABLE services ADD COLUMN unit VARCHAR(50);
UPDATE services s SET unit = u.name FROM units u WHERE u.id = s.unit_id;
ALTER TABLE services
    ALTER COLUMN unit SET NOT NULL,
    ADD CONSTRAINT services_unit_not_blank CHECK (btrim(unit) <> ''),
    DROP COLUMN unit_id,
    DROP COLUMN code_mode;
CREATE INDEX idx_services_tenant_unit ON services (tenant_id, unit);
DROP TABLE service_sequences;
