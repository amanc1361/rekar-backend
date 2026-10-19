-- 000146_production_cost_ownership
--
-- مالکیت بهای تمام‌شده: Inventory مالک بهای گردش موجودی (مصرف/برگشت مواد، ارزش محصول پس از رسید)؛
-- Production مالک بهای دستور تولید و تخصیص آن به محصول؛ Accounting فقط ثبت نتیجه (قالب‌های موتور مرکزی، بدون کد حساب در کد).
-- اسناد ثبت‌شده‌ی پیشین (بهای دستی، بدون سند انبار) «قدیمی» علامت می‌خورند و دست نمی‌خورند.

-- ۱) حواله‌ی مواد: گونه/واحد و پیوند ردیف به ردیف سند انبار (ردیابی بهای واقعی)
ALTER TABLE material_issue_items
    ADD COLUMN IF NOT EXISTS variant_id UUID REFERENCES product_variants (id),
    ADD COLUMN IF NOT EXISTS unit_id UUID REFERENCES units (id),
    ADD COLUMN IF NOT EXISTS inventory_line_id UUID REFERENCES inventory_transaction_lines (id) ON DELETE SET NULL;
UPDATE material_issue_items i SET variant_id = v.id
  FROM product_variants v WHERE v.product_id = i.product_id AND v.is_default AND i.variant_id IS NULL;
ALTER TABLE material_issues
    ADD COLUMN IF NOT EXISTS inventory_transaction_id UUID REFERENCES inventory_transactions (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS is_legacy BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE material_issues SET is_legacy = TRUE WHERE status = 'posted';

-- ۲) رسید محصول: سند انبار «تولید محصولات» و سند ضایعات (موتور مرکزی)
ALTER TABLE production_receipts
    ADD COLUMN IF NOT EXISTS inventory_transaction_id UUID REFERENCES inventory_transactions (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS waste_cost NUMERIC(20, 2) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_legacy BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE production_receipts SET is_legacy = TRUE WHERE status = 'posted';

-- ۳) دستمزد و سربار: هر ردیف یک بار جذب کالای در جریان ساخت (سند موتور مرکزی)
ALTER TABLE production_order_costs
    ADD COLUMN IF NOT EXISTS journal_entry_id UUID,
    ADD COLUMN IF NOT EXISTS absorbed_at TIMESTAMPTZ;
-- ردیف‌های سفارش‌هایی که رسید قدیمی ثبت‌شده دارند، با موتور پیشین جذب شده‌اند
UPDATE production_order_costs c SET absorbed_at = now()
 WHERE absorbed_at IS NULL AND EXISTS (SELECT 1 FROM production_receipts r WHERE r.production_order_id = c.production_order_id AND r.is_legacy);

-- ۴) برگشت مواد از تولید: هر ردیف به ردیف حواله‌ی اصلی؛ Inventory بهای همان خروج را بازمی‌گرداند
CREATE TABLE IF NOT EXISTS material_returns (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    production_order_id      UUID NOT NULL REFERENCES production_orders (id),
    return_no                VARCHAR(40) NOT NULL,
    return_date              DATE NOT NULL,
    warehouse_id             UUID NOT NULL REFERENCES warehouses (id),
    status                   VARCHAR(12) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'cancelled')),
    total_cost               NUMERIC(20, 2) NOT NULL DEFAULT 0,
    inventory_transaction_id UUID REFERENCES inventory_transactions (id) ON DELETE SET NULL,
    notes                    TEXT NOT NULL DEFAULT '',
    posted_at                TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, return_no)
);
CREATE TABLE IF NOT EXISTS material_return_items (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    return_id         UUID NOT NULL REFERENCES material_returns (id) ON DELETE CASCADE,
    issue_item_id     UUID NOT NULL REFERENCES material_issue_items (id),
    variant_id        UUID NOT NULL REFERENCES product_variants (id),
    quantity          NUMERIC(20, 4) NOT NULL CHECK (quantity > 0),
    unit_cost         NUMERIC(20, 4) NOT NULL DEFAULT 0,
    total_cost        NUMERIC(20, 2) NOT NULL DEFAULT 0,
    inventory_line_id UUID REFERENCES inventory_transaction_lines (id) ON DELETE SET NULL,
    sort_order        INT NOT NULL DEFAULT 0,
    notes             TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_material_returns_order ON material_returns (production_order_id);
CREATE INDEX IF NOT EXISTS idx_material_return_items_issue_item ON material_return_items (issue_item_id);

-- ۵) وضعیت بهای دستور تولید (باز / نهایی) و مرکز هزینه‌ی تولیدی (تفصیلی جذب دستمزد/سربار)
ALTER TABLE production_orders
    ADD COLUMN IF NOT EXISTS cost_center_id UUID REFERENCES cost_centers (id),
    ADD COLUMN IF NOT EXISTS cost_status VARCHAR(12) NOT NULL DEFAULT 'open',
    ADD COLUMN IF NOT EXISTS cost_finalized_at TIMESTAMPTZ;
UPDATE production_orders SET cost_status = 'final', cost_finalized_at = now() WHERE status = 'completed' AND cost_status = 'open';
ALTER TABLE production_orders DROP CONSTRAINT IF EXISTS production_orders_cost_status_chk;
ALTER TABLE production_orders ADD CONSTRAINT production_orders_cost_status_chk CHECK (cost_status IN ('open', 'final'));

-- ۶) موتور مرکزی ثبت: «بهای تبدیل تولید» — جذب دستمزد و سربار به کالای در جریان ساخت و سهم ضایعات جدا
INSERT INTO posting_document_groups (code, title, sort_order)
SELECT 'MANUFACTURING', 'تولید', COALESCE(MAX(sort_order), 0) + 1 FROM posting_document_groups
ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('MFG_LABOR_AMOUNT',    'amount', 'دستمزد مستقیم جذب‌شده', 'جذب دستمزد مستقیم دستور تولید به کالای در جریان ساخت', TRUE),
    ('MFG_OVERHEAD_AMOUNT', 'amount', 'سربار جذب‌شده', 'جذب سربار تولید دستور تولید به کالای در جریان ساخت', TRUE),
    ('MFG_WASTE_AMOUNT',    'amount', 'سهم ضایعات', 'بهای تخصیص‌یافته‌ی ضایعات (روش جدا) از کالای در جریان ساخت', TRUE)
ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT 'PRODUCTION_COST', 'بهای تبدیل تولید', 'بابت {Title} دستور تولید {DocumentNumber} {ExtraDescription}', 'active', g.id
  FROM posting_document_groups g WHERE g.code = 'MANUFACTURING'
ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, FALSE, x.seq FROM posting_document_types d, posting_field_definitions f,
       (VALUES ('MFG_LABOR_AMOUNT', 1), ('MFG_OVERHEAD_AMOUNT', 2), ('MFG_WASTE_AMOUNT', 3)) AS x(key, seq)
 WHERE d.code = 'PRODUCTION_COST' AND f.key = x.key
ON CONFLICT (document_type_id, field_id) DO NOTHING;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'PRODUCTION_COST'
             AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, CASE WHEN x.tcode IS NULL THEN 'none' ELSE 'fixed' END,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.moen_code = x.moen AND t.code = x.tcode), TRUE
  FROM dt, (VALUES
       (1, 'دستمزد مستقیم — کالای در جریان ساخت', 'MFG_LABOR_AMOUNT',    'debit',  '10502', '0000001'),
       (2, 'دستمزد مستقیم — جذب تولید',          'MFG_LABOR_AMOUNT',    'credit', '70802', NULL),
       (3, 'سربار — کالای در جریان ساخت',        'MFG_OVERHEAD_AMOUNT', 'debit',  '10502', '0000001'),
       (4, 'سربار — جذب تولید',                  'MFG_OVERHEAD_AMOUNT', 'credit', '70802', NULL),
       (5, 'ضایعات — موجودی ضایعات',             'MFG_WASTE_AMOUNT',    'debit',  '10506', NULL),
       (6, 'ضایعات — کالای در جریان ساخت',        'MFG_WASTE_AMOUNT',    'credit', '10502', '0000001')
  ) AS x(seq, title, afield, side, moen, tcode)
  JOIN posting_field_definitions af ON af.key = x.afield;

-- سرفصل جذب تولید (۷۰۸۰۲) تفصیلی «مرکز هزینه‌ی تولیدی» (نوع ۳۲) می‌خواهد: از درخواست (مرکز هزینه‌ی دستور تولید)
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, FALSE, 4 FROM posting_document_types d, posting_field_definitions f
 WHERE d.code = 'PRODUCTION_COST' AND f.key = 'COSTCENTER_TAFS'
ON CONFLICT (document_type_id, field_id) DO NOTHING;
UPDATE posting_template_lines l SET detail_source = 'from_request', default_tafsili_id = NULL,
       detail_field_id = (SELECT id FROM posting_field_definitions WHERE key = 'COSTCENTER_TAFS')
  FROM posting_document_types d
 WHERE d.id = l.document_type_id AND d.code = 'PRODUCTION_COST' AND l.default_moen_code = '70802';
