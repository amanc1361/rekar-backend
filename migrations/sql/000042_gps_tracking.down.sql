-- ════════════════════════════════════════════════════════════════════
-- Migration 000042 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP INDEX IF EXISTS idx_visit_logs_location;

ALTER TABLE visit_logs
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS accuracy_meters,
    DROP COLUMN IF EXISTS location_recorded_at;

ALTER TABLE floating_subs
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS longitude;

ALTER TABLE sales_documents
    DROP COLUMN IF EXISTS creation_latitude,
    DROP COLUMN IF EXISTS creation_longitude;
