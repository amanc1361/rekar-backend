-- 000185_shop_auto_listing
-- کالاها همچنان یک رکورد اصلی در کاتالوگ Rekar دارند. در حالت خودکار، نبودن
-- override در product_storefront یعنی انتشار؛ رکورد صریح false همچنان کالا را
-- از سایت پنهان می کند.

ALTER TABLE storefront_settings
    ADD COLUMN IF NOT EXISTS auto_list_products BOOLEAN NOT NULL DEFAULT FALSE;
