-- Catalog only: never grant RETAIL to existing tenants or change their overrides.
UPDATE modules SET is_active=TRUE, is_sellable=TRUE WHERE code='RETAIL';
UPDATE module_prices SET is_core=FALSE, is_purchasable=TRUE, updated_at=NOW() WHERE module_code='RETAIL';

-- Retail includes its own POS access; the legacy POS product may stay globally off.
DELETE FROM module_dependencies WHERE module_code='RETAIL' AND requires='STOREFRONT';
INSERT INTO module_dependencies(module_code, requires) VALUES
    ('RETAIL', 'SAL'), ('RETAIL', 'TREASURY') ON CONFLICT DO NOTHING;
