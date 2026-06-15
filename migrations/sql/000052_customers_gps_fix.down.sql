-- rollback 000052
ALTER TABLE customers
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS longitude;
