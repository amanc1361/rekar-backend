-- 000121_store_posting_group_party_opening
--
-- ۱) گروه اسناد موتور سند: هر نوع سند در یک گروه (انبار، فروشگاه، …) — اسناد
--    فروشگاه (Store) که به مرور طراحی می‌شوند در گروه «فروشگاه» قرار می‌گیرند.
-- ۲) نخستین سند فروشگاه: «مانده‌ی قبلی طرف حساب» (وضعیت قبلی بدهکار/بستانکار).
-- ۳) طرف حساب: کد همیشه خودکار؛ وضعیت قبلی و مبلغ آن.

CREATE TABLE posting_document_groups (
    id         SERIAL PRIMARY KEY,
    code       VARCHAR(30) NOT NULL UNIQUE,
    title      VARCHAR(100) NOT NULL,
    sort_order INT NOT NULL DEFAULT 0
);
INSERT INTO posting_document_groups (code, title, sort_order) VALUES ('INVENTORY', 'انبار', 10), ('STORE', 'فروشگاه', 20);

ALTER TABLE posting_document_types ADD COLUMN group_id INT REFERENCES posting_document_groups(id);
UPDATE posting_document_types d SET group_id = (SELECT id FROM posting_document_groups WHERE code = 'INVENTORY')
 WHERE d.id IN (SELECT accounting_document_type_id FROM inventory_transaction_types WHERE accounting_document_type_id IS NOT NULL);

-- ── فیلدهای قرارداد اسناد فروشگاه ──
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('STORE_PARTY_TAFS',   'detail', 'تفصیلی طرف حساب',        'تفصیلی حسابداری طرف حساب (خریدار/فروشنده، بازاریاب، کارکن)', TRUE),
    ('STORE_PARTY_DEBIT',  'amount', 'مانده‌ی بدهکار طرف حساب',  'مبلغ وضعیت قبلی بدهکار — طرف حساب به شرکت بدهکار است', TRUE),
    ('STORE_PARTY_CREDIT', 'amount', 'مانده‌ی بستانکار طرف حساب', 'مبلغ وضعیت قبلی بستانکار — شرکت به طرف حساب بدهکار است', TRUE)
ON CONFLICT (key) DO NOTHING;

-- ── سند «مانده‌ی قبلی طرف حساب» ──
-- یک نوع سند با دو جفت ردیف؛ ردیفِ مبلغ صفر ساخته نمی‌شود، پس جابه‌جایی بدهکار/بستانکار
-- همان سند را بازنویسی می‌کند:
--   بدهکار:   بدهکاران تجاری (۱۰۳۰۱، تفصیلی طرف حساب)  ←→  تراز افتتاحیه (۸۰۹۰۱)
--   بستانکار: تراز افتتاحیه (۸۰۹۰۱)  ←→  بستانکاران تجاری (۳۰۱۰۱، تفصیلی طرف حساب)
INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT 'STORE_PARTY_OPENING', 'مانده‌ی قبلی طرف حساب', 'بابت {Title} — کد {DocumentNumber} {ExtraDescription}', 'active', id
  FROM posting_document_groups WHERE code = 'STORE';

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, f.key = 'STORE_PARTY_TAFS', x.seq
  FROM posting_document_types d, posting_field_definitions f,
       (VALUES ('STORE_PARTY_TAFS', 1), ('STORE_PARTY_DEBIT', 2), ('STORE_PARTY_CREDIT', 3)) AS x(key, seq)
 WHERE d.code = 'STORE_PARTY_OPENING' AND f.key = x.key;

INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, a.id, x.side, x.moen, x.src, CASE WHEN x.src = 'from_request' THEN t.id END, TRUE
  FROM posting_document_types d
  JOIN posting_field_definitions t ON t.key = 'STORE_PARTY_TAFS'
  JOIN (VALUES (1, 'بدهکاری قبلی طرف حساب',  'STORE_PARTY_DEBIT',  'debit',  '10301', 'from_request'),
               (2, 'تراز افتتاحیه',            'STORE_PARTY_DEBIT',  'credit', '80901', 'none'),
               (3, 'تراز افتتاحیه',            'STORE_PARTY_CREDIT', 'debit',  '80901', 'none'),
               (4, 'بستانکاری قبلی طرف حساب', 'STORE_PARTY_CREDIT', 'credit', '30101', 'from_request'))
       AS x(seq, title, amount_key, side, moen, src) ON TRUE
  JOIN posting_field_definitions a ON a.key = x.amount_key
 WHERE d.code = 'STORE_PARTY_OPENING';

-- ── طرف حساب: وضعیت قبلی ──
ALTER TABLE parties
    ADD COLUMN opening_status VARCHAR(10) NOT NULL DEFAULT 'none',
    ADD COLUMN opening_amount NUMERIC(20, 2) NOT NULL DEFAULT 0,
    ADD COLUMN opening_voucher_id UUID, -- سند حسابداری مانده‌ی قبلی (از نتیجه‌ی موتور سند؛ Store جدول حسابداری را نمی‌خواند)
    ADD CONSTRAINT parties_opening_status CHECK (opening_status IN ('none', 'debtor', 'creditor')),
    ADD CONSTRAINT parties_opening_amount CHECK ((opening_status = 'none' AND opening_amount = 0) OR (opening_status <> 'none' AND opening_amount > 0));
