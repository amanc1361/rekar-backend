DROP INDEX IF EXISTS uq_pos_sales_client_uuid;
ALTER TABLE pos_sales
    DROP COLUMN IF EXISTS synced_at,
    DROP COLUMN IF EXISTS offline_created_at,
    DROP COLUMN IF EXISTS client_uuid;
