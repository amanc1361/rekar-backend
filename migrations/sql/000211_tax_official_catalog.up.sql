-- Versioned local mirror of the official goods/services identifiers. The
-- authority publishes large full snapshots; keeping them globally (not once
-- per tenant) makes product suggestions fast and preserves historical rates.
CREATE TABLE tax_official_catalog_imports (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_file     TEXT NOT NULL,
    source_sha256   VARCHAR(64) NOT NULL UNIQUE,
    source_timestamp TIMESTAMPTZ,
    status          VARCHAR(16) NOT NULL DEFAULT 'running' CHECK (status IN ('running','completed','failed')),
    row_count       BIGINT NOT NULL DEFAULT 0,
    rejected_count  BIGINT NOT NULL DEFAULT 0,
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at    TIMESTAMPTZ
);

-- The authority can occasionally publish a malformed identifier. Never
-- coerce it into a usable tax code and never silently discard it either.
CREATE TABLE tax_official_catalog_rejections (
    import_id       UUID NOT NULL REFERENCES tax_official_catalog_imports(id) ON DELETE CASCADE,
    row_number      BIGINT NOT NULL,
    raw_code        TEXT NOT NULL,
    reason          TEXT NOT NULL,
    raw_record      TEXT[] NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (import_id, row_number)
);

CREATE TABLE tax_official_items (
    code                   VARCHAR(13) NOT NULL CHECK (code ~ '^[0-9]{13}$'),
    run_date               INTEGER NOT NULL CHECK (run_date BETWEEN 13000101 AND 16001230),
    description            TEXT NOT NULL,
    search_text            TEXT NOT NULL,
    vat_rate               NUMERIC(7,4) NOT NULL CHECK (vat_rate >= 0 AND vat_rate <= 100),
    taxable                BOOLEAN NOT NULL,
    taxable_label          VARCHAR(30) NOT NULL,
    expiration_date        INTEGER CHECK (expiration_date BETWEEN 13000101 AND 16001230),
    create_date            INTEGER CHECK (create_date BETWEEN 13000101 AND 16001230),
    last_edit_date         INTEGER CHECK (last_edit_date BETWEEN 13000101 AND 16001230),
    identifier_type        VARCHAR(100) NOT NULL DEFAULT '',
    pricing_description    TEXT NOT NULL DEFAULT '',
    present_in_latest      BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_import_id    UUID NOT NULL REFERENCES tax_official_catalog_imports(id),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (code, run_date)
);

CREATE INDEX tax_official_items_code_idx ON tax_official_items(code);
CREATE INDEX tax_official_items_effective_idx ON tax_official_items(present_in_latest, run_date DESC, expiration_date);
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm') THEN
        CREATE INDEX tax_official_items_search_trgm_idx ON tax_official_items USING gin(search_text gin_trgm_ops);
    END IF;
END $$;

-- Snapshot of the authority's RC_UMGS.ST_V1.16 unit document (1403/05/20).
CREATE TABLE tax_official_units (
    code             VARCHAR(8) PRIMARY KEY CHECK (code ~ '^[0-9]{1,8}$'),
    name             VARCHAR(100) NOT NULL,
    normalized_name  VARCHAR(100) NOT NULL,
    document_version VARCHAR(30) NOT NULL,
    document_date    INTEGER NOT NULL,
    is_active        BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX tax_official_units_normalized_name_idx ON tax_official_units(normalized_name);

INSERT INTO tax_official_units(code,name,normalized_name,document_version,document_date) VALUES
('1611','لنگه','لنگه','RC_UMGS.ST_V1.16',14030520),('1612','عدل','عدل','RC_UMGS.ST_V1.16',14030520),
('1613','جعبه','جعبه','RC_UMGS.ST_V1.16',14030520),('1618','توپ','توپ','RC_UMGS.ST_V1.16',14030520),
('1619','ست','ست','RC_UMGS.ST_V1.16',14030520),('1620','دست','دست','RC_UMGS.ST_V1.16',14030520),
('1624','کارتن','کارتن','RC_UMGS.ST_V1.16',14030520),('1627','عدد','عدد','RC_UMGS.ST_V1.16',14030520),
('1628','بسته','بسته','RC_UMGS.ST_V1.16',14030520),('1629','پاکت','پاکت','RC_UMGS.ST_V1.16',14030520),
('1631','دستگاه','دستگاه','RC_UMGS.ST_V1.16',14030520),('1640','تخته','تخته','RC_UMGS.ST_V1.16',14030520),
('1641','رول','رول','RC_UMGS.ST_V1.16',14030520),('1642','طاقه','طاقه','RC_UMGS.ST_V1.16',14030520),
('1643','جفت','جفت','RC_UMGS.ST_V1.16',14030520),('1645','متر مربع','متر مربع','RC_UMGS.ST_V1.16',14030520),
('1649','پالت','پالت','RC_UMGS.ST_V1.16',14030520),('1661','دوجین','دوجین','RC_UMGS.ST_V1.16',14030520),
('1668','حلقه (رینگ)','حلقه (رینگ)','RC_UMGS.ST_V1.16',14030520),('1673','قراص','قراص','RC_UMGS.ST_V1.16',14030520),
('1694','قراصه (bundle)','قراصه (bundle)','RC_UMGS.ST_V1.16',14030520),('1637','لیتر','لیتر','RC_UMGS.ST_V1.16',14030520),
('1650','ساشه','ساشه','RC_UMGS.ST_V1.16',14030520),('1683','کپسول','کپسول','RC_UMGS.ST_V1.16',14030520),
('1656','بندیل','بندیل','RC_UMGS.ST_V1.16',14030520),('1630','حلقه (رول)','حلقه (رول)','RC_UMGS.ST_V1.16',14030520),
('163','قالب','قالب','RC_UMGS.ST_V1.16',14030520),('1660','شانه','شانه','RC_UMGS.ST_V1.16',14030520),
('1647','متر مکعب','متر مکعب','RC_UMGS.ST_V1.16',14030520),('1689','ثوب','ثوب','RC_UMGS.ST_V1.16',14030520),
('1690','نیم دوجین','نیم دوجین','RC_UMGS.ST_V1.16',14030520),('1635','قرقره','قرقره','RC_UMGS.ST_V1.16',14030520),
('164','کیلوگرم','کیلوگرم','RC_UMGS.ST_V1.16',14030520),('1638','بطری','بطری','RC_UMGS.ST_V1.16',14030520),
('161','برگ','برگ','RC_UMGS.ST_V1.16',14030520),('1625','سطل','سطل','RC_UMGS.ST_V1.16',14030520),
('1654','ورق','ورق','RC_UMGS.ST_V1.16',14030520),('1646','شاخه','شاخه','RC_UMGS.ST_V1.16',14030520),
('1644','قوطی','قوطی','RC_UMGS.ST_V1.16',14030520),('1617','جلد','جلد','RC_UMGS.ST_V1.16',14030520),
('162','تیوب','تیوب','RC_UMGS.ST_V1.16',14030520),('165','متر','متر','RC_UMGS.ST_V1.16',14030520),
('1610','کلاف','کلاف','RC_UMGS.ST_V1.16',14030520),('1615','کیسه','کیسه','RC_UMGS.ST_V1.16',14030520),
('1680','طغرا','طغرا','RC_UMGS.ST_V1.16',14030520),('1639','بشکه','بشکه','RC_UMGS.ST_V1.16',14030520),
('1614','گالن','گالن','RC_UMGS.ST_V1.16',14030520),('1687','فاقد بسته‌بندی','فاقد بسته‌بندی','RC_UMGS.ST_V1.16',14030520),
('1693','کارتن (master case)','کارتن (master case)','RC_UMGS.ST_V1.16',14030520),('166','صفحه','صفحه','RC_UMGS.ST_V1.16',14030520),
('1666','مخزن','مخزن','RC_UMGS.ST_V1.16',14030520),('1626','تانکر','تانکر','RC_UMGS.ST_V1.16',14030520),
('1648','دبه','دبه','RC_UMGS.ST_V1.16',14030520),('1684','سبد','سبد','RC_UMGS.ST_V1.16',14030520),
('169','تن','تن','RC_UMGS.ST_V1.16',14030520),('1651','بانکه','بانکه','RC_UMGS.ST_V1.16',14030520),
('1633','سیلندر','سیلندر','RC_UMGS.ST_V1.16',14030520),('1679','فوت مربع','فوت مربع','RC_UMGS.ST_V1.16',14030520),
('168','حلب','حلب','RC_UMGS.ST_V1.16',14030520),('1665','شیت','شیت','RC_UMGS.ST_V1.16',14030520),
('1659','چلیک','چلیک','RC_UMGS.ST_V1.16',14030520),('1636','جام','جام','RC_UMGS.ST_V1.16',14030520),
('1622','گرم','گرم','RC_UMGS.ST_V1.16',14030520),('1616','نخ','نخ','RC_UMGS.ST_V1.16',14030520),
('1652','شعله','شعله','RC_UMGS.ST_V1.16',14030520),('1678','قیراط','قیراط','RC_UMGS.ST_V1.16',14030520),
('16100','میلی‌لیتر','میلی‌لیتر','RC_UMGS.ST_V1.16',14030520),('16101','میلی‌متر','میلی‌متر','RC_UMGS.ST_V1.16',14030520),
('16102','میلی‌گرم','میلی‌گرم','RC_UMGS.ST_V1.16',14030520),('16103','ساعت','ساعت','RC_UMGS.ST_V1.16',14030520),
('16104','روز','روز','RC_UMGS.ST_V1.16',14030520),('16105','تن کیلومتر','تن کیلومتر','RC_UMGS.ST_V1.16',14030520),
('1669','کیلووات ساعت','کیلووات ساعت','RC_UMGS.ST_V1.16',14030520),('1676','نفر','نفر','RC_UMGS.ST_V1.16',14030520),
('16110','ثانیه','ثانیه','RC_UMGS.ST_V1.16',14030520),('16111','دقیقه','دقیقه','RC_UMGS.ST_V1.16',14030520),
('16112','ماه','ماه','RC_UMGS.ST_V1.16',14030520),('16113','سال','سال','RC_UMGS.ST_V1.16',14030520),
('16114','قطعه','قطعه','RC_UMGS.ST_V1.16',14030520),('16115','سانتی‌متر','سانتی‌متر','RC_UMGS.ST_V1.16',14030520),
('16116','سانتی‌متر مربع','سانتی‌متر مربع','RC_UMGS.ST_V1.16',14030520),('1632','فروند','فروند','RC_UMGS.ST_V1.16',14030520),
('1653','واحد','واحد','RC_UMGS.ST_V1.16',14030520),('16108','لیوان','لیوان','RC_UMGS.ST_V1.16',14030520),
('16117','نوبت','نوبت','RC_UMGS.ST_V1.16',14030520),('16118','مگاوات ساعت','مگاوات ساعت','RC_UMGS.ST_V1.16',14030520),
('16119','گیگابایت بر ثانیه','گیگابایت بر ثانیه','RC_UMGS.ST_V1.16',14030520),('1681','ویال','ویال','RC_UMGS.ST_V1.16',14030520),
('1667','حلقه (دیسک)','حلقه (دیسک)','RC_UMGS.ST_V1.16',14030520),('16120','نسخه (جلد)','نسخه (جلد)','RC_UMGS.ST_V1.16',14030520),
('16121','نفر-ساعت','نفر-ساعت','RC_UMGS.ST_V1.16',14030520),('16122','کیلومتر','کیلومتر','RC_UMGS.ST_V1.16',14030520),
('16125','آمپر','آمپر','RC_UMGS.ST_V1.16',14030520),('16126','میلی‌آمپر','میلی‌آمپر','RC_UMGS.ST_V1.16',14030520),
('16127','مثقال','مثقال','RC_UMGS.ST_V1.16',14030520),('16128','سیر','سیر','RC_UMGS.ST_V1.16',14030520),
('16129','دفعه (time)','دفعه (time)','RC_UMGS.ST_V1.16',14030520),('16130','مگا یونیت','مگا یونیت','RC_UMGS.ST_V1.16',14030520),
('16131','کادر','کادر','RC_UMGS.ST_V1.16',14030520),('16132','پرس','پرس','RC_UMGS.ST_V1.16',14030520);

ALTER TABLE tax_item_codes
    ADD COLUMN official_description TEXT,
    ADD COLUMN official_vat_rate NUMERIC(7,4),
    ADD COLUMN official_run_date INTEGER,
    ADD COLUMN verified_at TIMESTAMPTZ,
    ADD COLUMN verification_source VARCHAR(20);
