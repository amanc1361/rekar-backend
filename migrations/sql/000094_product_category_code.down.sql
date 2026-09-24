DROP INDEX IF EXISTS uq_product_categories_tenant_code;
ALTER TABLE product_categories DROP COLUMN IF EXISTS code;
