DROP TRIGGER IF EXISTS trg_storefront_change_orders ON shop_orders;
DROP TRIGGER IF EXISTS trg_storefront_change_shipping ON shipping_methods;
DROP TRIGGER IF EXISTS trg_storefront_change_settings ON storefront_settings;
DROP TRIGGER IF EXISTS trg_storefront_change_stock ON stock_items;
DROP TRIGGER IF EXISTS trg_storefront_change_prices ON product_variant_prices;
DROP TRIGGER IF EXISTS trg_storefront_change_images ON product_images;
DROP TRIGGER IF EXISTS trg_storefront_change_listings ON product_storefront;
DROP TRIGGER IF EXISTS trg_storefront_change_variants ON product_variants;
DROP TRIGGER IF EXISTS trg_storefront_change_products ON products;

DROP FUNCTION IF EXISTS storefront_order_change_trigger();
DROP FUNCTION IF EXISTS storefront_singleton_change_trigger();
DROP FUNCTION IF EXISTS storefront_variant_child_change_trigger();
DROP FUNCTION IF EXISTS storefront_product_child_change_trigger();
DROP FUNCTION IF EXISTS storefront_product_change_trigger();
DROP FUNCTION IF EXISTS storefront_enqueue_change(UUID, TEXT, TEXT, TEXT);
DROP TABLE IF EXISTS storefront_change_feed;
DROP SEQUENCE IF EXISTS storefront_change_version_seq;
