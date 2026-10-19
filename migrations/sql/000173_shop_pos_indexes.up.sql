-- 000173_shop_pos_indexes
-- نمایه‌های پرکاربرد: کاتالوگ فروشگاه (کالاهای فهرست‌شده‌ی شرکت) و گزارش فروش صندوق (بازه‌ی تاریخ شرکت)
CREATE INDEX IF NOT EXISTS product_storefront_listed_idx ON product_storefront (tenant_id, is_listed);
CREATE INDEX IF NOT EXISTS register_sales_tenant_created_idx ON register_sales (tenant_id, created_at);
CREATE INDEX IF NOT EXISTS register_returns_tenant_created_idx ON register_returns (tenant_id, created_at);
