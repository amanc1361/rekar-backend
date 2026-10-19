-- 000110_inventory_transfers
--
-- انتقال بین انبارها روی مدل رسید و حواله: برای کاربر یک سند (حواله‌ی نوع
-- «انتقال» با انبار مقصد). هنگام قطعی‌سازی، رسید جفت در انبار مقصد در همان
-- تراکنش ساخته و با همان بهای خروج قطعی می‌شود. ابطال هر دو را با هم باطل می‌کند.
--
-- داده‌محور: متادیتای نوع (انبار مقصد الزامی، نوع رسید جفت، سیستمی). ثبت
-- حسابداری انتقال پیش‌فرض خاموش است (ارزش بین دو انبار با یک حساب جابه‌جا
-- می‌شود)؛ نوع سند و نگاشت «تفصیلی انبار» آماده است تا مدیر پلتفرم روشن کند.

ALTER TABLE inventory_transaction_types
    ADD COLUMN requires_destination_warehouse BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN paired_receipt_type_id         UUID REFERENCES inventory_transaction_types(id),
    -- سیستمی: فقط خود سیستم می‌سازد (رسید جفت انتقال)؛ در فرم دستی نیست
    ADD COLUMN is_system                      BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT inv_tx_types_destination_pairing
        CHECK (NOT requires_destination_warehouse OR (direction = 'issue' AND paired_receipt_type_id IS NOT NULL));

ALTER TABLE inventory_transactions
    ADD COLUMN destination_warehouse_id UUID REFERENCES warehouses(id),
    ADD COLUMN paired_transaction_id    UUID REFERENCES inventory_transactions(id) ON DELETE SET NULL,
    ADD CONSTRAINT inv_tx_destination_differs CHECK (destination_warehouse_id IS NULL OR destination_warehouse_id <> warehouse_id);

INSERT INTO posting_field_definitions (key, field_type, title, description) VALUES
    ('WAREHOUSE_DETAIL', 'detail', 'تفصیلی انبار', 'تفصیلی انبارِ سند انبار (در انتقال: مبدأ برای حواله، مقصد برای رسید)')
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_document_types (code, title, description_template, status) VALUES
    ('INV_I_TRANSFER',    'حواله انبار — انتقال به انبار دیگر', 'انتقال بین انبارها (خروج)', 'draft'),
    ('INV_R_TRANSFER_IN', 'رسید انبار — دریافت از انتقال',      'انتقال بین انبارها (ورود)', 'draft')
ON CONFLICT (code) DO NOTHING;

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, TRUE, x.seq
  FROM posting_document_types d
  JOIN (VALUES ('INVENTORY_VALUE', 1), ('WAREHOUSE_DETAIL', 2)) AS x(key, seq) ON TRUE
  JOIN posting_field_definitions f ON f.key = x.key
 WHERE d.code IN ('INV_I_TRANSFER', 'INV_R_TRANSFER_IN')
ON CONFLICT DO NOTHING;

INSERT INTO inventory_transaction_types (code, title, direction, accounting_document_type_id, requires_accounting, is_system, sort_order)
SELECT 'INV_R_TRANSFER_IN', 'دریافت از انتقال', 'receipt', d.id, FALSE, TRUE, 900
  FROM posting_document_types d WHERE d.code = 'INV_R_TRANSFER_IN'
ON CONFLICT (code) DO NOTHING;

INSERT INTO inventory_transaction_types (code, title, direction, accounting_document_type_id, requires_accounting,
       requires_destination_warehouse, paired_receipt_type_id, sort_order)
SELECT 'INV_I_TRANSFER', 'انتقال به انبار دیگر', 'issue', d.id, FALSE, TRUE, r.id, 5
  FROM posting_document_types d, inventory_transaction_types r
 WHERE d.code = 'INV_I_TRANSFER' AND r.code = 'INV_R_TRANSFER_IN'
ON CONFLICT (code) DO NOTHING;

INSERT INTO inventory_accounting_mappings (transaction_type_id, posting_field_id, value_source)
SELECT t.id, f.id, (CASE f.key WHEN 'INVENTORY_VALUE' THEN 'DOCUMENT_TOTAL_COST' ELSE 'WAREHOUSE_ACCOUNTING_DETAIL' END)::inv_value_source
  FROM inventory_transaction_types t
  JOIN posting_contract_fields c ON c.document_type_id = t.accounting_document_type_id
  JOIN posting_field_definitions f ON f.id = c.field_id
 WHERE t.code IN ('INV_I_TRANSFER', 'INV_R_TRANSFER_IN')
ON CONFLICT DO NOTHING;
