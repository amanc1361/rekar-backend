-- 000120_persian_collation
--
-- مرتب‌سازی الفبایی فارسی درست (پ بعد از ب، چ بعد از ج، ژ بعد از ز، گ بعد از ک)
-- برای ستون‌های متنی خواناِ همه‌ی جدول‌ها. collation روی خود ستون است، پس هر
-- ORDER BY روی آن‌ها — امروز و آینده — بدون تغییر کد درست مرتب می‌شود.
-- کدها (code) عمداً دست نمی‌خورند.
--
-- collation «persian»: ICU با locale فارسی ایران؛ اگر Postgres بدون ICU باشد، کپی
-- «C» (ترتیب همان قبلی) تا migration و ارجاع‌ها نشکنند — NOTICE گزارش می‌دهد.

DO $$
DECLARE
    has_icu BOOLEAN;
    rv      RECORD; -- view وابسته
    rc      RECORD; -- ستون
    defs    TEXT[] := '{}';
    d       TEXT;
    typ     TEXT;
    n       INT := 0;
BEGIN
    SELECT EXISTS (SELECT 1 FROM pg_collation WHERE collprovider = 'i') INTO has_icu;
    IF NOT EXISTS (SELECT 1 FROM pg_collation WHERE collname = 'persian') THEN
        IF has_icu THEN
            EXECUTE 'CREATE COLLATION persian (provider = icu, locale = ''fa-IR'')';
        ELSE
            EXECUTE 'CREATE COLLATION persian FROM "C"';
            RAISE NOTICE 'Postgres بدون ICU است؛ مرتب‌سازی فارسی تا فعال شدن ICU همان ترتیب قبلی می‌ماند';
        END IF;
    END IF;

    CREATE TEMP TABLE _cols ON COMMIT DROP AS
    SELECT c.table_name, c.column_name, c.data_type, c.character_maximum_length, c.is_nullable
      FROM information_schema.columns c
      JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
     WHERE c.table_schema = 'public' AND c.data_type IN ('text', 'character varying')
       AND c.column_name IN ('name', 'title', 'full_name', 'legal_name', 'label', 'display_name', 'first_name', 'last_name', 'value')
       AND COALESCE(c.collation_name, '') <> 'persian';

    -- viewهای وابسته: تعریف ذخیره، حذف، و پس از تغییر ستون‌ها دوباره ساخت
    FOR rv IN
        SELECT DISTINCT vc.oid, vc.relname
          FROM pg_depend dp JOIN pg_rewrite rw ON rw.oid = dp.objid JOIN pg_class vc ON vc.oid = rw.ev_class
          JOIN pg_class tc ON tc.oid = dp.refobjid
          JOIN pg_attribute a ON a.attrelid = dp.refobjid AND a.attnum = dp.refobjsubid
          JOIN _cols k ON k.table_name = tc.relname AND k.column_name = a.attname
         WHERE dp.classid = 'pg_rewrite'::regclass AND vc.relkind = 'v' AND tc.oid <> vc.oid
    LOOP
        defs := defs || format('CREATE VIEW %I AS %s', rv.relname, pg_get_viewdef(rv.oid, true));
        EXECUTE format('DROP VIEW %I', rv.relname);
    END LOOP;

    FOR rc IN SELECT * FROM _cols ORDER BY table_name, column_name LOOP
        typ := CASE WHEN rc.data_type = 'text' THEN 'text'
                    WHEN rc.character_maximum_length IS NULL THEN 'varchar'
                    ELSE format('varchar(%s)', rc.character_maximum_length) END;
        EXECUTE format('ALTER TABLE %I ALTER COLUMN %I TYPE %s COLLATE persian', rc.table_name, rc.column_name, typ);
        n := n + 1;
    END LOOP;

    FOREACH d IN ARRAY defs LOOP
        EXECUTE d;
    END LOOP;
    RAISE NOTICE 'collation فارسی روی % ستون؛ % view دوباره ساخته شد', n, cardinality(defs);
END $$;
