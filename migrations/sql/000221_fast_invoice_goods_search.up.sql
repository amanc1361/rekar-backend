-- انتخابگر کالای فاکتورهای فروش و خرید روی کاتالوگ‌های حجیم باید قبل از
-- خواندن قیمت و موجودی، نام کالا و مقدار ویژگی گونه را محدود کند.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm') THEN
        EXECUTE 'CREATE INDEX idx_products_invoice_search_trgm ON products USING gin ((lower(translate(name, ''يىكۀة‌'', ''ییکهه ''))) gin_trgm_ops)';
        EXECUTE 'CREATE INDEX idx_attribute_values_invoice_search_trgm ON product_attribute_values USING gin ((lower(translate(value, ''يىكۀة‌'', ''ییکهه ''))) gin_trgm_ops)';
        EXECUTE 'CREATE INDEX idx_product_variants_invoice_sku_trgm ON product_variants USING gin ((lower(translate(COALESCE(sku, ''''), ''يىكۀة‌'', ''ییکهه ''))) gin_trgm_ops)';
    END IF;
END $$;

CREATE INDEX idx_product_variants_tenant_active
    ON product_variants (tenant_id, product_id, sort_order)
    WHERE is_active;
