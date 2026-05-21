DROP TABLE IF EXISTS sales_settings CASCADE;
DROP TABLE IF EXISTS sales_payment_sequences CASCADE;
DROP TABLE IF EXISTS sales_document_sequences CASCADE;
DROP TABLE IF EXISTS sales_payments CASCADE;
DROP TABLE IF EXISTS sales_document_lines CASCADE;
DROP TABLE IF EXISTS sales_documents CASCADE;
DROP TABLE IF EXISTS customers CASCADE;
DROP TYPE IF EXISTS payment_method;
DROP TYPE IF EXISTS sales_doc_status;
DROP TYPE IF EXISTS sales_doc_type;

DELETE FROM permissions WHERE module_code = 'SALES';
