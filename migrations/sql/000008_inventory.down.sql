DROP TABLE IF EXISTS valuation_layers CASCADE;
DROP TABLE IF EXISTS stock_movements CASCADE;
DROP TABLE IF EXISTS inventory_document_lines CASCADE;
DROP TABLE IF EXISTS inventory_documents CASCADE;
DROP TABLE IF EXISTS stock_items CASCADE;
DROP TABLE IF EXISTS warehouses CASCADE;
DROP TABLE IF EXISTS products CASCADE;
DROP TABLE IF EXISTS product_categories CASCADE;
DROP TABLE IF EXISTS inv_document_sequences CASCADE;
DROP TYPE IF EXISTS inv_doc_status;
DROP TYPE IF EXISTS inv_doc_type;
DROP TYPE IF EXISTS stock_movement_type;
DROP TYPE IF EXISTS valuation_method;
DROP TYPE IF EXISTS product_type;

DELETE FROM permissions WHERE module_code = 'INV';
