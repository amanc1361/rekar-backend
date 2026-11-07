DROP TRIGGER IF EXISTS trg_storefront_settings_template_registry ON storefront_settings;
DROP FUNCTION IF EXISTS storefront_validate_template_key();

DELETE FROM storefront_templates WHERE tenant_id IS NULL AND source = 'builtin';
DROP TABLE IF EXISTS storefront_templates;

UPDATE storefront_settings SET template_key = 'classic'
WHERE template_key NOT IN ('classic', 'minimal', 'showcase');

ALTER TABLE storefront_settings
    ALTER COLUMN template_key TYPE VARCHAR(32);

ALTER TABLE storefront_settings
    ADD CONSTRAINT storefront_settings_template_key_check
    CHECK (template_key IN ('classic', 'minimal', 'showcase'));
