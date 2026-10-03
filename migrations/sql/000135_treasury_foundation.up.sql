-- 000135_treasury_foundation
--
-- خزانه‌داری (بازطراحی): حساب‌های نقدی یکپارچه (بانک، صندوق، تنخواه) با تفصیلی حسابداری خودشان،
-- و اسناد خودکار خزانه در موتور سند مرکزی (گروه «خزانه‌داری»). حساب‌ها همه از کدینگ موجود:
-- بانک ۱۰۱۰۱، صندوق ۱۰۱۰۲، تنخواه ۱۰۱۰۳، چک دریافتنی ۱۰۳۰۲ / در جریان وصول ۱۰۳۰۳ / برگشتی ۱۰۳۰۴،
-- چک پرداختنی ۳۰۱۰۲، بدهکاران ۱۰۳۰۱، بستانکاران ۳۰۱۰۱، هزینه‌ی کارمزد ۷۰۵۰۱.

CREATE TABLE cash_accounts (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    kind                 VARCHAR(10) NOT NULL CHECK (kind IN ('bank', 'cash', 'petty')),
    code                 VARCHAR(30) NOT NULL,
    title                VARCHAR(200) NOT NULL,
    bank_name            VARCHAR(100),
    branch_name          VARCHAR(100),
    branch_code          VARCHAR(20),
    account_number       VARCHAR(40),
    card_number          VARCHAR(20),
    iban                 VARCHAR(34),
    owner_name           VARCHAR(200),
    custodian_party_id   UUID REFERENCES parties(id),          -- مسئول تنخواه (کارکن)
    description          TEXT,
    accounting_detail_id UUID NOT NULL REFERENCES tafsili_accounts(id),
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_by           UUID,
    updated_by           UUID,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT cash_accounts_code_unique UNIQUE (tenant_id, code),
    CONSTRAINT cash_accounts_detail_unique UNIQUE (accounting_detail_id),
    CONSTRAINT cash_accounts_bank_fields CHECK (kind = 'bank' OR (bank_name IS NULL AND account_number IS NULL AND card_number IS NULL AND iban IS NULL)),
    CONSTRAINT cash_accounts_custodian CHECK (kind = 'petty' OR custodian_party_id IS NULL)
);
CREATE INDEX idx_cash_accounts_tenant_kind ON cash_accounts (tenant_id, kind, is_active);

-- ── موتور سند: گروه و نوع‌های سند خزانه ──
INSERT INTO posting_document_groups (code, title, sort_order)
SELECT 'TREASURY', 'خزانه‌داری', COALESCE(MAX(sort_order), 0) + 1 FROM posting_document_groups
ON CONFLICT (code) DO NOTHING;

INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('TR_PARTY_TAFS',            'detail', 'طرف حساب خزانه', 'تفصیلی طرف حساب (پرداخت‌کننده، گیرنده، صادرکننده‌ی چک)', TRUE),
    ('TR_ACCOUNT_TAFS',          'detail', 'حساب نقدی', 'تفصیلی حساب بانکی / صندوق / تنخواه', TRUE),
    ('TR_SRC_TAFS',              'detail', 'حساب نقدی مبدأ', 'تفصیلی حساب مبدأ انتقال وجه داخلی', TRUE),
    ('TR_DEST_TAFS',             'detail', 'حساب نقدی مقصد', 'تفصیلی حساب مقصد انتقال وجه داخلی', TRUE),
    ('TR_RCPT_TOTAL',            'amount', 'مبلغ قبض دریافت', 'کاهش طلب از طرف حساب', TRUE),
    ('TR_RCPT_CASH',             'amount', 'دریافت نقدی', 'به صندوق (به تفکیک صندوق)', TRUE),
    ('TR_RCPT_BANK',             'amount', 'دریافت بانکی', 'حواله و دستگاه کارت‌خوان (به تفکیک حساب بانکی)', TRUE),
    ('TR_RCPT_CHEQUE',           'amount', 'دریافت چک', 'چک‌های دریافتنی', TRUE),
    ('TR_PAY_TOTAL',             'amount', 'مبلغ قبض پرداخت', 'کاهش بدهی به طرف حساب', TRUE),
    ('TR_PAY_BANK',              'amount', 'پرداخت بانکی', 'از حساب بانکی', TRUE),
    ('TR_PAY_CASH',              'amount', 'پرداخت نقدی', 'از صندوق', TRUE),
    ('TR_PAY_PETTY',             'amount', 'پرداخت از تنخواه', 'از تنخواه', TRUE),
    ('TR_PAY_CHEQUE_ISSUED',     'amount', 'صدور چک', 'چک‌های پرداختنی', TRUE),
    ('TR_PAY_CHEQUE_SPENT',      'amount', 'خرج چک دریافتی', 'واگذاری چک دریافتی (به تفکیک صادرکننده)', TRUE),
    ('TR_TRF_IN_BANK',           'amount', 'ورود به بانک', 'مقصد انتقال وجه داخلی', TRUE),
    ('TR_TRF_IN_CASH',           'amount', 'ورود به صندوق', 'مقصد انتقال وجه داخلی', TRUE),
    ('TR_TRF_IN_PETTY',          'amount', 'ورود به تنخواه', 'مقصد انتقال وجه داخلی', TRUE),
    ('TR_TRF_OUT_BANK',          'amount', 'خروج از بانک', 'مبدأ انتقال وجه داخلی (مبلغ + کارمزد)', TRUE),
    ('TR_TRF_OUT_CASH',          'amount', 'خروج از صندوق', 'مبدأ انتقال وجه داخلی (مبلغ + کارمزد)', TRUE),
    ('TR_TRF_OUT_PETTY',         'amount', 'خروج از تنخواه', 'مبدأ انتقال وجه داخلی (مبلغ + کارمزد)', TRUE),
    ('TR_TRF_FEE',               'amount', 'کارمزد انتقال', 'هزینه‌ی کارمزد بانکی', TRUE),
    ('TR_CHQ_AMOUNT',            'amount', 'مبلغ چک', 'مبلغ چک در عملیات چک', TRUE),
    ('TR_CHQ_FROM_HAND',         'amount', 'خروج از چک‌های نزد صندوق', 'چک دریافتنی', TRUE),
    ('TR_CHQ_FROM_COLLECTION',   'amount', 'خروج از چک‌های در جریان وصول', 'چک در جریان وصول', TRUE),
    ('TR_CHQ_TO_BANK',           'amount', 'واریز چک به بانک', 'وصول چک دریافتی', TRUE),
    ('TR_CHQ_FROM_BANK',         'amount', 'برداشت چک از بانک', 'وصول چک صادره', TRUE),
    ('TR_CHQ_PAYABLE_RESTORED',  'amount', 'بازگشت بدهی', 'برگشت چک صادره', TRUE)
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT x.code, x.title, 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active', g.id
  FROM posting_document_groups g, (VALUES
       ('TREASURY_RECEIPT', 'قبض دریافت'), ('TREASURY_PAYMENT', 'قبض پرداخت'), ('TREASURY_TRANSFER', 'انتقال وجه داخلی'),
       ('TREASURY_CHEQUE_DEPOSIT', 'واگذاری چک به بانک'), ('TREASURY_CHEQUE_COLLECT', 'وصول چک دریافتی'),
       ('TREASURY_CHEQUE_BOUNCE', 'برگشت چک دریافتی'), ('TREASURY_CHEQUE_ISSUED_CLEAR', 'وصول چک صادره'),
       ('TREASURY_CHEQUE_ISSUED_BOUNCE', 'برگشت چک صادره')) AS x(code, title)
 WHERE g.code = 'TREASURY';

-- قرارداد هر سند: (سند، کلید، الزامی)
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, x.req, x.seq
  FROM (VALUES
    ('TREASURY_RECEIPT', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_RECEIPT', 'TR_ACCOUNT_TAFS', FALSE, 2), ('TREASURY_RECEIPT', 'TR_RCPT_TOTAL', TRUE, 3),
    ('TREASURY_RECEIPT', 'TR_RCPT_CASH', FALSE, 4), ('TREASURY_RECEIPT', 'TR_RCPT_BANK', FALSE, 5), ('TREASURY_RECEIPT', 'TR_RCPT_CHEQUE', FALSE, 6),
    ('TREASURY_PAYMENT', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_PAYMENT', 'TR_ACCOUNT_TAFS', FALSE, 2), ('TREASURY_PAYMENT', 'TR_PAY_TOTAL', TRUE, 3),
    ('TREASURY_PAYMENT', 'TR_PAY_BANK', FALSE, 4), ('TREASURY_PAYMENT', 'TR_PAY_CASH', FALSE, 5), ('TREASURY_PAYMENT', 'TR_PAY_PETTY', FALSE, 6),
    ('TREASURY_PAYMENT', 'TR_PAY_CHEQUE_ISSUED', FALSE, 7), ('TREASURY_PAYMENT', 'TR_PAY_CHEQUE_SPENT', FALSE, 8),
    ('TREASURY_TRANSFER', 'TR_SRC_TAFS', TRUE, 1), ('TREASURY_TRANSFER', 'TR_DEST_TAFS', TRUE, 2),
    ('TREASURY_TRANSFER', 'TR_TRF_IN_BANK', FALSE, 3), ('TREASURY_TRANSFER', 'TR_TRF_IN_CASH', FALSE, 4), ('TREASURY_TRANSFER', 'TR_TRF_IN_PETTY', FALSE, 5),
    ('TREASURY_TRANSFER', 'TR_TRF_OUT_BANK', FALSE, 6), ('TREASURY_TRANSFER', 'TR_TRF_OUT_CASH', FALSE, 7), ('TREASURY_TRANSFER', 'TR_TRF_OUT_PETTY', FALSE, 8),
    ('TREASURY_TRANSFER', 'TR_TRF_FEE', FALSE, 9),
    ('TREASURY_CHEQUE_DEPOSIT', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_CHEQUE_DEPOSIT', 'TR_CHQ_AMOUNT', TRUE, 2),
    ('TREASURY_CHEQUE_COLLECT', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_CHEQUE_COLLECT', 'TR_ACCOUNT_TAFS', TRUE, 2), ('TREASURY_CHEQUE_COLLECT', 'TR_CHQ_TO_BANK', TRUE, 3),
    ('TREASURY_CHEQUE_COLLECT', 'TR_CHQ_FROM_HAND', FALSE, 4), ('TREASURY_CHEQUE_COLLECT', 'TR_CHQ_FROM_COLLECTION', FALSE, 5),
    ('TREASURY_CHEQUE_BOUNCE', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_CHEQUE_BOUNCE', 'TR_CHQ_AMOUNT', TRUE, 2),
    ('TREASURY_CHEQUE_BOUNCE', 'TR_CHQ_FROM_HAND', FALSE, 3), ('TREASURY_CHEQUE_BOUNCE', 'TR_CHQ_FROM_COLLECTION', FALSE, 4),
    ('TREASURY_CHEQUE_ISSUED_CLEAR', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_CHEQUE_ISSUED_CLEAR', 'TR_ACCOUNT_TAFS', TRUE, 2),
    ('TREASURY_CHEQUE_ISSUED_CLEAR', 'TR_CHQ_AMOUNT', TRUE, 3), ('TREASURY_CHEQUE_ISSUED_CLEAR', 'TR_CHQ_FROM_BANK', TRUE, 4),
    ('TREASURY_CHEQUE_ISSUED_BOUNCE', 'TR_PARTY_TAFS', TRUE, 1), ('TREASURY_CHEQUE_ISSUED_BOUNCE', 'TR_CHQ_AMOUNT', TRUE, 2),
    ('TREASURY_CHEQUE_ISSUED_BOUNCE', 'TR_CHQ_PAYABLE_RESTORED', TRUE, 3)) AS x(doc, key, req, seq)
  JOIN posting_document_types d ON d.code = x.doc
  JOIN posting_field_definitions f ON f.key = x.key;

-- ردیف‌های قالب: (سند، ترتیب، عنوان، کلید مبلغ، سمت، معین، کلید تفصیلی)
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, a.id, x.side, x.moen, CASE WHEN x.dkey IS NULL THEN 'none' ELSE 'from_request' END, k.id, TRUE
  FROM (VALUES
    ('TREASURY_RECEIPT', 1, 'دریافت نقدی به صندوق',            'TR_RCPT_CASH',            'debit',  '10102', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_RECEIPT', 2, 'دریافت به حساب بانکی',             'TR_RCPT_BANK',            'debit',  '10101', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_RECEIPT', 3, 'چک دریافتی',                       'TR_RCPT_CHEQUE',          'debit',  '10302', 'TR_PARTY_TAFS'),
    ('TREASURY_RECEIPT', 4, 'کاهش طلب از طرف حساب',            'TR_RCPT_TOTAL',           'credit', '10301', 'TR_PARTY_TAFS'),
    ('TREASURY_PAYMENT', 1, 'کاهش بدهی به طرف حساب',           'TR_PAY_TOTAL',            'debit',  '30101', 'TR_PARTY_TAFS'),
    ('TREASURY_PAYMENT', 2, 'پرداخت از حساب بانکی',             'TR_PAY_BANK',             'credit', '10101', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_PAYMENT', 3, 'پرداخت از صندوق',                  'TR_PAY_CASH',             'credit', '10102', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_PAYMENT', 4, 'پرداخت از تنخواه',                 'TR_PAY_PETTY',            'credit', '10103', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_PAYMENT', 5, 'چک صادره',                         'TR_PAY_CHEQUE_ISSUED',    'credit', '30102', 'TR_PARTY_TAFS'),
    ('TREASURY_PAYMENT', 6, 'خرج چک دریافتی',                   'TR_PAY_CHEQUE_SPENT',     'credit', '10302', 'TR_PARTY_TAFS'),
    ('TREASURY_TRANSFER', 1, 'ورود به حساب بانکی',              'TR_TRF_IN_BANK',          'debit',  '10101', 'TR_DEST_TAFS'),
    ('TREASURY_TRANSFER', 2, 'ورود به صندوق',                   'TR_TRF_IN_CASH',          'debit',  '10102', 'TR_DEST_TAFS'),
    ('TREASURY_TRANSFER', 3, 'ورود به تنخواه',                  'TR_TRF_IN_PETTY',         'debit',  '10103', 'TR_DEST_TAFS'),
    ('TREASURY_TRANSFER', 4, 'کارمزد انتقال وجه',               'TR_TRF_FEE',              'debit',  '70501', NULL),
    ('TREASURY_TRANSFER', 5, 'خروج از حساب بانکی',              'TR_TRF_OUT_BANK',         'credit', '10101', 'TR_SRC_TAFS'),
    ('TREASURY_TRANSFER', 6, 'خروج از صندوق',                   'TR_TRF_OUT_CASH',         'credit', '10102', 'TR_SRC_TAFS'),
    ('TREASURY_TRANSFER', 7, 'خروج از تنخواه',                  'TR_TRF_OUT_PETTY',        'credit', '10103', 'TR_SRC_TAFS'),
    ('TREASURY_CHEQUE_DEPOSIT', 1, 'چک در جریان وصول',          'TR_CHQ_AMOUNT',           'debit',  '10303', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_DEPOSIT', 2, 'خروج از چک‌های نزد صندوق',  'TR_CHQ_AMOUNT',           'credit', '10302', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_COLLECT', 1, 'واریز وجه چک به بانک',      'TR_CHQ_TO_BANK',          'debit',  '10101', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_CHEQUE_COLLECT', 2, 'وصول چک نزد صندوق',         'TR_CHQ_FROM_HAND',        'credit', '10302', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_COLLECT', 3, 'وصول چک در جریان وصول',     'TR_CHQ_FROM_COLLECTION',  'credit', '10303', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_BOUNCE', 1, 'چک برگشتی',                  'TR_CHQ_AMOUNT',           'debit',  '10304', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_BOUNCE', 2, 'برگشت چک نزد صندوق',         'TR_CHQ_FROM_HAND',        'credit', '10302', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_BOUNCE', 3, 'برگشت چک در جریان وصول',     'TR_CHQ_FROM_COLLECTION',  'credit', '10303', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_ISSUED_CLEAR', 1, 'تسویه‌ی چک پرداختنی',  'TR_CHQ_AMOUNT',           'debit',  '30102', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_ISSUED_CLEAR', 2, 'برداشت از حساب بانکی', 'TR_CHQ_FROM_BANK',        'credit', '10101', 'TR_ACCOUNT_TAFS'),
    ('TREASURY_CHEQUE_ISSUED_BOUNCE', 1, 'بستن چک پرداختنی',    'TR_CHQ_AMOUNT',           'debit',  '30102', 'TR_PARTY_TAFS'),
    ('TREASURY_CHEQUE_ISSUED_BOUNCE', 2, 'بازگشت بدهی به طرف حساب', 'TR_CHQ_PAYABLE_RESTORED', 'credit', '30101', 'TR_PARTY_TAFS'))
    AS x(doc, seq, title, akey, side, moen, dkey)
  JOIN posting_document_types d ON d.code = x.doc
  JOIN posting_field_definitions a ON a.key = x.akey
  LEFT JOIN posting_field_definitions k ON k.key = x.dkey;
