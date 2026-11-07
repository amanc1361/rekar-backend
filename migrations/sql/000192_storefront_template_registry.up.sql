ALTER TABLE storefront_settings
    DROP CONSTRAINT IF EXISTS storefront_settings_template_key_check;

ALTER TABLE storefront_settings
    ALTER COLUMN template_key TYPE VARCHAR(80);

CREATE TABLE storefront_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    template_key VARCHAR(80) NOT NULL,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(500) NOT NULL DEFAULT '',
    package_version INT NOT NULL DEFAULT 1 CHECK (package_version > 0),
    source VARCHAR(20) NOT NULL CHECK (source IN ('builtin', 'imported', 'custom')),
    manifest JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    CHECK (btrim(template_key) <> ''),
    CHECK (btrim(name) <> '')
);

CREATE UNIQUE INDEX uq_storefront_templates_global_key
    ON storefront_templates (template_key) WHERE tenant_id IS NULL;

CREATE UNIQUE INDEX uq_storefront_templates_tenant_key
    ON storefront_templates (tenant_id, template_key) WHERE tenant_id IS NOT NULL;

CREATE INDEX idx_storefront_templates_tenant
    ON storefront_templates (tenant_id, created_at DESC);

INSERT INTO storefront_templates (tenant_id, template_key, name, description, package_version, source, manifest) VALUES
(NULL, 'classic', 'کلاسیک', 'چیدمان متعادل و آشنا برای بیشتر فروشگاه‌ها', 1, 'builtin',
 '{"schema_version":1,"key":"classic","name":"کلاسیک","description":"چیدمان متعادل و آشنا برای بیشتر فروشگاه‌ها","version":1,"design":{"layout":"classic","density":"comfortable","radius":"lg","header":"glass","card":"bordered","image_ratio":"square","accent_color":"#15803d"},"sections":[{"id":"hero","enabled":true,"order":1},{"id":"search","enabled":true,"order":2},{"id":"products","enabled":true,"order":3}]}'::jsonb),
(NULL, 'minimal', 'مینیمال', 'فضای سفید بیشتر و نمایش ساده برای برندهای مینیمال', 1, 'builtin',
 '{"schema_version":1,"key":"minimal","name":"مینیمال","description":"فضای سفید بیشتر و نمایش ساده برای برندهای مینیمال","version":1,"design":{"layout":"minimal","density":"spacious","radius":"xl","header":"glass","card":"flat","image_ratio":"square","accent_color":"#171717"},"sections":[{"id":"hero","enabled":true,"order":1},{"id":"search","enabled":true,"order":2},{"id":"products","enabled":true,"order":3}]}'::jsonb),
(NULL, 'showcase', 'ویترینی', 'تصاویر درشت‌تر و ظاهر برجسته برای محصولات تصویری', 1, 'builtin',
 '{"schema_version":1,"key":"showcase","name":"ویترینی","description":"تصاویر درشت‌تر و ظاهر برجسته برای محصولات تصویری","version":1,"design":{"layout":"showcase","density":"comfortable","radius":"xl","header":"solid","card":"elevated","image_ratio":"portrait","accent_color":"#c2410c"},"sections":[{"id":"hero","enabled":true,"order":1},{"id":"search","enabled":true,"order":2},{"id":"products","enabled":true,"order":3}]}'::jsonb);

CREATE OR REPLACE FUNCTION storefront_validate_template_key() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM storefront_templates t
        WHERE t.template_key = NEW.template_key
          AND (t.tenant_id IS NULL OR t.tenant_id = NEW.tenant_id)
    ) THEN
        RAISE EXCEPTION 'storefront template is not installed for tenant'
            USING ERRCODE = '23514', CONSTRAINT = 'storefront_settings_template_registry';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_storefront_settings_template_registry
BEFORE INSERT OR UPDATE OF template_key ON storefront_settings
FOR EACH ROW EXECUTE FUNCTION storefront_validate_template_key();

