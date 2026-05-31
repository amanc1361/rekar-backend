DROP TABLE IF EXISTS fa_disposals CASCADE;
DROP TABLE IF EXISTS fa_maintenance CASCADE;
DROP TABLE IF EXISTS fa_depreciation_lines CASCADE;
DROP TABLE IF EXISTS fa_depreciation_periods CASCADE;
DROP TABLE IF EXISTS fa_assets CASCADE;
DROP TABLE IF EXISTS fa_categories CASCADE;

DROP TYPE IF EXISTS fa_maintenance_type;
DROP TYPE IF EXISTS fa_disposal_type;
DROP TYPE IF EXISTS fa_period_status;
DROP TYPE IF EXISTS fa_asset_status;
DROP TYPE IF EXISTS fa_depreciation_method;

DELETE FROM permissions WHERE module_code = 'FA';
DELETE FROM modules WHERE code = 'FA';
