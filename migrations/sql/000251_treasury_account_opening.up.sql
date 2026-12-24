-- Initial cash account balance is recorded by the central posting engine.
ALTER TABLE cash_accounts
    ADD COLUMN opening_balance NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (opening_balance >= 0),
    ADD COLUMN opening_voucher_id UUID;

INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('TR_OPEN_BANK', 'amount', 'موجودی اولیه بانک', 'موجودی حساب بانکی هنگام تعریف', TRUE),
    ('TR_OPEN_CASH', 'amount', 'موجودی اولیه صندوق', 'موجودی صندوق هنگام تعریف', TRUE),
    ('TR_OPEN_PETTY', 'amount', 'موجودی اولیه تنخواه', 'موجودی تنخواه هنگام تعریف', TRUE),
    ('TR_OPEN_TOTAL', 'amount', 'جمع موجودی اولیه', 'طرف تراز افتتاحیه حساب نقدی', TRUE);

INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT 'TREASURY_ACCOUNT_OPENING', 'موجودی ابتدای دوره حساب نقدی',
       'بابت {Title} — کد {DocumentNumber} {ExtraDescription}', 'active', id
  FROM posting_document_groups WHERE code = 'TREASURY';

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, x.req, x.seq
  FROM (VALUES ('TR_ACCOUNT_TAFS', TRUE, 1), ('TR_OPEN_TOTAL', TRUE, 2),
               ('TR_OPEN_BANK', FALSE, 3), ('TR_OPEN_CASH', FALSE, 4), ('TR_OPEN_PETTY', FALSE, 5)) AS x(key, req, seq)
  JOIN posting_field_definitions f ON f.key = x.key
  JOIN posting_document_types d ON d.code = 'TREASURY_ACCOUNT_OPENING';

INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, f.id, x.side, x.moen,
       CASE WHEN x.seq = 4 THEN 'none' ELSE 'from_request' END,
       CASE WHEN x.seq = 4 THEN NULL ELSE t.id END, TRUE
  FROM (VALUES (1, 'موجودی اولیه بانک', 'TR_OPEN_BANK', 'debit', '10101'),
               (2, 'موجودی اولیه صندوق', 'TR_OPEN_CASH', 'debit', '10102'),
               (3, 'موجودی اولیه تنخواه', 'TR_OPEN_PETTY', 'debit', '10103'),
               (4, 'تراز افتتاحیه', 'TR_OPEN_TOTAL', 'credit', '80901')) AS x(seq, title, key, side, moen)
  JOIN posting_field_definitions f ON f.key = x.key
  JOIN posting_field_definitions t ON t.key = 'TR_ACCOUNT_TAFS'
  JOIN posting_document_types d ON d.code = 'TREASURY_ACCOUNT_OPENING';
