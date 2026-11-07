ALTER TABLE storefront_settings
    ADD COLUMN navigation_items JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN footer_text VARCHAR(500) NOT NULL DEFAULT '',
    ADD COLUMN show_contact_in_footer BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN seo_indexable BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE storefront_settings
    ADD CONSTRAINT storefront_navigation_items_array
    CHECK (jsonb_typeof(navigation_items) = 'array');
