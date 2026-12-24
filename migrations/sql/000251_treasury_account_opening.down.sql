DELETE FROM posting_template_lines WHERE document_type_id IN (SELECT id FROM posting_document_types WHERE code = 'TREASURY_ACCOUNT_OPENING');
DELETE FROM posting_contract_fields WHERE document_type_id IN (SELECT id FROM posting_document_types WHERE code = 'TREASURY_ACCOUNT_OPENING');
DELETE FROM posting_document_types WHERE code = 'TREASURY_ACCOUNT_OPENING';
DELETE FROM posting_field_definitions WHERE key IN ('TR_OPEN_BANK', 'TR_OPEN_CASH', 'TR_OPEN_PETTY', 'TR_OPEN_TOTAL');
ALTER TABLE cash_accounts DROP COLUMN opening_voucher_id, DROP COLUMN opening_balance;
