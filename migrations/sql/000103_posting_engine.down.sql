ALTER TABLE customers DROP COLUMN IF EXISTS accounting_detail_id;
ALTER TABLE suppliers DROP COLUMN IF EXISTS accounting_detail_id;
ALTER TABLE bank_accounts DROP COLUMN IF EXISTS accounting_detail_id;
ALTER TABLE cash_boxes DROP COLUMN IF EXISTS accounting_detail_id;
ALTER TABLE pay_employees DROP COLUMN IF EXISTS accounting_detail_id;
ALTER TABLE journal_lines DROP COLUMN IF EXISTS template_line_id;
DROP INDEX IF EXISTS uq_journal_source_document;
ALTER TABLE journal_entries
    DROP COLUMN IF EXISTS posting_document_type_id, DROP COLUMN IF EXISTS source_module,
    DROP COLUMN IF EXISTS source_document_type, DROP COLUMN IF EXISTS source_document_id,
    DROP COLUMN IF EXISTS source_document_number, DROP COLUMN IF EXISTS source_revision;
DELETE FROM permissions WHERE code IN ('acc:posting:read', 'acc:posting:manage');
DROP TABLE IF EXISTS posting_admin_audit, company_posting_overrides, posting_template_lines, posting_contract_fields,
    posting_document_types, posting_field_definitions;
DROP TRIGGER IF EXISTS trg_fiscal_years_no_overlap ON fiscal_years;
DROP FUNCTION IF EXISTS fiscal_years_no_overlap();
-- تابع seed و کاتالوگ برگشت داده نمی‌شوند (تابع قبلی در migration 101 است).
