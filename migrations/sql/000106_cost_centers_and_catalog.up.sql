-- 000106_cost_centers_and_catalog
--
-- ۱. کاتالوگ کدینگ پیش‌فرض:
--    کل ۷۰۸ جذب تولید؛ معین ۷۰۸۰۱ هزینه‌های جذب محصولات و ۷۰۸۰۲ هزینه‌های
--    جذب نیمه‌ساخته (نوع تفصیلی ۳۲ مرکز هزینه‌ی تولیدی)؛ تفصیلی وابسته‌ی
--    ۰۰۰۰۰۰۳ «موجودی کالای امانی» زیر ۱۰۵۰۱ و ۰۰۰۰۰۰۱ «فزونی انبار» زیر ۶۰۲۰۶
-- ۲. تابع ساخت کدینگ هم‌گام‌ساز شد: فقط آنچه کم است اضافه می‌کند؛ این
--    migration آن را برای همه‌ی شرکت‌های موجود اجرا می‌کند
-- ۳. مرکز هزینه از تفصیلی شناور جدا شد: جدول cost_centers با سه نوع
--    (غیرتولیدی ۳۱، تولیدی ۳۲، خدماتی ۳۳) و یک تفصیلی نوع‌دار برای هر مرکز.
--    مراکز هزینه‌ی قدیمی (تفصیلی شناور) و داده‌شان حذف شدند.
-- ۴. شش مرکز هزینه‌ی پیش‌فرض برای هر شرکت
-- ۵. next_tafsili_code: یک الگوریتم کد تفصیلی برای Go و SQL

-- ── ۱. کاتالوگ ─────────────────────────────────────────────────────
INSERT INTO coa_default_accounts (code, parent_code, level, name, atr) VALUES
    ('708',   '7',   1, 'جذب تولید', 2),
    ('70801', '708', 2, 'هزینه های جذب محصولات', NULL),
    ('70802', '708', 2, 'هزینه های جذب نیمه ساخته', NULL);
INSERT INTO coa_default_moen_tafsili_types (moen_code, type_id) VALUES ('70801', 32), ('70802', 32);
INSERT INTO coa_default_tafsilis (type_id, moen_code, code, name) VALUES
    (0, '10501', '0000003', 'موجودی کالای امانی'),
    (0, '60206', '0000001', 'فزونی انبار');

-- ── ۵. کد تفصیلی — تنها منبع الگوریتم (Go هم همین را صدا می‌زند) ─────
-- وابسته (نوع ۰): بزرگ‌ترین کد زیر همان معین + ۱.
-- نوع‌دار: از «نوع × ۱۰۰٬۰۰۰» + ۱؛ NULL یعنی ظرفیت این نوع پر است.
CREATE OR REPLACE FUNCTION next_tafsili_code(p_tenant uuid, p_type smallint, p_moen uuid)
RETURNS varchar LANGUAGE plpgsql AS $$
DECLARE
    n bigint;
    base bigint := p_type::bigint * 100000;
BEGIN
    IF p_type = 0 THEN
        SELECT COALESCE(MAX(code)::bigint, 0) INTO n FROM tafsili_accounts WHERE moen_id = p_moen AND type_id = 0;
        RETURN lpad((n + 1)::text, 7, '0');
    END IF;
    SELECT COALESCE(MAX(code)::bigint, 0) INTO n FROM tafsili_accounts WHERE tenant_id = p_tenant AND type_id = p_type;
    n := GREATEST(n, base);
    IF n + 1 >= base + 100000 THEN
        RETURN NULL;
    END IF;
    RETURN lpad((n + 1)::text, 7, '0');
END;
$$;

-- ── ۳. مرکز هزینه‌ی تازه، جدا از تفصیلی شناور ─────────────────────
DELETE FROM journal_line_dimensions
 WHERE floating_sub_id IN (SELECT s.id FROM floating_subs s JOIN dimension_types d ON d.id = s.dimension_type_id WHERE d.code = 'cost_center');
UPDATE floating_subs SET parent_id = NULL
 WHERE dimension_type_id IN (SELECT id FROM dimension_types WHERE code = 'cost_center');
DELETE FROM floating_subs
 WHERE dimension_type_id IN (SELECT id FROM dimension_types WHERE code = 'cost_center');
DELETE FROM dimension_types WHERE code = 'cost_center';
DROP TABLE cost_center_details;

CREATE TABLE cost_centers (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name                 varchar(200) NOT NULL CHECK (btrim(name) <> ''),
    center_type          varchar(20) NOT NULL CHECK (center_type IN ('non_production', 'production', 'service')),
    -- تفصیلی نوع‌دار مرکز: غیرتولیدی ۳۱، تولیدی ۳۲، خدماتی ۳۳
    accounting_detail_id uuid NOT NULL UNIQUE REFERENCES tafsili_accounts(id),
    description          text NOT NULL DEFAULT '',
    is_active            boolean NOT NULL DEFAULT TRUE,
    created_at           timestamptz NOT NULL DEFAULT NOW(),
    updated_at           timestamptz NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);
CREATE INDEX idx_cost_centers_tenant ON cost_centers (tenant_id, center_type);

CREATE OR REPLACE FUNCTION cost_center_tafsili_type(p_type varchar) RETURNS smallint
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE p_type WHEN 'non_production' THEN 31 WHEN 'production' THEN 32 WHEN 'service' THEN 33 END::smallint
$$;

-- ── ۴. مراکز هزینه‌ی پیش‌فرض (هر شرکت یک بار) ────────────────────
CREATE OR REPLACE FUNCTION seed_default_cost_centers(p_tenant uuid) RETURNS integer
LANGUAGE plpgsql AS $$
DECLARE
    r record;
    v_type smallint;
    v_detail uuid;
    v_count int := 0;
BEGIN
    IF EXISTS (SELECT 1 FROM cost_centers WHERE tenant_id = p_tenant) THEN
        RETURN 0;
    END IF;
    FOR r IN SELECT * FROM (VALUES
        (1, 'مرکز هزینه تولیدی 1', 'production'),
        (2, 'مرکز هزینه تولیدی 2', 'production'),
        (3, 'مرکز هزینه توزیع و فروش', 'non_production'),
        (4, 'مرکز هزینه اداری و تشکیلاتی', 'non_production'),
        (5, 'مرکز تعمیرات و نگهداری', 'service'),
        (6, 'مرکز سایر خدمات', 'service')
    ) AS d(ord, name, center_type) ORDER BY ord LOOP
        v_type := cost_center_tafsili_type(r.center_type);
        INSERT INTO tafsili_accounts (tenant_id, type_id, moen_id, code, name, rsv)
        VALUES (p_tenant, v_type, NULL, next_tafsili_code(p_tenant, v_type, NULL), r.name, FALSE)
        RETURNING id INTO v_detail;
        INSERT INTO cost_centers (tenant_id, name, center_type, accounting_detail_id)
        VALUES (p_tenant, r.name, r.center_type, v_detail);
        v_count := v_count + 1;
    END LOOP;
    RETURN v_count;
END;
$$;

-- ── ۲. ساخت کدینگ: هم‌گام‌ساز (فقط آنچه کم است) ───────────────────
CREATE OR REPLACE FUNCTION seed_default_chart_of_accounts(p_tenant uuid) RETURNS integer
LANGUAGE plpgsql AS $$
DECLARE
    v_count INT := 0;
    n INT;
BEGIN
    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv)
    SELECT p_tenant, NULL, c.code, c.name, c.account_type, c.nature, 0, c.code, FALSE, TRUE, TRUE
      FROM coa_default_accounts c
     WHERE c.level = 0
       AND NOT EXISTS (SELECT 1 FROM ledger_accounts x WHERE x.tenant_id = p_tenant AND x.code = c.code);
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv, atr)
    SELECT p_tenant, g.id, c.code, c.name, g.account_type,
           CASE c.atr WHEN 2 THEN 'debit'::account_nature_enum
                      WHEN 3 THEN 'credit'::account_nature_enum
                      ELSE g.nature END,
           1, g.code || '/' || c.code, FALSE, FALSE, TRUE, c.atr
      FROM coa_default_accounts c
      JOIN ledger_accounts g ON g.tenant_id = p_tenant AND g.code = c.parent_code
     WHERE c.level = 1
       AND NOT EXISTS (SELECT 1 FROM ledger_accounts x WHERE x.tenant_id = p_tenant AND x.code = c.code);
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv)
    SELECT p_tenant, k.id, c.code, c.name, k.account_type, k.nature, 2, k.path || '/' || c.code, TRUE, FALSE, TRUE
      FROM coa_default_accounts c
      JOIN ledger_accounts k ON k.tenant_id = p_tenant AND k.code = c.parent_code
     WHERE c.level = 2
       AND NOT EXISTS (SELECT 1 FROM ledger_accounts x WHERE x.tenant_id = p_tenant AND x.code = c.code);
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO moen_tafsili_types (tenant_id, moen_id, type_id)
    SELECT p_tenant, m.id, c.type_id
      FROM coa_default_moen_tafsili_types c
      JOIN ledger_accounts m ON m.tenant_id = p_tenant AND m.code = c.moen_code
    ON CONFLICT (moen_id, type_id) DO NOTHING;

    INSERT INTO tafsili_accounts (tenant_id, type_id, moen_id, code, name, rsv)
    SELECT p_tenant, c.type_id, m.id, c.code, c.name, TRUE
      FROM coa_default_tafsilis c
      LEFT JOIN ledger_accounts m ON m.tenant_id = p_tenant AND m.code = c.moen_code
     WHERE NOT EXISTS (
        SELECT 1 FROM tafsili_accounts x
         WHERE x.tenant_id = p_tenant AND x.code = c.code
           AND ((c.type_id = 0 AND x.type_id = 0 AND x.moen_id = m.id) OR (c.type_id <> 0 AND x.type_id <> 0)));
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    v_count := v_count + seed_default_cost_centers(p_tenant);
    RETURN v_count;
END;
$$;

-- همه‌ی شرکت‌های موجود: حساب‌ها و تفصیلی‌های تازه‌ی کاتالوگ و مراکز هزینه‌ی پیش‌فرض
SELECT seed_default_chart_of_accounts(id) FROM tenants;
