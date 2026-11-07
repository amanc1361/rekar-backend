ALTER TABLE storefront_settings
    DROP CONSTRAINT IF EXISTS storefront_navigation_items_array,
    DROP COLUMN IF EXISTS seo_indexable,
    DROP COLUMN IF EXISTS show_contact_in_footer,
    DROP COLUMN IF EXISTS footer_text,
    DROP COLUMN IF EXISTS navigation_items;
