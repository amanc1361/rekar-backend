ALTER TABLE storefront_settings
    ADD COLUMN template_key VARCHAR(32) NOT NULL DEFAULT 'classic';

ALTER TABLE storefront_settings
    ADD CONSTRAINT storefront_settings_template_key_check
    CHECK (template_key IN ('classic', 'minimal', 'showcase'));
