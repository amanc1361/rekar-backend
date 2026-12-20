ALTER TABLE bills_of_materials ADD COLUMN purpose text NOT NULL DEFAULT 'production'CHECK(purpose IN('production','rework'));
