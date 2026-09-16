ALTER TABLE products DROP CONSTRAINT IF EXISTS products_variant_one_level;
ALTER TABLE products
    DROP COLUMN IF EXISTS variant_label, DROP COLUMN IF EXISTS variant_attrs,
    DROP COLUMN IF EXISTS has_variants, DROP COLUMN IF EXISTS parent_product_id;
