-- 000071_product_variants
-- واریانت با موجودی جدا (رنگ/سایز) — به روش «واریانت = محصول فرزند».
--
-- هر ترکیب (مثلاً پیراهن / قرمز / L) یک ردیف واقعی در products است با parent_product_id.
-- نتیجه: موجودی، کاردکس، valuation، بارکد، انبارگردانی و همه‌ی گزارش‌ها بدون هیچ تغییری
-- برای واریانت کار می‌کنند — چون همان product_id است. (همان روش سپیدار/ووکامرس)
--
-- محصول مادر: has_variants=TRUE؛ خودش قابل فروش نیست (فقط قالب).
-- فرزند: parent_product_id=مادر، variant_attrs={"رنگ":"قرمز","سایز":"L"}، variant_label="قرمز / L".
-- کد فرزند = کد مادر + پسوند (مثلاً 1203-RD-L)؛ بارکد مستقل.

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS parent_product_id UUID REFERENCES products(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS has_variants      BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS variant_attrs     JSONB,
    ADD COLUMN IF NOT EXISTS variant_label     TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_products_parent ON products(tenant_id, parent_product_id) WHERE parent_product_id IS NOT NULL;

-- یک مادر نمی‌تواند خودش فرزند باشد (یک سطح)
ALTER TABLE products DROP CONSTRAINT IF EXISTS products_variant_one_level;
ALTER TABLE products ADD CONSTRAINT products_variant_one_level
    CHECK (NOT (has_variants = TRUE AND parent_product_id IS NOT NULL));
