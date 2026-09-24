-- کد گروه کالا: پیشوند کدگذاری خودکار کالاهای همان گروه (مثلاً 1201 → 12010001، 12010002، ...)
ALTER TABLE product_categories ADD COLUMN IF NOT EXISTS code TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS uq_product_categories_tenant_code
    ON product_categories (tenant_id, code)
    WHERE code IS NOT NULL AND code <> '';
