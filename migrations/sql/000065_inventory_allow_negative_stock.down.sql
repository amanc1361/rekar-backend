-- 000065_inventory_allow_negative_stock (down)

ALTER TABLE inventory_settings
    DROP COLUMN IF EXISTS allow_negative_stock;
