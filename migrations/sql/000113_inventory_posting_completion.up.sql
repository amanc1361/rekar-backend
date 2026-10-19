-- 000113_inventory_posting_completion
--
-- تکمیل قالب‌های حسابداری انبار (طراحی بر اساس کدینگ پیش‌فرض):
--   ۱. فروش، برگشت از فروش و برگشت از خرید: بدون سند انبار (سندشان در ماژول
--      فروش و خرید ثبت می‌شود)
--   ۲. معین‌های تازه:
--        ۷۰۶۰۷ «هزینه مواد و ملزومات مصرفی» — هر سه نوع مرکز هزینه؛ مصرف عام
--              است (تولید، اداری، خدماتی) و مرکز هزینه تعیین می‌کند مال کدام واحد
--        ۷۰۹   «هزینه پروژه‌ها» / ۷۰۹۰۱ «مواد و کالای مصرفی پروژه‌ها» — پذیرای
--              تفصیلی پروژه (پیش‌تر هیچ معینی پروژه نمی‌پذیرفت)
--   ۳. «حواله مصرف»: بدهکار از ۷۰۳۱۰ (فقط مرکز غیرتولیدی) به ۷۰۶۰۷
--   ۴. قالب‌های تازه: نیمه‌ساخته، ضایعات، تحویل اموال، پروژه، سایر حواله‌ها
--   ۵. پیوند و نگاشت انواع عملیات؛ پاک‌سازی انواع سند و فیلدهای بی‌استفاده

-- ── ۱. کدینگ پیش‌فرض ────────────────────────────────────────────────
INSERT INTO coa_default_accounts (code, parent_code, level, name, atr) VALUES
    ('70607', '706', 2, 'هزینه مواد و ملزومات مصرفی', NULL),
    ('709',   '7',   1, 'هزینه پروژه‌ها', 2),
    ('70901', '709', 2, 'مواد و کالای مصرفی پروژه‌ها', NULL)
ON CONFLICT (code) DO NOTHING;
INSERT INTO coa_default_moen_tafsili_types (moen_code, type_id) VALUES
    ('70607', 31), ('70607', 32), ('70607', 33), ('70901', 51)
ON CONFLICT DO NOTHING;
-- شرکت‌های موجود: حساب‌ها و انواع تازه از کاتالوگ
SELECT seed_default_chart_of_accounts(id) FROM tenants;

-- ── ۲. فیلد پروژه (سبک کلیدهای پنل) ─────────────────────────────────
INSERT INTO posting_field_definitions (key, field_type, title, description) VALUES
    ('PROJECT_TAFS', 'detail', 'پروژه', 'تفصیلی پروژه‌ی سند انبار')
ON CONFLICT (key) DO NOTHING;

-- ── ۳. حواله مصرف: معین عام مصرف ───────────────────────────────────
-- همان ردیف (همان شناسه) به‌روز می‌شود تا ارجاع اسناد احتمالی دست نخورد
UPDATE posting_template_lines l SET default_moen_code = '70607', title = 'مصرف مواد و ملزومات', updated_at = NOW()
  FROM posting_document_types d
 WHERE l.document_type_id = d.id AND d.code = 'CONSUMPTION_ISSUE' AND l.posting_side = 'debit' AND l.default_moen_code = '70310';
UPDATE posting_document_types SET revision = revision + 1, updated_at = NOW() WHERE code = 'CONSUMPTION_ISSUE';

-- ── ۴. انواع سند تازه، قرارداد و ردیف قالب ──────────────────────────
CREATE TEMP TABLE _doc (code text, title text) ON COMMIT DROP;
INSERT INTO _doc VALUES
    ('SEMIFINISHED_RECEIPT',      'رسید محصولات نیمه ساخته'),
    ('SEMIFINISHED_ISSUE',        'حواله محصولات نیمه ساخته به تولید'),
    ('SCRAP_RECEIPT',             'رسید ضایعات'),
    ('SCRAP_ISSUE',               'حواله ضایعات'),
    ('ASSET_DELIVERY_ISSUE',      'حواله تحویل اموال'),
    ('PROJECT_CONSUMPTION_ISSUE', 'حواله مصرف پروژه'),
    ('PROJECT_RETURN_RECEIPT',    'رسید برگشت از مصرف پروژه'),
    ('FROM_PROJECT_RECEIPT',      'رسید دریافت از پروژه');
INSERT INTO posting_document_types (code, title, description_template, status)
SELECT code, title, 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active' FROM _doc
ON CONFLICT (code) DO NOTHING;

-- قرارداد: مبلغ کالا همیشه؛ تفصیلی مرکز هزینه یا پروژه بر اساس نوع
CREATE TEMP TABLE _contract (doc text, field text, seq int) ON COMMIT DROP;
INSERT INTO _contract VALUES
    ('SEMIFINISHED_RECEIPT', 'GOODS_AMOUNT', 1), ('SEMIFINISHED_RECEIPT', 'COSTCENTER_TAFS', 2),
    ('SEMIFINISHED_ISSUE', 'GOODS_AMOUNT', 1), ('SEMIFINISHED_ISSUE', 'COSTCENTER_TAFS', 2),
    ('SCRAP_RECEIPT', 'GOODS_AMOUNT', 1),
    ('SCRAP_ISSUE', 'GOODS_AMOUNT', 1),
    ('ASSET_DELIVERY_ISSUE', 'GOODS_AMOUNT', 1),
    ('PROJECT_CONSUMPTION_ISSUE', 'GOODS_AMOUNT', 1), ('PROJECT_CONSUMPTION_ISSUE', 'PROJECT_TAFS', 2),
    ('PROJECT_RETURN_RECEIPT', 'GOODS_AMOUNT', 1), ('PROJECT_RETURN_RECEIPT', 'PROJECT_TAFS', 2),
    ('FROM_PROJECT_RECEIPT', 'GOODS_AMOUNT', 1), ('FROM_PROJECT_RECEIPT', 'PROJECT_TAFS', 2),
    ('OTHER_ISSUES', 'GOODS_AMOUNT', 1);
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, TRUE, c.seq FROM _contract c
  JOIN posting_document_types d ON d.code = c.doc JOIN posting_field_definitions f ON f.key = c.field
ON CONFLICT (document_type_id, field_id) DO NOTHING;

-- ردیف‌ها: (نوع، ترتیب، عنوان، طرف، معین، منبع تفصیلی، کد تفصیلی وابسته، فیلد تفصیلی)
CREATE TEMP TABLE _line (doc text, seq int, title text, side text, moen text, src text, tcode text, dfield text) ON COMMIT DROP;
INSERT INTO _line VALUES
    ('SEMIFINISHED_RECEIPT', 1, 'موجودی نیمه ساخته',            'debit',  '10502', 'fixed',        '0000001', NULL),
    ('SEMIFINISHED_RECEIPT', 2, 'جذب هزینه‌های تولید',           'credit', '70802', 'from_request', NULL,      'COSTCENTER_TAFS'),
    ('SEMIFINISHED_ISSUE',   1, 'مواد مستقیم مصرف‌شده',          'debit',  '70201', 'from_request', NULL,      'COSTCENTER_TAFS'),
    ('SEMIFINISHED_ISSUE',   2, 'موجودی نیمه ساخته',            'credit', '10502', 'fixed',        '0000001', NULL),
    ('SCRAP_RECEIPT',        1, 'موجودی ضایعات',                'debit',  '10506', 'none',         NULL,      NULL),
    ('SCRAP_RECEIPT',        2, 'ارزش بازیافتی ضایعات',          'credit', '60201', 'fixed',        '0000001', NULL),
    ('SCRAP_ISSUE',          1, 'زیان ضایعات',                  'debit',  '70601', 'fixed',        '0000001', NULL),
    ('SCRAP_ISSUE',          2, 'موجودی ضایعات',                'credit', '10506', 'none',         NULL,      NULL),
    ('ASSET_DELIVERY_ISSUE', 1, 'دارایی ثابت در حال تکمیل',      'debit',  '20103', 'none',         NULL,      NULL),
    ('ASSET_DELIVERY_ISSUE', 2, 'موجودی کالا',                  'credit', '10501', 'fixed',        '0000001', NULL),
    ('PROJECT_CONSUMPTION_ISSUE', 1, 'مصرف کالا در پروژه',       'debit',  '70901', 'from_request', NULL,      'PROJECT_TAFS'),
    ('PROJECT_CONSUMPTION_ISSUE', 2, 'موجودی کالا',             'credit', '10501', 'fixed',        '0000001', NULL),
    ('PROJECT_RETURN_RECEIPT', 1, 'موجودی کالا',                'debit',  '10501', 'fixed',        '0000001', NULL),
    ('PROJECT_RETURN_RECEIPT', 2, 'برگشت از مصرف پروژه',        'credit', '70901', 'from_request', NULL,      'PROJECT_TAFS'),
    ('FROM_PROJECT_RECEIPT', 1, 'موجودی کالا',                  'debit',  '10501', 'fixed',        '0000001', NULL),
    ('FROM_PROJECT_RECEIPT', 2, 'دریافت از پروژه',              'credit', '70901', 'from_request', NULL,      'PROJECT_TAFS'),
    ('OTHER_ISSUES',         1, 'سایر موجودی‌ها',                'debit',  '10507', 'fixed',        '0000001', NULL),
    ('OTHER_ISSUES',         2, 'موجودی کالا',                  'credit', '10501', 'fixed',        '0000001', NULL);
-- فقط برای نوعی که هیچ ردیفی ندارد (تعریف‌های موجود دست نمی‌خورند)
WITH empty AS (SELECT d.id, d.code FROM posting_document_types d
                WHERE d.code IN (SELECT DISTINCT doc FROM _line)
                  AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = d.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT e.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = 0 AND t.moen_code = x.moen AND t.code = x.tcode),
       df.id, '', TRUE
  FROM empty e JOIN _line x ON x.doc = e.code
  JOIN posting_field_definitions af ON af.key = 'GOODS_AMOUNT'
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
UPDATE posting_document_types SET status = 'active', updated_at = NOW() WHERE code = 'OTHER_ISSUES';

-- ── ۵. پیوند انواع عملیات ───────────────────────────────────────────
CREATE TEMP TABLE _link (inv text, doc text) ON COMMIT DROP;
INSERT INTO _link VALUES
    ('INV_R_SEMI_FINISHED', 'SEMIFINISHED_RECEIPT'), ('INV_I_SEMI_FINISHED', 'SEMIFINISHED_ISSUE'),
    ('INV_R_SCRAP', 'SCRAP_RECEIPT'), ('INV_I_SCRAP', 'SCRAP_ISSUE'),
    ('INV_I_ASSET_DELIVERY', 'ASSET_DELIVERY_ISSUE'),
    ('INV_I_PROJECT_CONSUMPTION', 'PROJECT_CONSUMPTION_ISSUE'),
    ('INV_R_PROJECT_RETURN', 'PROJECT_RETURN_RECEIPT'), ('INV_R_FROM_PROJECT', 'FROM_PROJECT_RECEIPT'),
    ('INV_I_OTHER', 'OTHER_ISSUES'), ('INV_I_CONSUMPTION', 'CONSUMPTION_ISSUE');
UPDATE inventory_transaction_types t SET accounting_document_type_id = d.id, requires_accounting = TRUE, updated_at = NOW()
  FROM _link l JOIN posting_document_types d ON d.code = l.doc WHERE t.code = l.inv;
DELETE FROM inventory_accounting_mappings m USING inventory_transaction_types t, _link l WHERE m.transaction_type_id = t.id AND t.code = l.inv;
INSERT INTO inventory_accounting_mappings (transaction_type_id, posting_field_id, value_source)
SELECT t.id, f.id, x.src::inv_value_source
  FROM _link l
  JOIN inventory_transaction_types t ON t.code = l.inv
  JOIN posting_contract_fields c ON c.document_type_id = t.accounting_document_type_id
  JOIN posting_field_definitions f ON f.id = c.field_id
  JOIN (VALUES ('GOODS_AMOUNT', 'DOCUMENT_TOTAL_COST'), ('CUSTOMER_TAFS', 'COUNTERPARTY_ACCOUNTING_DETAIL'),
               ('COSTCENTER_TAFS', 'COST_CENTER_ACCOUNTING_DETAIL'), ('PROJECT_TAFS', 'PROJECT_ACCOUNTING_DETAIL')) AS x(key, src) ON x.key = f.key
ON CONFLICT (transaction_type_id, posting_field_id) DO NOTHING;
UPDATE inventory_transaction_types t SET
       requires_counterparty = EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.transaction_type_id = t.id AND m.value_source = 'COUNTERPARTY_ACCOUNTING_DETAIL'),
       requires_cost_center  = EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.transaction_type_id = t.id AND m.value_source = 'COST_CENTER_ACCOUNTING_DETAIL'),
       requires_project      = EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.transaction_type_id = t.id AND m.value_source = 'PROJECT_ACCOUNTING_DETAIL')
  FROM _link l WHERE t.code = l.inv;

-- ── ۶. فروش، برگشت از فروش، برگشت از خرید: بدون سند انبار ───────────
UPDATE inventory_transaction_types SET requires_accounting = FALSE, accounting_document_type_id = NULL, updated_at = NOW()
 WHERE code IN ('INV_R_SALES_RETURN', 'INV_I_SALE', 'INV_I_PURCHASE_RETURN');
DELETE FROM inventory_accounting_mappings m USING inventory_transaction_types t
 WHERE m.transaction_type_id = t.id AND t.code IN ('INV_R_SALES_RETURN', 'INV_I_SALE', 'INV_I_PURCHASE_RETURN');

-- ── ۷. پاک‌سازی: انواع سند INV_* و فیلدهای بی‌استفاده ────────────────
DELETE FROM posting_contract_fields c USING posting_document_types d
 WHERE c.document_type_id = d.id AND d.code LIKE 'INV\_%'
   AND NOT EXISTS (SELECT 1 FROM inventory_transaction_types t WHERE t.accounting_document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM journal_entries j WHERE j.posting_document_type_id = d.id);
DELETE FROM posting_document_types d
 WHERE d.code LIKE 'INV\_%'
   AND NOT EXISTS (SELECT 1 FROM inventory_transaction_types t WHERE t.accounting_document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM posting_contract_fields c WHERE c.document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM journal_entries j WHERE j.posting_document_type_id = d.id);
DELETE FROM posting_field_definitions f
 WHERE f.key IN ('COUNTERPARTY_DETAIL', 'PROJECT_DETAIL')
   AND NOT EXISTS (SELECT 1 FROM posting_contract_fields c WHERE c.field_id = f.id)
   AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.amount_field_id = f.id OR l.detail_field_id = f.id)
   AND NOT EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.posting_field_id = f.id);
