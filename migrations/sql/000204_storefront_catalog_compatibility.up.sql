ALTER TABLE storefront_templates
    ADD COLUMN min_engine_version INT NOT NULL DEFAULT 1 CHECK (min_engine_version > 0),
    ADD COLUMN max_engine_version INT CHECK (max_engine_version IS NULL OR max_engine_version >= min_engine_version),
    ADD COLUMN required_module_keys TEXT[] NOT NULL DEFAULT '{}';

ALTER TABLE storefront_module_packages
    ADD COLUMN min_engine_version INT NOT NULL DEFAULT 1 CHECK (min_engine_version > 0),
    ADD COLUMN max_engine_version INT CHECK (max_engine_version IS NULL OR max_engine_version >= min_engine_version),
    ADD COLUMN required_module_keys TEXT[] NOT NULL DEFAULT '{}';

ALTER TABLE storefront_template_catalog_versions ADD COLUMN catalog_metadata JSONB NOT NULL DEFAULT '{}';
ALTER TABLE storefront_module_catalog_versions ADD COLUMN catalog_metadata JSONB NOT NULL DEFAULT '{}';

UPDATE storefront_template_catalog_versions v SET catalog_metadata=jsonb_build_object(
    'min_engine_version',p.min_engine_version,'max_engine_version',p.max_engine_version,'required_module_keys',p.required_module_keys
) FROM storefront_templates p WHERE p.id=v.template_id;

UPDATE storefront_module_catalog_versions v SET catalog_metadata=jsonb_build_object(
    'min_engine_version',p.min_engine_version,'max_engine_version',p.max_engine_version,'required_module_keys',p.required_module_keys
) FROM storefront_module_packages p WHERE p.id=v.module_id;
