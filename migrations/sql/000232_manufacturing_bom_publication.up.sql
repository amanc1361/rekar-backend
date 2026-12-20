ALTER TABLE bills_of_materials
 ADD COLUMN published_at timestamptz,
 ADD COLUMN published_by uuid REFERENCES users(id),
 ADD COLUMN revision_of_id uuid REFERENCES bills_of_materials(id);
CREATE INDEX bills_of_materials_revision_idx ON bills_of_materials(tenant_id,revision_of_id);
INSERT INTO permissions(code,module_code,resource,action,description)
 VALUES('prd:bom:publish','PRD','bom','publish','انتشار نسخه فرمول ساخت') ON CONFLICT(code) DO NOTHING;
