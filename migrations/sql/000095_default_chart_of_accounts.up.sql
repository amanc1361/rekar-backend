-- 000095_default_chart_of_accounts
-- کدینگ استاندارد حساب‌ها + ساخت خودکار هنگام ایجاد شرکت.
--
-- مسئله‌ای که حل می‌کند: تا امروز شرکت تازه‌ساخته هیچ سرفصلی نداشت و
-- مشتری باید ۱۵ حساب را در چهار صفحه‌ی تنظیمات دستی انتخاب می‌کرد تا
-- انبار و فروش به حسابداری وصل شوند. برای کسی که حسابدار حرفه‌ای
-- نیست، سیستم عملاً از روز اول کار نمی‌کرد و علتش هم معلوم نبود.
--
-- کدها از موتورهای سندزنی خود ریکار استخراج شده‌اند (fixedassets،
-- payroll، manufacturing، sales) و با همان‌ها هماهنگ‌اند — پس نگاشت
-- خودکار بدون تغییر آن موتورها کار می‌کند.
--
-- ساختار سه‌سطحی: گروه (۱ رقم) ← کل (۲ رقم) ← معین (۴ رقم).
-- فقط معین‌ها is_postable هستند؛ سند روی گروه و کل زده نمی‌شود.

CREATE OR REPLACE FUNCTION seed_default_chart_of_accounts(p_tenant UUID)
RETURNS INT AS $$
DECLARE
    v_count INT := 0;
    v_group UUID;
    v_total UUID;
    r RECORD;
BEGIN
    -- اگر شرکت از قبل سرفصل دارد، دست نمی‌زنیم: یعنی یا قبلاً seed شده
    -- یا کاربر حرفه‌ای کدینگ خودش را ساخته.
    IF EXISTS (SELECT 1 FROM ledger_accounts WHERE tenant_id = p_tenant) THEN
        RETURN 0;
    END IF;

    -- ── سطح ۱: گروه‌ها ────────────────────────────────────────────
    FOR r IN
        SELECT * FROM (VALUES
            ('1', 'دارایی‌ها',            'asset'::account_type_enum,     'debit'::account_nature_enum),
            ('2', 'بدهی‌ها',              'liability'::account_type_enum, 'credit'::account_nature_enum),
            ('3', 'حقوق صاحبان سهام',     'equity'::account_type_enum,    'credit'::account_nature_enum),
            ('4', 'درآمدها',              'revenue'::account_type_enum,   'credit'::account_nature_enum),
            ('5', 'هزینه‌ها',              'expense'::account_type_enum,   'debit'::account_nature_enum)
        ) AS t(code, name, atype, nature)
    LOOP
        INSERT INTO ledger_accounts
            (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system)
        VALUES (p_tenant, NULL, r.code, r.name, r.atype, r.nature, 0, r.code, FALSE, TRUE);
        v_count := v_count + 1;
    END LOOP;

    -- ── سطح ۲: کل ─────────────────────────────────────────────────
    FOR r IN
        SELECT * FROM (VALUES
            ('10', '1', 'دارایی‌های جاری',          'asset'::account_type_enum,     'debit'::account_nature_enum),
            ('15', '1', 'دارایی‌های ثابت',          'asset'::account_type_enum,     'debit'::account_nature_enum),
            ('16', '1', 'استهلاک انباشته',          'contra_asset'::account_type_enum, 'credit'::account_nature_enum),
            ('20', '2', 'بدهی‌های جاری',            'liability'::account_type_enum, 'credit'::account_nature_enum),
            ('25', '2', 'بدهی‌های بلندمدت',         'liability'::account_type_enum, 'credit'::account_nature_enum),
            ('30', '3', 'سرمایه و اندوخته',         'equity'::account_type_enum,    'credit'::account_nature_enum),
            ('40', '4', 'درآمدهای عملیاتی',         'revenue'::account_type_enum,   'credit'::account_nature_enum),
            ('41', '4', 'درآمدهای غیرعملیاتی',      'revenue'::account_type_enum,   'credit'::account_nature_enum),
            ('50', '5', 'بهای تمام‌شده',             'expense'::account_type_enum,   'debit'::account_nature_enum),
            ('51', '5', 'هزینه‌های پرسنلی',          'expense'::account_type_enum,   'debit'::account_nature_enum),
            ('52', '5', 'هزینه‌های اداری و فروش',    'expense'::account_type_enum,   'debit'::account_nature_enum)
        ) AS t(code, parent, name, atype, nature)
    LOOP
        SELECT id INTO v_group FROM ledger_accounts
         WHERE tenant_id = p_tenant AND code = r.parent;
        INSERT INTO ledger_accounts
            (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system)
        VALUES (p_tenant, v_group, r.code, r.name, r.atype, r.nature, 1, r.parent || '/' || r.code, FALSE, TRUE);
        v_count := v_count + 1;
    END LOOP;

    -- ── سطح ۳: معین (قابل ثبت سند) ────────────────────────────────
    -- required_dimensions: تفصیلی اجباری هنگام ثبت سند. مثلاً بدهکاران
    -- تجاری بدون مشخص‌کردن مشتری بی‌معناست.
    FOR r IN
        SELECT * FROM (VALUES
            -- دارایی‌های جاری
            ('1011', '10', 'صندوق ریالی',                  'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1012', '10', 'تنخواه‌گردان',                  'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1013', '10', 'بانک — حساب جاری ریالی',       'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1014', '10', 'بانک — سپرده کوتاه‌مدت',        'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1021', '10', 'بدهکاران تجاری (مشتریان)',     'asset'::account_type_enum, 'debit'::account_nature_enum, '["customer"]'::jsonb),
            ('1022', '10', 'اسناد دریافتنی (چک‌های دریافتی)', 'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1023', '10', 'سایر حساب‌های دریافتنی',        'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1024', '10', 'جاری کارکنان',                 'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1027', '10', 'پیش‌پرداخت خرید',               'asset'::account_type_enum, 'debit'::account_nature_enum, '["supplier"]'::jsonb),
            ('1028', '10', 'پیش‌پرداخت هزینه',              'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1029', '10', 'مالیات ارزش افزوده خرید',      'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1031', '10', 'موجودی کالای آماده فروش',      'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1032', '10', 'موجودی مواد اولیه',            'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1033', '10', 'موجودی کالای در جریان ساخت',   'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1034', '10', 'موجودی کالای ساخته‌شده',        'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1035', '10', 'سربار جذب‌شده',                 'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1036', '10', 'دستمزد مستقیم',                'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1037', '10', 'موجودی ضایعات',                'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            -- دارایی‌های ثابت
            ('1511', '15', 'زمین',                         'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1512', '15', 'ساختمان',                      'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1513', '15', 'ماشین‌آلات و تجهیزات',          'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1514', '15', 'وسایل نقلیه',                  'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1515', '15', 'اثاثه و منصوبات',              'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1516', '15', 'تجهیزات کامپیوتری',            'asset'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('1611', '16', 'استهلاک انباشته ساختمان',      'contra_asset'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('1612', '16', 'استهلاک انباشته ماشین‌آلات',    'contra_asset'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('1613', '16', 'استهلاک انباشته وسایل نقلیه',  'contra_asset'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('1614', '16', 'استهلاک انباشته اثاثه',        'contra_asset'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            -- بدهی‌های جاری
            ('2011', '20', 'بستانکاران تجاری (تأمین‌کنندگان)', 'liability'::account_type_enum, 'credit'::account_nature_enum, '["supplier"]'::jsonb),
            ('2012', '20', 'اسناد پرداختنی (چک‌های پرداختی)',  'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2013', '20', 'سایر حساب‌های پرداختنی',         'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2015', '20', 'هزینه‌های پرداختنی',             'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2016', '20', 'پیش‌دریافت فروش',               'liability'::account_type_enum, 'credit'::account_nature_enum, '["customer"]'::jsonb),
            ('2021', '20', 'مالیات بر ارزش افزوده فروش',   'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2023', '20', 'مالیات حقوق و دستمزد',         'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2025', '20', 'بیمه تأمین اجتماعی پرداختنی',  'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2031', '20', 'حقوق پرسنل پرداختنی',          'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('2511', '25', 'تسهیلات بلندمدت بانکی',        'liability'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            -- سرمایه
            ('3011', '30', 'سرمایه',                       'equity'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('3021', '30', 'اندوخته قانونی',               'equity'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('3031', '30', 'سود و زیان انباشته',           'equity'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('3032', '30', 'سود و زیان جاری',              'equity'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            -- درآمد
            ('4011', '40', 'فروش کالا',                    'revenue'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('4021', '40', 'درآمد خدمات',                  'revenue'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('4031', '40', 'برگشت از فروش',                'contra_revenue'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('4032', '40', 'تخفیفات فروش',                 'contra_revenue'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('4121', '41', 'درآمد فروش دارایی ثابت',       'revenue'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('4122', '41', 'درآمد سود بانکی',              'revenue'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            ('4125', '41', 'سایر درآمدهای متفرقه',         'revenue'::account_type_enum, 'credit'::account_nature_enum, '[]'::jsonb),
            -- بهای تمام‌شده
            ('5011', '50', 'بهای تمام‌شده کالای فروش‌رفته',  'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5012', '50', 'کسری و ضایعات انبار',          'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5021', '50', 'سربار ساخت',                   'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            -- هزینه‌های پرسنلی
            ('5111', '51', 'حقوق پایه',                    'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5112', '51', 'اضافه‌کاری و مزایا',            'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5113', '51', 'عیدی و سنوات',                 'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5115', '51', 'حق بیمه سهم کارفرما',          'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            -- اداری و فروش
            ('5121', '52', 'اجاره',                        'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5122', '52', 'آب، برق، گاز و تلفن',          'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5123', '52', 'ملزومات اداری',                'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5124', '52', 'هزینه حمل و نقل',              'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5125', '52', 'تبلیغات و بازاریابی',          'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5131', '52', 'تعمیرات ساختمان',              'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5132', '52', 'تعمیرات ماشین‌آلات',            'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5133', '52', 'تعمیرات وسایل نقلیه',          'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5134', '52', 'تعمیرات تجهیزات کامپیوتری',    'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5141', '52', 'هزینه استهلاک',                'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5165', '52', 'کارمزد بانکی',                 'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5171', '52', 'هزینه مالیات و عوارض',         'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5232', '52', 'کمیسیون فروش',                 'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb),
            ('5299', '52', 'سایر هزینه‌های متفرقه',         'expense'::account_type_enum, 'debit'::account_nature_enum, '[]'::jsonb)
        ) AS t(code, parent, name, atype, nature, dims)
    LOOP
        SELECT id INTO v_total FROM ledger_accounts
         WHERE tenant_id = p_tenant AND code = r.parent;
        INSERT INTO ledger_accounts
            (tenant_id, parent_id, code, name, account_type, nature, level, path,
             is_postable, is_system, required_dimensions)
        VALUES (p_tenant, v_total, r.code, r.name, r.atype, r.nature, 2,
                (SELECT path FROM ledger_accounts WHERE tenant_id = p_tenant AND code = r.parent) || '/' || r.code,
                TRUE, TRUE, r.dims);
        v_count := v_count + 1;
    END LOOP;

    RETURN v_count;
END;
$$ LANGUAGE plpgsql;

COMMENT ON FUNCTION seed_default_chart_of_accounts(UUID) IS
    'ساخت کدینگ استاندارد سه‌سطحی برای یک شرکت. اگر شرکت سرفصل دارد، کاری نمی‌کند و 0 برمی‌گرداند.';

-- ── نگاشت خودکار ماژول‌ها به کدینگ ────────────────────────────────
-- اینجاست که مشکل واقعی حل می‌شود: بدون این، مشتری باید ۱۵ حساب را
-- در چهار صفحه‌ی تنظیمات دستی انتخاب کند.

CREATE OR REPLACE FUNCTION wire_module_accounts(p_tenant UUID)
RETURNS VOID AS $$
DECLARE
    acc JSONB;
BEGIN
    -- نقشه‌ی کد → شناسه، یک‌بار خوانده می‌شود
    SELECT jsonb_object_agg(code, id) INTO acc
      FROM ledger_accounts WHERE tenant_id = p_tenant AND is_postable;
    IF acc IS NULL THEN
        RETURN;  -- سرفصلی نیست (کاربر حرفه‌ای هنوز نساخته)
    END IF;

    -- انبار
    INSERT INTO inventory_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE inventory_settings SET
        default_inventory_account_id        = COALESCE(default_inventory_account_id,        (acc->>'1031')::uuid),
        default_cogs_account_id             = COALESCE(default_cogs_account_id,             (acc->>'5011')::uuid),
        default_revenue_account_id          = COALESCE(default_revenue_account_id,          (acc->>'4011')::uuid),
        default_purchase_payable_account_id = COALESCE(default_purchase_payable_account_id, (acc->>'2011')::uuid),
        default_sales_receivable_account_id = COALESCE(default_sales_receivable_account_id, (acc->>'1021')::uuid),
        default_cash_account_id             = COALESCE(default_cash_account_id,             (acc->>'1011')::uuid),
        default_inventory_gain_account_id   = COALESCE(default_inventory_gain_account_id,   (acc->>'4125')::uuid),
        default_inventory_loss_account_id   = COALESCE(default_inventory_loss_account_id,   (acc->>'5012')::uuid)
    WHERE tenant_id = p_tenant;

    -- فروش
    INSERT INTO sales_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE sales_settings SET
        default_receivable_account_id  = COALESCE(default_receivable_account_id,  (acc->>'1021')::uuid),
        default_revenue_account_id     = COALESCE(default_revenue_account_id,     (acc->>'4011')::uuid),
        default_tax_payable_account_id = COALESCE(default_tax_payable_account_id, (acc->>'2021')::uuid),
        default_discount_account_id    = COALESCE(default_discount_account_id,    (acc->>'4032')::uuid),
        default_cash_account_id        = COALESCE(default_cash_account_id,        (acc->>'1011')::uuid)
    WHERE tenant_id = p_tenant;

    -- تولید
    INSERT INTO manufacturing_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE manufacturing_settings SET
        overhead_account_id = COALESCE(overhead_account_id, (acc->>'5021')::uuid),
        labor_account_id    = COALESCE(labor_account_id,    (acc->>'1036')::uuid)
    WHERE tenant_id = p_tenant;
END;
$$ LANGUAGE plpgsql;

-- ── راه‌اندازی خودکار شرکت تازه ───────────────────────────────────
-- COALESCE در بالا یعنی اگر کاربر حسابی را دستی تغییر داده، دست‌نخورده
-- می‌ماند. پس اجرای دوباره‌ی این تابع بی‌خطر است.

CREATE OR REPLACE FUNCTION setup_new_tenant_accounting()
RETURNS TRIGGER AS $$
BEGIN
    PERFORM seed_default_chart_of_accounts(NEW.id);
    PERFORM wire_module_accounts(NEW.id);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_setup_tenant_accounting ON tenants;
CREATE TRIGGER trg_setup_tenant_accounting
    AFTER INSERT ON tenants
    FOR EACH ROW EXECUTE FUNCTION setup_new_tenant_accounting();

-- ── شرکت‌های موجود ────────────────────────────────────────────────
-- فقط آن‌هایی که هیچ سرفصلی ندارند. شرکتی که کدینگ خودش را ساخته
-- دست‌نخورده می‌ماند، ولی نگاشت ماژول برایش اجرا نمی‌شود چون کدهایش
-- را نمی‌شناسیم.
DO $$
DECLARE t RECORD;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM seed_default_chart_of_accounts(t.id);
        PERFORM wire_module_accounts(t.id);
    END LOOP;
END $$;
