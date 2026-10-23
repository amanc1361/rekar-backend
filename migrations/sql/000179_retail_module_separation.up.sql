-- Restore the existing online-store and POS products. Their subscriptions were
-- preserved while the global module flags were off, so re-enabling the catalog
-- immediately restores the access each tenant already paid for.
UPDATE modules
   SET is_active = TRUE
 WHERE code IN ('SHOP', 'STOREFRONT');

-- The simplified retail workspace is a separate product and route. Buying it
-- must not rename, replace, or implicitly consume either existing product.
INSERT INTO modules (code, name, description, sort_order, is_active, is_sellable)
VALUES ('RETAIL', 'نسخه فروشگاهی', 'محیط ساده فروشگاهی برای کاربران بازار و عملیات روزمره', 96, TRUE, TRUE)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    sort_order = EXCLUDED.sort_order,
    is_active = TRUE,
    is_sellable = TRUE;

INSERT INTO module_prices
    (module_code, monthly_price, discount_percent, is_core, is_purchasable, updated_at)
VALUES ('RETAIL', 0, 0, FALSE, TRUE, NOW())
ON CONFLICT (module_code) DO UPDATE SET
    is_core = FALSE,
    is_purchasable = TRUE,
    updated_at = NOW();

-- RETAIL reuses the accounting, inventory, sales, POS and treasury engines.
-- Dependencies are granted by the existing recursive purchase flow.
INSERT INTO module_dependencies (module_code, requires) VALUES
    ('RETAIL', 'STOREFRONT'),
    ('RETAIL', 'TREASURY')
ON CONFLICT DO NOTHING;
