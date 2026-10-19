-- 000154_fixed_assets_v2
--
-- بازطراحی ماژول دارایی ثابت: فقط وابسته به حسابداری و فقط از راه موتور مرکزی ثبت (بدون کد حساب در کد).
--   ۱) حسابداری: نوع تفصیلی «گروه دارایی ثابت» (۶۱) — هر گروه دارایی تفصیلی خودش را دارد (accounting_detail_id) و ردیف‌های
--      بهای دارایی، استهلاک انباشته، در جریان تکمیل، کاهش ارزش و مازاد تجدید ارزیابی با تفصیلی گروه ثبت می‌شوند؛
--      معین‌های تازه‌ی کدینگ پیش‌فرض (کاهش ارزش انباشته، مازاد تجدید ارزیابی، زیان کاهش ارزش) و هم‌گام‌سازی همه‌ی شرکت‌ها.
--   ۲) موتور ثبت: گروه «دارایی ثابت»، کلیدهای مبلغ/تفصیلی و نوع‌های سند با قالب (شرکت فقط سرفصل را تغییر می‌دهد).
--   ۳) جدول‌های ماژول (بازطراحی؛ داده‌ی واقعی وجود ندارد): گروه، محل، تحویل‌گیرنده، کارت دارایی، تاریخچه‌ی رویدادهای مالی،
--      اجرای استهلاک (یکتا برای هر دارایی/دوره)، انتقال، شمارش فیزیکی، پیوست. بدون وابستگی به فروشگاه/انبار/حقوق.
--   ۴) مجوزهای تفکیک‌شده.

-- ── ۱) حسابداری ─────────────────────────────────────────────────────────
INSERT INTO tafsili_types (id, name, sort_order, updated_at)
VALUES (61, 'گروه دارایی ثابت', 61, NOW())
ON CONFLICT (id) DO NOTHING;

INSERT INTO coa_default_accounts (code, parent_code, level, name) VALUES
    ('20104', '201', 2, 'کاهش ارزش انباشته دارایی های ثابت مشهود'),
    ('50303', '503', 2, 'مازاد تجدید ارزیابی دارایی ها'),
    ('70704', '707', 2, 'زیان کاهش ارزش دارایی ها')
ON CONFLICT (code) DO NOTHING;

INSERT INTO coa_default_moen_tafsili_types (moen_code, type_id)
SELECT x.code, 61 FROM (VALUES ('20101'), ('20102'), ('20103'), ('20104'), ('50303')) AS x(code)
WHERE NOT EXISTS (SELECT 1 FROM coa_default_moen_tafsili_types t WHERE t.moen_code = x.code AND t.type_id = 61);

-- تفصیلی پیش‌فرض «دارایی‌های ثابت — عمومی» (نوع ۶۱) برای هر شرکت، مستقل از خرید ماژول دارایی ثابت: سندهای غیرِ این ماژول
-- که به این معین‌ها ثبت می‌کنند (مثل «تحویل اموال» انبار) با آن ثبت می‌شوند، چون معینِ دارای نوع تفصیلی، تفصیلی اجباری دارد.
INSERT INTO coa_default_tafsilis (type_id, moen_code, code, name)
SELECT 61, NULL, '6100001', 'دارایی های ثابت - عمومی'
WHERE NOT EXISTS (SELECT 1 FROM coa_default_tafsilis WHERE type_id = 61 AND code = '6100001');

-- همه‌ی شرکت‌های موجود: معین‌ها و نگاشت نوع تفصیلیِ کم را هم‌گام کن (تابع غیرتکراری کدینگ)
SELECT seed_default_chart_of_accounts(id) FROM tenants;

-- ── ۲) موتور مرکزی ثبت ───────────────────────────────────────────────────
-- «تحویل اموال» انبار (دارایی در جریان تکمیل) با تفصیلی پیش‌فرض عمومی؛ رفتار انبار بدون تغییر و بی‌نیاز به این ماژول
UPDATE posting_template_lines l SET detail_source = 'fixed',
       default_tafsili_id = (SELECT t.id FROM coa_default_tafsilis t WHERE t.type_id = 61 AND t.code = '6100001')
  FROM posting_document_types d
 WHERE d.id = l.document_type_id AND d.code NOT LIKE 'FA\_%' AND l.detail_source = 'none'
   AND l.default_moen_code IN ('20101', '20102', '20103', '20104', '50303');

INSERT INTO posting_document_groups (code, title, sort_order)
SELECT 'FIXED_ASSETS', 'دارایی ثابت', COALESCE(MAX(sort_order), 0) + 1 FROM posting_document_groups
ON CONFLICT (code) DO NOTHING;

INSERT INTO posting_field_definitions (key, field_type, title, description, is_active) VALUES
    ('FA_CATEGORY_TAFS', 'detail', 'تفصیلی گروه دارایی', 'تفصیلی گروه دارایی ثابت (نوع ۶۱)', TRUE),
    ('FA_PARTY_TAFS',    'detail', 'طرف حساب دارایی ثابت', 'فروشنده، خریدار یا شریک (تفصیلی اشخاص)', TRUE),
    ('FA_ACQ_COST',          'amount', 'بهای تحصیل دارایی', 'بهای دارایی آماده‌ی بهره‌برداری', TRUE),
    ('FA_ACQ_CIP_COST',      'amount', 'بهای تحصیل دارایی در جریان تکمیل', 'بهای دارایی‌ای که هنوز آماده‌ی بهره‌برداری نیست', TRUE),
    ('FA_ACQ_VAT',           'amount', 'ارزش افزوده‌ی خرید دارایی', 'مالیات بر ارزش افزوده‌ی قابل استرداد خرید', TRUE),
    ('FA_ACQ_PAYABLE',       'amount', 'بستانکاری فروشنده‌ی دارایی', 'خرید نسیه از فروشنده (پرداخت با خزانه‌داری)', TRUE),
    ('FA_ACQ_CAPITAL',       'amount', 'آورده‌ی شریک', 'دارایی آورده‌شده توسط شریک/صاحب سرمایه', TRUE),
    ('FA_ACQ_GRANT',         'amount', 'تحصیل بلاعوض', 'دارایی دریافتی بدون پرداخت', TRUE),
    ('FA_OPEN_COST',         'amount', 'بهای دارایی افتتاحیه', 'بهای اولیه‌ی دارایی منتقل‌شده از سیستم قبلی', TRUE),
    ('FA_OPEN_CIP_COST', 'amount', 'بهای دارایی در جریان تکمیل افتتاحیه', 'بهای دارایی در جریان تکمیل افتتاحیه', TRUE),
    ('FA_OPEN_ACC_DEP',      'amount', 'استهلاک انباشته‌ی افتتاحیه', 'استهلاک انباشته‌ی دوره‌های پیشین', TRUE),
    ('FA_OPEN_NBV',          'amount', 'ارزش دفتری افتتاحیه', 'بهای افتتاحیه منهای استهلاک انباشته‌ی آن', TRUE),
    ('FA_ADD_COST',          'amount', 'افزایش بهای دارایی', 'مخارج سرمایه‌ای (حمل، نصب، بهسازی…)', TRUE),
    ('FA_ADD_CIP_COST', 'amount', 'مخارج دارایی در جریان تکمیل', 'مخارج دارایی در جریان تکمیل', TRUE),
    ('FA_ADD_VAT', 'amount', 'ارزش افزوده‌ی مخارج سرمایه‌ای', 'ارزش افزوده‌ی مخارج سرمایه‌ای', TRUE),
    ('FA_ADD_PAYABLE', 'amount', 'بستانکاری مخارج سرمایه‌ای', 'بستانکاری مخارج سرمایه‌ای', TRUE),
    ('FA_CAPITALIZE',        'amount', 'سرمایه‌ای شدن دارایی در جریان تکمیل', 'انتقال به دارایی آماده‌ی بهره‌برداری', TRUE),
    ('FA_DEPR_EXPENSE',      'amount', 'هزینه‌ی استهلاک', 'به تفکیک مرکز هزینه', TRUE),
    ('FA_DEPR_ACCUM',        'amount', 'استهلاک انباشته‌ی دوره', 'به تفکیک گروه دارایی', TRUE),
    ('FA_REVAL_UP', 'amount', 'افزایش تجدید ارزیابی', 'افزایش تجدید ارزیابی', TRUE),
    ('FA_REVAL_DOWN_SURPLUS', 'amount', 'کاهش تجدید ارزیابی از مازاد', 'کاهش تجدید ارزیابی از مازاد', TRUE),
    ('FA_REVAL_DOWN_LOSS', 'amount', 'کاهش تجدید ارزیابی به زیان', 'کاهش تجدید ارزیابی به زیان', TRUE),
    ('FA_REVAL_DOWN',        'amount', 'کاهش تجدید ارزیابی', 'جمع کاهش (از مازاد و زیان)', TRUE),
    ('FA_IMPAIRMENT', 'amount', 'کاهش ارزش', 'کاهش ارزش', TRUE),
    ('FA_DISP_PROCEEDS', 'amount', 'مبلغ فروش/واگذاری', 'مبلغ فروش/واگذاری', TRUE),
    ('FA_DISP_ACC_DEP', 'amount', 'حذف استهلاک انباشته', 'حذف استهلاک انباشته', TRUE),
    ('FA_DISP_IMPAIRMENT', 'amount', 'حذف کاهش ارزش انباشته', 'حذف کاهش ارزش انباشته', TRUE),
    ('FA_DISP_COST', 'amount', 'حذف بهای دارایی', 'حذف بهای دارایی', TRUE),
    ('FA_DISP_CIP_COST', 'amount', 'حذف دارایی در جریان تکمیل', 'حذف دارایی در جریان تکمیل', TRUE),
    ('FA_DISP_GAIN', 'amount', 'سود فروش/واگذاری', 'سود فروش/واگذاری', TRUE),
    ('FA_DISP_LOSS', 'amount', 'زیان فروش/واگذاری', 'زیان فروش/واگذاری', TRUE),
    ('FA_DISP_REVAL_SURPLUS','amount', 'انتقال مازاد تجدید ارزیابی', 'مازاد تحقق‌یافته به سود انباشته', TRUE)
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_document_types (code, title, description_template, status, group_id)
SELECT x.code, x.title, x.tpl, 'active', g.id
  FROM posting_document_groups g, (VALUES
    ('FA_ACQUISITION',    'تحصیل دارایی ثابت',          'تحصیل دارایی {DocumentNumber} {ExtraDescription}'),
    ('FA_OPENING',        'دارایی ثابت افتتاحیه',        'دارایی افتتاحیه {DocumentNumber} {ExtraDescription}'),
    ('FA_IMPROVEMENT',    'مخارج سرمایه‌ای دارایی',      'مخارج سرمایه‌ای دارایی {DocumentNumber} {ExtraDescription}'),
    ('FA_CAPITALIZATION', 'سرمایه‌ای شدن دارایی',        'آماده‌ی بهره‌برداری شدن دارایی {DocumentNumber} {ExtraDescription}'),
    ('FA_DEPRECIATION',   'استهلاک دارایی‌های ثابت',     'استهلاک دارایی‌های ثابت {DocumentNumber} {ExtraDescription}'),
    ('FA_REVALUATION',    'تجدید ارزیابی دارایی',        'تجدید ارزیابی دارایی {DocumentNumber} {ExtraDescription}'),
    ('FA_IMPAIRMENT',     'کاهش ارزش دارایی',            'کاهش ارزش دارایی {DocumentNumber} {ExtraDescription}'),
    ('FA_SALE',           'فروش دارایی ثابت',            'فروش دارایی {DocumentNumber} {ExtraDescription}'),
    ('FA_DISPOSAL',       'اسقاط/خروج دارایی ثابت',      'خروج دارایی {DocumentNumber} {ExtraDescription}')
  ) AS x(code, title, tpl)
 WHERE g.code = 'FIXED_ASSETS'
ON CONFLICT (code) DO NOTHING;

-- قرارداد: کلیدهای هر نوع سند (همه اختیاری؛ صفر = ردیف ساخته نمی‌شود)
INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, FALSE, x.seq
  FROM (VALUES
    ('FA_ACQUISITION', 'FA_ACQ_COST', 1), ('FA_ACQUISITION', 'FA_ACQ_CIP_COST', 2), ('FA_ACQUISITION', 'FA_ACQ_VAT', 3),
    ('FA_ACQUISITION', 'FA_ACQ_PAYABLE', 4), ('FA_ACQUISITION', 'FA_ACQ_CAPITAL', 5), ('FA_ACQUISITION', 'FA_ACQ_GRANT', 6),
    ('FA_ACQUISITION', 'FA_CATEGORY_TAFS', 7), ('FA_ACQUISITION', 'FA_PARTY_TAFS', 8),
    ('FA_OPENING', 'FA_OPEN_COST', 1), ('FA_OPENING', 'FA_OPEN_CIP_COST', 2), ('FA_OPENING', 'FA_OPEN_ACC_DEP', 3),
    ('FA_OPENING', 'FA_OPEN_NBV', 4), ('FA_OPENING', 'FA_CATEGORY_TAFS', 5),
    ('FA_IMPROVEMENT', 'FA_ADD_COST', 1), ('FA_IMPROVEMENT', 'FA_ADD_CIP_COST', 2), ('FA_IMPROVEMENT', 'FA_ADD_VAT', 3),
    ('FA_IMPROVEMENT', 'FA_ADD_PAYABLE', 4), ('FA_IMPROVEMENT', 'FA_CATEGORY_TAFS', 5), ('FA_IMPROVEMENT', 'FA_PARTY_TAFS', 6),
    ('FA_CAPITALIZATION', 'FA_CAPITALIZE', 1), ('FA_CAPITALIZATION', 'FA_CATEGORY_TAFS', 2),
    ('FA_DEPRECIATION', 'FA_DEPR_EXPENSE', 1), ('FA_DEPRECIATION', 'FA_DEPR_ACCUM', 2),
    ('FA_DEPRECIATION', 'COSTCENTER_TAFS', 3), ('FA_DEPRECIATION', 'FA_CATEGORY_TAFS', 4),
    ('FA_REVALUATION', 'FA_REVAL_UP', 1), ('FA_REVALUATION', 'FA_REVAL_DOWN_SURPLUS', 2), ('FA_REVALUATION', 'FA_REVAL_DOWN_LOSS', 3),
    ('FA_REVALUATION', 'FA_REVAL_DOWN', 4), ('FA_REVALUATION', 'FA_CATEGORY_TAFS', 5),
    ('FA_IMPAIRMENT', 'FA_IMPAIRMENT', 1), ('FA_IMPAIRMENT', 'FA_CATEGORY_TAFS', 2),
    ('FA_SALE', 'FA_DISP_PROCEEDS', 1), ('FA_SALE', 'FA_DISP_ACC_DEP', 2), ('FA_SALE', 'FA_DISP_IMPAIRMENT', 3),
    ('FA_SALE', 'FA_DISP_COST', 4), ('FA_SALE', 'FA_DISP_CIP_COST', 5), ('FA_SALE', 'FA_DISP_GAIN', 6), ('FA_SALE', 'FA_DISP_LOSS', 7),
    ('FA_SALE', 'FA_DISP_REVAL_SURPLUS', 8), ('FA_SALE', 'FA_CATEGORY_TAFS', 9), ('FA_SALE', 'FA_PARTY_TAFS', 10),
    ('FA_DISPOSAL', 'FA_DISP_PROCEEDS', 1), ('FA_DISPOSAL', 'FA_DISP_ACC_DEP', 2), ('FA_DISPOSAL', 'FA_DISP_IMPAIRMENT', 3),
    ('FA_DISPOSAL', 'FA_DISP_COST', 4), ('FA_DISPOSAL', 'FA_DISP_CIP_COST', 5), ('FA_DISPOSAL', 'FA_DISP_GAIN', 6), ('FA_DISPOSAL', 'FA_DISP_LOSS', 7),
    ('FA_DISPOSAL', 'FA_DISP_REVAL_SURPLUS', 8), ('FA_DISPOSAL', 'FA_CATEGORY_TAFS', 9), ('FA_DISPOSAL', 'FA_PARTY_TAFS', 10)
  ) AS x(doc, key, seq)
  JOIN posting_document_types d ON d.code = x.doc
  JOIN posting_field_definitions f ON f.key = x.key
ON CONFLICT (document_type_id, field_id) DO NOTHING;

-- قالب‌ها: یک معین و یک تفصیلی برای هر ردیف (none | from_request)؛ سرفصل‌ها از کدینگ پیش‌فرض، شرکت قابل تغییر می‌دهد
INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code,
                                    detail_source, detail_field_id, is_active)
SELECT d.id, x.seq, x.title, af.id, x.side, x.moen,
       CASE WHEN x.dkey IS NULL THEN 'none' ELSE 'from_request' END, df.id, TRUE
  FROM (VALUES
    ('FA_ACQUISITION', 1, 'بهای دارایی',                       'FA_ACQ_COST',           'debit',  '20101', 'FA_CATEGORY_TAFS'),
    ('FA_ACQUISITION', 2, 'دارایی در جریان تکمیل',             'FA_ACQ_CIP_COST',       'debit',  '20103', 'FA_CATEGORY_TAFS'),
    ('FA_ACQUISITION', 3, 'ارزش افزوده‌ی خرید',                'FA_ACQ_VAT',            'debit',  '10603', NULL),
    ('FA_ACQUISITION', 4, 'بستانکاری فروشنده',                 'FA_ACQ_PAYABLE',        'credit', '30201', 'FA_PARTY_TAFS'),
    ('FA_ACQUISITION', 5, 'آورده‌ی شریک',                      'FA_ACQ_CAPITAL',        'credit', '50101', 'FA_PARTY_TAFS'),
    ('FA_ACQUISITION', 6, 'تحصیل بلاعوض',                      'FA_ACQ_GRANT',          'credit', '60301', NULL),
    ('FA_OPENING', 1, 'بهای دارایی افتتاحیه',                  'FA_OPEN_COST',          'debit',  '20101', 'FA_CATEGORY_TAFS'),
    ('FA_OPENING', 2, 'دارایی در جریان تکمیل افتتاحیه',        'FA_OPEN_CIP_COST',      'debit',  '20103', 'FA_CATEGORY_TAFS'),
    ('FA_OPENING', 3, 'استهلاک انباشته‌ی افتتاحیه',            'FA_OPEN_ACC_DEP',       'credit', '20102', 'FA_CATEGORY_TAFS'),
    ('FA_OPENING', 4, 'تراز افتتاحیه — ارزش دفتری',           'FA_OPEN_NBV',           'credit', '80901', NULL),
    ('FA_OPENING', 5, 'تراز افتتاحیه — در جریان تکمیل',        'FA_OPEN_CIP_COST',      'credit', '80901', NULL),
    ('FA_IMPROVEMENT', 1, 'افزایش بهای دارایی',                'FA_ADD_COST',           'debit',  '20101', 'FA_CATEGORY_TAFS'),
    ('FA_IMPROVEMENT', 2, 'مخارج دارایی در جریان تکمیل',       'FA_ADD_CIP_COST',       'debit',  '20103', 'FA_CATEGORY_TAFS'),
    ('FA_IMPROVEMENT', 3, 'ارزش افزوده‌ی مخارج',               'FA_ADD_VAT',            'debit',  '10603', NULL),
    ('FA_IMPROVEMENT', 4, 'بستانکاری طرف حساب',                'FA_ADD_PAYABLE',        'credit', '30201', 'FA_PARTY_TAFS'),
    ('FA_CAPITALIZATION', 1, 'دارایی آماده‌ی بهره‌برداری',     'FA_CAPITALIZE',         'debit',  '20101', 'FA_CATEGORY_TAFS'),
    ('FA_CAPITALIZATION', 2, 'دارایی در جریان تکمیل',          'FA_CAPITALIZE',         'credit', '20103', 'FA_CATEGORY_TAFS'),
    ('FA_DEPRECIATION', 1, 'هزینه‌ی استهلاک',                 'FA_DEPR_EXPENSE',       'debit',  '70312', 'COSTCENTER_TAFS'),
    ('FA_DEPRECIATION', 2, 'استهلاک انباشته',                 'FA_DEPR_ACCUM',         'credit', '20102', 'FA_CATEGORY_TAFS'),
    ('FA_REVALUATION', 1, 'افزایش بهای دارایی (تجدید ارزیابی)','FA_REVAL_UP',           'debit',  '20101', 'FA_CATEGORY_TAFS'),
    ('FA_REVALUATION', 2, 'مازاد تجدید ارزیابی',               'FA_REVAL_UP',           'credit', '50303', 'FA_CATEGORY_TAFS'),
    ('FA_REVALUATION', 3, 'کاهش از مازاد تجدید ارزیابی',       'FA_REVAL_DOWN_SURPLUS', 'debit',  '50303', 'FA_CATEGORY_TAFS'),
    ('FA_REVALUATION', 4, 'زیان کاهش ارزش (تجدید ارزیابی)',    'FA_REVAL_DOWN_LOSS',    'debit',  '70704', NULL),
    ('FA_REVALUATION', 5, 'کاهش بهای دارایی (تجدید ارزیابی)', 'FA_REVAL_DOWN',         'credit', '20101', 'FA_CATEGORY_TAFS'),
    ('FA_IMPAIRMENT', 1, 'زیان کاهش ارزش',                    'FA_IMPAIRMENT',         'debit',  '70704', NULL),
    ('FA_IMPAIRMENT', 2, 'کاهش ارزش انباشته',                 'FA_IMPAIRMENT',         'credit', '20104', 'FA_CATEGORY_TAFS'),
    ('FA_SALE', 1, 'بدهکاری خریدار',                          'FA_DISP_PROCEEDS',      'debit',  '10401', 'FA_PARTY_TAFS'),
    ('FA_SALE', 2, 'حذف استهلاک انباشته',                     'FA_DISP_ACC_DEP',       'debit',  '20102', 'FA_CATEGORY_TAFS'),
    ('FA_SALE', 3, 'حذف کاهش ارزش انباشته',                   'FA_DISP_IMPAIRMENT',    'debit',  '20104', 'FA_CATEGORY_TAFS'),
    ('FA_SALE', 4, 'زیان فروش دارایی',                        'FA_DISP_LOSS',          'debit',  '70702', NULL),
    ('FA_SALE', 5, 'حذف بهای دارایی',                         'FA_DISP_COST',          'credit', '20101', 'FA_CATEGORY_TAFS'),
    ('FA_SALE', 6, 'حذف دارایی در جریان تکمیل',               'FA_DISP_CIP_COST',      'credit', '20103', 'FA_CATEGORY_TAFS'),
    ('FA_SALE', 7, 'سود فروش دارایی',                         'FA_DISP_GAIN',          'credit', '60302', NULL),
    ('FA_SALE', 8, 'مازاد تجدید ارزیابی تحقق‌یافته',          'FA_DISP_REVAL_SURPLUS', 'debit',  '50303', 'FA_CATEGORY_TAFS'),
    ('FA_SALE', 9, 'انتقال به سود انباشته',                   'FA_DISP_REVAL_SURPLUS', 'credit', '50201', NULL),
    ('FA_DISPOSAL', 1, 'بدهکاری بابت اسقاط',                  'FA_DISP_PROCEEDS',      'debit',  '10401', 'FA_PARTY_TAFS'),
    ('FA_DISPOSAL', 2, 'حذف استهلاک انباشته',                 'FA_DISP_ACC_DEP',       'debit',  '20102', 'FA_CATEGORY_TAFS'),
    ('FA_DISPOSAL', 3, 'حذف کاهش ارزش انباشته',               'FA_DISP_IMPAIRMENT',    'debit',  '20104', 'FA_CATEGORY_TAFS'),
    ('FA_DISPOSAL', 4, 'زیان خروج دارایی',                    'FA_DISP_LOSS',          'debit',  '70702', NULL),
    ('FA_DISPOSAL', 5, 'حذف بهای دارایی',                     'FA_DISP_COST',          'credit', '20101', 'FA_CATEGORY_TAFS'),
    ('FA_DISPOSAL', 6, 'حذف دارایی در جریان تکمیل',           'FA_DISP_CIP_COST',      'credit', '20103', 'FA_CATEGORY_TAFS'),
    ('FA_DISPOSAL', 7, 'سود خروج دارایی',                     'FA_DISP_GAIN',          'credit', '60302', NULL),
    ('FA_DISPOSAL', 8, 'مازاد تجدید ارزیابی تحقق‌یافته',      'FA_DISP_REVAL_SURPLUS', 'debit',  '50303', 'FA_CATEGORY_TAFS'),
    ('FA_DISPOSAL', 9, 'انتقال به سود انباشته',               'FA_DISP_REVAL_SURPLUS', 'credit', '50201', NULL)
  ) AS x(doc, seq, title, akey, side, moen, dkey)
  JOIN posting_document_types d ON d.code = x.doc
  JOIN posting_field_definitions af ON af.key = x.akey
  LEFT JOIN posting_field_definitions df ON df.key = x.dkey
 WHERE NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id = d.id AND l.sequence = x.seq);

-- ── ۳) جدول‌های ماژول (بازطراحی) ─────────────────────────────────────────
-- طرح قدیمی (موتور ثبت جداگانه با کد حساب در کد) فقط اگر هنوز هست حذف می‌شود؛ اجرای دوباره به جدول‌های تازه دست نمی‌زند
DO $$
BEGIN
    IF to_regclass('public.fa_depreciation_periods') IS NOT NULL THEN
        DROP TABLE IF EXISTS fa_maintenance, fa_disposals, fa_depreciation_lines, fa_depreciation_periods, fa_assets, fa_categories CASCADE;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS fa_categories (
    id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    code                       VARCHAR(20)  NOT NULL,
    name                       VARCHAR(150) NOT NULL,
    -- تفصیلی گروه (نوع ۶۱): ردیف‌های بهای دارایی/استهلاک انباشته/… با این تفصیلی ثبت می‌شوند
    accounting_detail_id       UUID NOT NULL REFERENCES tafsili_accounts (id),
    default_useful_life_months INT  NOT NULL DEFAULT 60 CHECK (default_useful_life_months > 0),
    default_method             VARCHAR(20) NOT NULL DEFAULT 'straight_line' CHECK (default_method IN ('straight_line', 'declining_balance', 'none')),
    default_declining_rate     NUMERIC(9, 4) NOT NULL DEFAULT 0 CHECK (default_declining_rate >= 0),
    default_salvage_percent    NUMERIC(7, 4) NOT NULL DEFAULT 0 CHECK (default_salvage_percent BETWEEN 0 AND 100),
    is_active                  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

CREATE TABLE IF NOT EXISTS fa_locations (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    parent_id  UUID REFERENCES fa_locations (id),
    code       VARCHAR(20)  NOT NULL,
    name       VARCHAR(150) NOT NULL,
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

-- تحویل‌گیرنده/مسئول: ساختار سبک داخل ماژول؛ در صورت تمایل به تفصیلی اشخاص حسابداری وصل می‌شود (بدون وابستگی به حقوق/فروشگاه)
CREATE TABLE IF NOT EXISTS fa_custodians (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name                 VARCHAR(150) NOT NULL,
    title                VARCHAR(100),
    accounting_detail_id UUID REFERENCES tafsili_accounts (id),
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS fa_assets (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    asset_code               VARCHAR(30)  NOT NULL,          -- شناسه‌ی سیستمی/تجاری
    asset_tag                VARCHAR(40),                    -- پلاک فیزیکی اموال
    title                    VARCHAR(200) NOT NULL,
    description              TEXT,
    category_id              UUID NOT NULL REFERENCES fa_categories (id),
    parent_asset_id          UUID REFERENCES fa_assets (id), -- اجزای دارایی (component)
    acquisition_type         VARCHAR(20) NOT NULL DEFAULT 'purchase'
                             CHECK (acquisition_type IN ('purchase', 'opening', 'owner_contribution', 'free', 'transfer_in', 'cip', 'other')),
    acquisition_date         DATE,
    in_service_date          DATE,                           -- خالی = در جریان تکمیل / هنوز بهره‌برداری نشده
    depreciation_start_date  DATE,
    useful_life_months       INT NOT NULL DEFAULT 60 CHECK (useful_life_months > 0),
    depreciation_method      VARCHAR(20) NOT NULL DEFAULT 'straight_line' CHECK (depreciation_method IN ('straight_line', 'declining_balance', 'none')),
    declining_rate           NUMERIC(9, 4) NOT NULL DEFAULT 0 CHECK (declining_rate >= 0),
    salvage_value            NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (salvage_value >= 0),
    location_id              UUID REFERENCES fa_locations (id),
    custodian_id             UUID REFERENCES fa_custodians (id),
    cost_center_detail_id    UUID REFERENCES tafsili_accounts (id), -- مرکز هزینه‌ی هزینه‌ی استهلاک (تفصیلی نوع ۳۱–۳۳)
    supplier_detail_id       UUID REFERENCES tafsili_accounts (id),
    supplier_invoice_no      VARCHAR(50),
    supplier_invoice_date    DATE,
    serial_no                VARCHAR(100),
    manufacturer             VARCHAR(150),
    model                    VARCHAR(150),
    notes                    TEXT,
    status                   VARCHAR(20) NOT NULL DEFAULT 'draft'
                             CHECK (status IN ('draft', 'cip', 'active', 'fully_depreciated', 'sold', 'disposed', 'inactive')),
    -- مقادیر جاری (تجمیع رویدادهای مالی؛ تاریخچه در fa_asset_events)
    cost                     NUMERIC(20, 2) NOT NULL DEFAULT 0, -- بهای ناخالص دفتری (تحصیل + مخارج + تجدید ارزیابی)
    accumulated_depreciation NUMERIC(20, 2) NOT NULL DEFAULT 0,
    accumulated_impairment   NUMERIC(20, 2) NOT NULL DEFAULT 0,
    revaluation_surplus      NUMERIC(20, 2) NOT NULL DEFAULT 0,
    depreciated_through      DATE,                              -- آخرین روز استهلاک ثبت‌شده
    disposed_at              DATE,
    created_by               UUID,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, asset_code)
);
CREATE UNIQUE INDEX IF NOT EXISTS fa_assets_tag_uq ON fa_assets (tenant_id, asset_tag) WHERE asset_tag IS NOT NULL;
CREATE INDEX IF NOT EXISTS fa_assets_category_idx ON fa_assets (tenant_id, category_id);
CREATE INDEX IF NOT EXISTS fa_assets_status_idx ON fa_assets (tenant_id, status);

-- تاریخچه‌ی رویدادهای مالی (تحصیل، افتتاحیه، مخارج، سرمایه‌ای شدن، استهلاک، تجدید ارزیابی، کاهش ارزش، فروش، اسقاط)
CREATE TABLE IF NOT EXISTS fa_asset_events (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id              UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    asset_id               UUID NOT NULL REFERENCES fa_assets (id),
    event_type             VARCHAR(20) NOT NULL CHECK (event_type IN ('acquisition', 'opening', 'improvement', 'cip_cost', 'capitalization',
                                                                       'depreciation', 'revaluation', 'impairment', 'sale', 'disposal')),
    event_date             DATE NOT NULL,
    cost_delta             NUMERIC(20, 2) NOT NULL DEFAULT 0,
    acc_dep_delta          NUMERIC(20, 2) NOT NULL DEFAULT 0,
    impairment_delta       NUMERIC(20, 2) NOT NULL DEFAULT 0,
    surplus_delta          NUMERIC(20, 2) NOT NULL DEFAULT 0,
    vat_amount             NUMERIC(20, 2) NOT NULL DEFAULT 0,
    proceeds               NUMERIC(20, 2) NOT NULL DEFAULT 0,
    gain_loss              NUMERIC(20, 2) NOT NULL DEFAULT 0, -- مثبت سود، منفی زیان
    book_value_after       NUMERIC(20, 2) NOT NULL DEFAULT 0,
    counterparty_detail_id UUID REFERENCES tafsili_accounts (id),
    reference_no           VARCHAR(50),
    reason                 VARCHAR(300),
    description            TEXT,
    depreciation_run_id    UUID,
    journal_entry_id       UUID,                               -- سند موتور مرکزی (منبع حقیقت وضعیت مالی)
    created_by             UUID,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS fa_asset_events_asset_idx ON fa_asset_events (asset_id, event_date);
CREATE INDEX IF NOT EXISTS fa_asset_events_tenant_idx ON fa_asset_events (tenant_id, event_type, event_date);

CREATE TABLE IF NOT EXISTS fa_depreciation_runs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    run_no           VARCHAR(30) NOT NULL,
    fiscal_year_id   UUID NOT NULL,
    period_from      DATE NOT NULL,
    period_to        DATE NOT NULL CHECK (period_to >= period_from),
    status           VARCHAR(12) NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'cancelled')),
    total_amount     NUMERIC(20, 2) NOT NULL DEFAULT 0,
    asset_count      INT NOT NULL DEFAULT 0,
    journal_entry_id UUID,
    notes            TEXT,
    created_by       UUID,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, run_no)
);

CREATE TABLE IF NOT EXISTS fa_depreciation_lines (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    run_id                UUID NOT NULL REFERENCES fa_depreciation_runs (id),
    asset_id              UUID NOT NULL REFERENCES fa_assets (id),
    period_from           DATE NOT NULL,
    period_to             DATE NOT NULL,
    opening_book_value    NUMERIC(20, 2) NOT NULL,
    amount                NUMERIC(20, 2) NOT NULL CHECK (amount >= 0),
    accumulated_after     NUMERIC(20, 2) NOT NULL,
    closing_book_value    NUMERIC(20, 2) NOT NULL,
    cost_center_detail_id UUID,
    category_detail_id    UUID,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE -- false = اجرای ابطال‌شده
);
-- جلوگیری از استهلاک دوباره: یک ردیف فعال برای هر دارایی و پایان دوره
-- آخرین روز مستهلک‌شده‌ی پیش از این ردیف (برای ابطال اجرا)
ALTER TABLE fa_depreciation_lines ADD COLUMN IF NOT EXISTS prev_depreciated_through DATE;
CREATE UNIQUE INDEX IF NOT EXISTS fa_depreciation_lines_once ON fa_depreciation_lines (asset_id, period_to) WHERE is_active;
CREATE INDEX IF NOT EXISTS fa_depreciation_lines_run_idx ON fa_depreciation_lines (run_id);

CREATE TABLE IF NOT EXISTS fa_transfers (
    id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                  UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    asset_id                   UUID NOT NULL REFERENCES fa_assets (id),
    transfer_date              DATE NOT NULL,
    from_location_id           UUID REFERENCES fa_locations (id),
    to_location_id             UUID REFERENCES fa_locations (id),
    from_custodian_id          UUID REFERENCES fa_custodians (id),
    to_custodian_id            UUID REFERENCES fa_custodians (id),
    from_cost_center_detail_id UUID REFERENCES tafsili_accounts (id),
    to_cost_center_detail_id   UUID REFERENCES tafsili_accounts (id),
    reason                     VARCHAR(300),
    created_by                 UUID,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS fa_transfers_asset_idx ON fa_transfers (asset_id, transfer_date);

CREATE TABLE IF NOT EXISTS fa_physical_counts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    count_no    VARCHAR(30) NOT NULL,
    count_date  DATE NOT NULL,
    location_id UUID REFERENCES fa_locations (id),
    status      VARCHAR(10) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    notes       TEXT,
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, count_no)
);

CREATE TABLE IF NOT EXISTS fa_physical_count_lines (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    count_id             UUID NOT NULL REFERENCES fa_physical_counts (id) ON DELETE CASCADE,
    asset_id             UUID NOT NULL REFERENCES fa_assets (id),
    expected_location_id UUID REFERENCES fa_locations (id),
    result               VARCHAR(10) CHECK (result IN ('found', 'missing', 'moved', 'damaged')),
    found_location_id    UUID REFERENCES fa_locations (id),
    note                 VARCHAR(300),
    UNIQUE (count_id, asset_id)
);

CREATE TABLE IF NOT EXISTS fa_attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    asset_id     UUID NOT NULL REFERENCES fa_assets (id),
    kind         VARCHAR(20) NOT NULL DEFAULT 'other' CHECK (kind IN ('invoice', 'warranty', 'image', 'ownership', 'insurance', 'other')),
    file_key     VARCHAR(300) NOT NULL,
    file_name    VARCHAR(255) NOT NULL,
    content_type VARCHAR(100),
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    uploaded_by  UUID,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS fa_attachments_asset_idx ON fa_attachments (asset_id);

-- ── ۴) مجوزها ───────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
    ('fa:asset:acquire', 'FA', 'asset', 'acquire', 'تحصیل/افتتاحیه/مخارج سرمایه‌ای دارایی'),
    ('fa:transfer:create', 'FA', 'transfer', 'create', 'انتقال دارایی (محل، مسئول، مرکز هزینه)'),
    ('fa:revaluation:manage', 'FA', 'revaluation', 'manage', 'تجدید ارزیابی دارایی'),
    ('fa:impairment:manage', 'FA', 'impairment', 'manage', 'کاهش ارزش دارایی'),
    ('fa:sale:create', 'FA', 'sale', 'create', 'فروش دارایی'),
    ('fa:cost:read', 'FA', 'cost', 'read', 'مشاهده‌ی بها و ارزش دفتری دارایی'),
    ('fa:report:read', 'FA', 'report', 'read', 'گزارش‌های دارایی ثابت'),
    ('fa:location:manage', 'FA', 'location', 'manage', 'محل‌ها و تحویل‌گیرندگان دارایی'),
    ('fa:count:manage', 'FA', 'count', 'manage', 'شمارش فیزیکی اموال')
ON CONFLICT (code) DO NOTHING;

-- نقش‌های سیستمی: مدیر همه؛ حسابدار عملیات مالی و گزارش؛ بیننده فقط خواندن و گزارش
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.module_code = 'FA'
 WHERE r.is_system AND r.name = 'admin'
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN ('fa:asset:read', 'fa:category:read', 'fa:depreciation:read', 'fa:disposal:read',
       'fa:cost:read', 'fa:report:read', 'fa:asset:create', 'fa:asset:update', 'fa:asset:acquire', 'fa:depreciation:run',
       'fa:depreciation:finalize', 'fa:transfer:create', 'fa:revaluation:manage', 'fa:impairment:manage', 'fa:sale:create', 'fa:disposal:create')
 WHERE r.is_system AND r.name = 'accountant'
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN ('fa:asset:read', 'fa:category:read', 'fa:depreciation:read', 'fa:disposal:read',
       'fa:cost:read', 'fa:report:read')
 WHERE r.is_system AND r.name = 'viewer'
ON CONFLICT DO NOTHING;
