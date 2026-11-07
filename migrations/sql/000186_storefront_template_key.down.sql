ALTER TABLE storefront_settings
    DROP CONSTRAINT IF EXISTS storefront_settings_template_key_check;

ALTER TABLE storefront_settings
    DROP COLUMN IF EXISTS template_key;
