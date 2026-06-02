-- ════════════════════════════════════════════════════════════════════
-- Migration 000042: Phase 4.3 — GPS Tracking برای visit logs و customers
-- ════════════════════════════════════════════════════════════════════
-- ویژگی‌ها:
--   ۱) visit_logs: lat/lng + accuracy_meters برای proof-of-presence
--   ۲) customers (floating_subs): lat/lng اختیاری برای موقعیت ثابت کسب‌وکار
--   ۳) sales_documents: lat/lng در زمان ساخت سند (اختیاری)
--
-- نکات طراحی:
--   - DECIMAL(10,7) دقت ~1.1cm (-90.0000000 تا 90.0000000)
--   - accuracy_meters: دقت GPS (مهم برای آناليز)
--   - location_recorded_at: timestamp جداگانه (می‌تواند با created_at متفاوت باشد)
-- ════════════════════════════════════════════════════════════════════

-- ── visit_logs: GPS fields ──────────────────────────────────────────
ALTER TABLE visit_logs
    ADD COLUMN IF NOT EXISTS latitude  DECIMAL(10, 7),
    ADD COLUMN IF NOT EXISTS longitude DECIMAL(10, 7),
    ADD COLUMN IF NOT EXISTS accuracy_meters INT,
    ADD COLUMN IF NOT EXISTS location_recorded_at TIMESTAMPTZ;

COMMENT ON COLUMN visit_logs.latitude IS
    'موقعیت ویزیت (lat). NULL اگر visitor permission نداد یا GPS در دسترس نبود';
COMMENT ON COLUMN visit_logs.longitude IS
    'موقعیت ویزیت (lng)';
COMMENT ON COLUMN visit_logs.accuracy_meters IS
    'دقت GPS بر حسب متر. مقادیر >100 معمولاً wifi/cell-tower (دقت پایین) هستند';

-- index برای queries جغرافیایی (مثل "ویزیت‌های امروز در شعاع 5km")
CREATE INDEX IF NOT EXISTS idx_visit_logs_location
    ON visit_logs(tenant_id, visit_date DESC)
    WHERE latitude IS NOT NULL;

-- ── floating_subs (customers): static location ─────────────────────
-- موقعیت مشتری (کسب‌وکار) — یک‌بار ست می‌شود و در ویزیت‌های بعدی reuse می‌شود
ALTER TABLE floating_subs
    ADD COLUMN IF NOT EXISTS latitude  DECIMAL(10, 7),
    ADD COLUMN IF NOT EXISTS longitude DECIMAL(10, 7);

COMMENT ON COLUMN floating_subs.latitude IS
    'موقعیت ثابت مشتری (دفتر/فروشگاه). اختیاری.';

-- ── sales_documents: optional GPS at creation ──────────────────────
-- برای فاکتورهای ایجاد‌شده توسط visitor، موقعیت اختیاری
ALTER TABLE sales_documents
    ADD COLUMN IF NOT EXISTS creation_latitude  DECIMAL(10, 7),
    ADD COLUMN IF NOT EXISTS creation_longitude DECIMAL(10, 7);

COMMENT ON COLUMN sales_documents.creation_latitude IS
    'موقعیت ساخت سند توسط visitor. proof-of-presence که visitor واقعاً آنجا بوده.';
