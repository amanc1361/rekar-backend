-- 000112_posting_defaults_from_platform
--
-- تعریف‌های موتور ثبت سند که مالک محصول در پنل پلتفرم ساخته، به‌عنوان داده‌ی
-- پایه‌ی سیستم. این فایل از خروجی «خروجی تعریف‌ها» ی پنل تولید شده (نه با دست).
-- همه‌چیز با کلید کسب‌وکار (کلید فیلد، کد نوع سند، کد معین، نوع+معین+کد
-- تفصیلی)؛ روی دیتابیسی که این تعریف‌ها را دارد بی‌اثر است.
--
-- سپس انواع عملیات انبار به همین انواع سند وصل می‌شوند و نگاشتشان از کلید
-- فیلدها ساخته می‌شود؛ پرچم‌های «طرف مقابل/مرکز هزینه الزامی» از نگاشت مشتق.

-- ── ۱. فیلدها ──
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('COSTCENTER_TAFS', 'detail', 'مرکز هزینه', 'ارسال تفصیلی مرکز هزینه مربوطه ', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('COUNTERPARTY_DETAIL', 'detail', 'تفصیلی طرف مقابل', 'تفصیلی شخص (مشتری یا تأمین‌کننده) در سند انبار', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('CUSTOMER_TAFS', 'detail', 'فروشنده', 'تفصیلی بستانکار فروشنده', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('DISCOUNT_AMOUNT', 'amount', 'کسورات خرید', 'مبلغ کسورات خرید', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('DISCOUNT_TAFS', 'detail', 'کسورات خرید', 'تفصیلی کسورات رسید خرید کالا و خدمات', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('GOODS_AMOUNT', 'amount', 'مبلغ کالا', 'جمع مبلغ کالا', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('GOODS_TAFS', 'detail', 'مبلغ کالا', 'طرف حساب موجودی کالا', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('INVENTORY_VALUE', 'amount', 'ارزش انبار', 'جمع بهای تمام‌شده‌ی ردیف‌های سند انبار', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('PROJECT_DETAIL', 'detail', 'تفصیلی پروژه', 'تفصیلی پروژه در سند انبار', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('VAT_AMOUNT', 'amount', 'مالیات بر ارزش افزوده', 'مبلف مالیات بر ارزش افزوده خرید', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('VAT_TAFS', 'detail', 'مالیات بر ارزش افزوده خرید', 'سرفصل مالیات بر ارزش افزوده خرید', TRUE) ON CONFLICT (key) DO NOTHING;
INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES ('WAREHOUSE_DETAIL', 'detail', 'تفصیلی انبار', 'تفصیلی انبارِ سند انبار (در انتقال: مبدأ برای حواله، مقصد برای رسید)', TRUE) ON CONFLICT (key) DO NOTHING;

-- ── ۲. انواع سند و قرارداد ──
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('BACKCONSIGNMENT_ISSUE', 'حواله برگشت امانی دیگران', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('BACKED_FROMCON_RECIEPT', 'رسید برگشت از مصرف', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('BACKED_FROMENTRUSTED_RECIEP', 'رسید برگشت از امانی نزد دیگران', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('BACKED_FROMPRO_RECIEPT', 'رسید برگشت از خط تولید', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('BEGINING_INV_RECIEPT', 'رسید موجودی اول دوره', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('BUY_RECEIPT', 'فاکتور خرید', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'inactive') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('CONSIGNMENT_ISSUE', 'حواله امانی', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('CONSUMPTION_ISSUE', 'حواله مصرف', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('ENTRUSTEDIEM_RECIEPT', 'رسید امانی', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('EXTRA_INV_RECIEPT', 'رسید فزونی انبار', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('OTHER_ISSUES', 'سایر حواله ها', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'draft') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('OTHER_RECIEPT', 'سایر رسیدها', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('PRODUCTION_RECIEPT', 'رسید تولید محصولات', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('SAMPLE_SEND_ISSUE', 'حواله رسال نمونه', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('SHORTAGE_ISSUE', 'حواله کسری انبار', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_document_types (code, title, description_template, status) VALUES ('TOPRO_ISSUE', 'حواله ارسال به خط تولید', 'بابت {Title} شماره {DocumentNumber} {ExtraDescription}', 'active') ON CONFLICT (code) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BACKCONSIGNMENT_ISSUE' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BACKCONSIGNMENT_ISSUE' AND f.key = 'CUSTOMER_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BACKED_FROMCON_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BACKED_FROMENTRUSTED_RECIEP' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BACKED_FROMENTRUSTED_RECIEP' AND f.key = 'CUSTOMER_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BACKED_FROMPRO_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BEGINING_INV_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BEGINING_INV_RECIEPT' AND f.key = 'GOODS_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'DISCOUNT_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 3 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'VAT_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 4 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'CUSTOMER_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 5 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'DISCOUNT_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 6 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'GOODS_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 7 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'BUY_RECEIPT' AND f.key = 'VAT_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'CONSIGNMENT_ISSUE' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'CONSIGNMENT_ISSUE' AND f.key = 'CUSTOMER_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'CONSUMPTION_ISSUE' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'CONSUMPTION_ISSUE' AND f.key = 'COSTCENTER_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'ENTRUSTEDIEM_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 2 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'ENTRUSTEDIEM_RECIEPT' AND f.key = 'CUSTOMER_TAFS' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'EXTRA_INV_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'OTHER_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'PRODUCTION_RECIEPT' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'SAMPLE_SEND_ISSUE' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'SHORTAGE_ISSUE' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence) SELECT d.id, f.id, TRUE, 1 FROM posting_document_types d, posting_field_definitions f WHERE d.code = 'TOPRO_ISSUE' AND f.key = 'GOODS_AMOUNT' ON CONFLICT (document_type_id, field_id) DO NOTHING;

-- «رسید موجودی اول دوره»: GOODS_TAFS در قرارداد الزامی بود ولی هیچ ردیف قالبی
-- از آن استفاده نمی‌کند؛ موتور فیلد الزامیِ نیامده را رد می‌کند، پس هر رسید اول
-- دوره شکست می‌خورد. اختیاری می‌شود (چون مصرف نمی‌شود، اثر دیگری ندارد).
UPDATE posting_contract_fields c SET is_required = FALSE
  FROM posting_document_types d, posting_field_definitions f
 WHERE c.document_type_id = d.id AND c.field_id = f.id AND d.code = 'BEGINING_INV_RECIEPT' AND f.key = 'GOODS_TAFS';

-- ── ۳. ردیف‌های قالب (هر نوع در یک دستور؛ فقط اگر هیچ ردیفی ندارد) ──
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'BACKCONSIGNMENT_ISSUE'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '30201', 'from_request', NULL, NULL, NULL, 'CUSTOMER_TAFS', '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '10507', 'fixed', 0, '10507', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'BACKED_FROMCON_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '70601', 'fixed', 0, '70601', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'BACKED_FROMENTRUSTED_RECIEP'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '10508', 'from_request', NULL, NULL, NULL, 'CUSTOMER_TAFS', '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'BACKED_FROMPRO_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'debit', '10503', 'fixed', 0, '10503', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '10502', 'fixed', 0, '10502', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'BEGINING_INV_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '80901', 'none', NULL, NULL, NULL, NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'BUY_RECEIPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE),
       (2, 'طرف حساب بستانکار', 'GOODS_AMOUNT', 'credit', '30101', 'from_request', NULL, NULL, NULL, 'CUSTOMER_TAFS', '', TRUE),
       (3, 'مالیات بر ارزش افزوده', 'VAT_AMOUNT', 'debit', '10603', 'fixed', 0, '10603', '0000001', NULL, '', TRUE),
       (5, 'کسورات خرید', 'GOODS_AMOUNT', 'debit', '30101', 'from_request', NULL, NULL, NULL, 'CUSTOMER_TAFS', '', TRUE),
       (6, 'کسورات خرید', 'GOODS_AMOUNT', 'credit', '60201', 'fixed', 0, '60201', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'CONSIGNMENT_ISSUE'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'debit', '10508', 'from_request', NULL, NULL, NULL, 'CUSTOMER_TAFS', '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'CONSUMPTION_ISSUE'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '70310', 'from_request', NULL, NULL, NULL, 'COSTCENTER_TAFS', '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'ENTRUSTEDIEM_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '10507', 'fixed', 0, '10507', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '30201', 'from_request', NULL, NULL, NULL, 'CUSTOMER_TAFS', '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'EXTRA_INV_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '60206', 'none', NULL, NULL, NULL, NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'OTHER_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '10507', 'fixed', 0, '10507', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'PRODUCTION_RECIEPT'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'debit', '10501', 'fixed', 0, '10501', '0000002', NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '10502', 'fixed', 0, '10502', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'SAMPLE_SEND_ISSUE'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '70402', 'fixed', 0, '70402', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'SHORTAGE_ISSUE'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا', 'GOODS_AMOUNT', 'debit', '70606', 'none', NULL, NULL, NULL, NULL, '', TRUE),
       (2, 'مبلغ کالا', 'GOODS_AMOUNT', 'credit', '10501', 'fixed', 0, '10501', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;
WITH dt AS (SELECT id FROM posting_document_types WHERE code = 'TOPRO_ISSUE'
                AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = posting_document_types.id))
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source,
       default_tafsili_id, detail_field_id, description_template, is_active)
SELECT dt.id, x.seq, x.title, af.id, x.side, x.moen, x.src,
       (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = x.tty AND t.moen_code = x.tmoen AND t.code = x.tcode),
       df.id, x.descr, x.active
  FROM dt, (VALUES
       (1, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'debit', '10502', 'fixed', 0, '10502', '0000001', NULL, '', TRUE),
       (2, 'مبلغ کالا- موجودی کالا', 'GOODS_AMOUNT', 'credit', '10503', 'fixed', 0, '10503', '0000001', NULL, '', TRUE)
  ) AS x(seq, title, afield, side, moen, src, tty, tmoen, tcode, dfield, descr, active)
  JOIN posting_field_definitions af ON af.key = x.afield
  LEFT JOIN posting_field_definitions df ON df.key = x.dfield;

-- ── ۴. پیوند انواع عملیات انبار به انواع سند ──
CREATE TEMP TABLE _link (inv text, doc text, title text, dir inv_direction, ord int) ON COMMIT DROP;
INSERT INTO _link VALUES
    ('INV_R_OPENING',              'BEGINING_INV_RECIEPT',        NULL, NULL, NULL),
    ('INV_R_PRODUCTION',           'PRODUCTION_RECIEPT',          NULL, NULL, NULL),
    ('INV_R_CONSIGNMENT_IN',       'ENTRUSTEDIEM_RECIEPT',        NULL, NULL, NULL),
    ('INV_R_RETURN_PRODUCTION',    'BACKED_FROMPRO_RECIEPT',      NULL, NULL, NULL),
    ('INV_R_RETURN_CONSUMPTION',   'BACKED_FROMCON_RECIEPT',      NULL, NULL, NULL),
    ('INV_R_RETURN_CONSIGNED_OUT', 'BACKED_FROMENTRUSTED_RECIEP', NULL, NULL, NULL),
    ('INV_R_SURPLUS',              'EXTRA_INV_RECIEPT',           NULL, NULL, NULL),
    ('INV_R_OTHER',                'OTHER_RECIEPT',               NULL, NULL, NULL),
    ('INV_I_CONSUMPTION',          'CONSUMPTION_ISSUE',           NULL, NULL, NULL),
    ('INV_I_CONSIGNMENT_OUT',      'CONSIGNMENT_ISSUE',           NULL, NULL, NULL),
    ('INV_I_RETURN_CONSIGNED_IN',  'BACKCONSIGNMENT_ISSUE',       NULL, NULL, NULL),
    ('INV_I_SAMPLE_GIFT',          'SAMPLE_SEND_ISSUE',           NULL, NULL, NULL),
    ('INV_I_SHORTAGE',             'SHORTAGE_ISSUE',              NULL, NULL, NULL),
    -- انواع تازه برای تعریف‌هایی که نوع عملیات نداشتند
    ('INV_I_TO_PRODUCTION',        'TOPRO_ISSUE',                 'ارسال به خط تولید', 'issue', 15),
    ('INV_I_OTHER',                'OTHER_ISSUES',                'سایر',               'issue', 120);

INSERT INTO inventory_transaction_types (code, title, direction, accounting_document_type_id, requires_accounting, sort_order)
SELECT l.inv, l.title, l.dir, d.id, TRUE, l.ord
  FROM _link l JOIN posting_document_types d ON d.code = l.doc
 WHERE l.title IS NOT NULL
ON CONFLICT (code) DO NOTHING;

UPDATE inventory_transaction_types t SET accounting_document_type_id = d.id, requires_accounting = TRUE, updated_at = NOW()
  FROM _link l JOIN posting_document_types d ON d.code = l.doc
 WHERE t.code = l.inv;

-- ── ۵. نگاشت از کلید فیلدهای قرارداد ──
DELETE FROM inventory_accounting_mappings m USING inventory_transaction_types t, _link l
 WHERE m.transaction_type_id = t.id AND t.code = l.inv;
INSERT INTO inventory_accounting_mappings (transaction_type_id, posting_field_id, value_source)
SELECT t.id, f.id, x.src::inv_value_source
  FROM _link l
  JOIN inventory_transaction_types t ON t.code = l.inv
  JOIN posting_contract_fields c ON c.document_type_id = t.accounting_document_type_id
  JOIN posting_field_definitions f ON f.id = c.field_id
  JOIN (VALUES ('GOODS_AMOUNT', 'DOCUMENT_TOTAL_COST'),
               ('CUSTOMER_TAFS', 'COUNTERPARTY_ACCOUNTING_DETAIL'),
               ('COSTCENTER_TAFS', 'COST_CENTER_ACCOUNTING_DETAIL')) AS x(key, src) ON x.key = f.key
ON CONFLICT (transaction_type_id, posting_field_id) DO NOTHING;

-- ── ۶. پرچم‌ها از نگاشت (نه با دست) ──
UPDATE inventory_transaction_types t SET
       requires_counterparty = EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.transaction_type_id = t.id AND m.value_source = 'COUNTERPARTY_ACCOUNTING_DETAIL'),
       requires_cost_center  = EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.transaction_type_id = t.id AND m.value_source = 'COST_CENTER_ACCOUNTING_DETAIL'),
       requires_project      = EXISTS (SELECT 1 FROM inventory_accounting_mappings m WHERE m.transaction_type_id = t.id AND m.value_source = 'PROJECT_ACCOUNTING_DETAIL')
  FROM _link l WHERE t.code = l.inv;

-- ── ۷. انواع سند INV_* که جایگزین شدند (بدون ارجاع، بدون ردیف، بدون سند) ──
DELETE FROM posting_contract_fields c USING posting_document_types d
 WHERE c.document_type_id = d.id AND d.code LIKE 'INV\_%'
   AND NOT EXISTS (SELECT 1 FROM inventory_transaction_types t WHERE t.accounting_document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM journal_entries j WHERE j.posting_document_type_id = d.id);
DELETE FROM posting_document_types d
 WHERE d.code LIKE 'INV\_%'
   AND NOT EXISTS (SELECT 1 FROM inventory_transaction_types t WHERE t.accounting_document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM journal_entries j WHERE j.posting_document_type_id = d.id)
   AND NOT EXISTS (SELECT 1 FROM posting_contract_fields c WHERE c.document_type_id = d.id);
