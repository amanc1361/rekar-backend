-- The first normalized word usually identifies the product family.
CREATE INDEX tax_official_items_name_word_idx
    ON tax_official_items ((split_part(search_text, ' ', 1)))
    WHERE present_in_latest;

-- Extract sizes once at import (and for existing rows during migration).
-- Zero-width boundaries allow adjacent sizes to share punctuation.
CREATE FUNCTION tax_catalog_volume_ml(description text) RETURNS numeric[]
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT ARRAY(
        SELECT DISTINCT
            CASE m[1] WHEN 'یک' THEN 1 ELSE replace(m[1], '٫', '.')::numeric END
            * CASE WHEN m[2] IN ('l','lit','liter','liters','litre','litres','لیتر','لیتری') THEN 1000 ELSE 1 END
        FROM regexp_matches(
            lower(translate(description, '۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩', '01234567890123456789')),
            '(?<![[:alnum:].٫])([0-9]{1,20}(?:[.٫][0-9]{1,12})?|یک)[[:space:]‌]*(لیتری|لیتر|liters?|litres?|lit|l|میلی[ ‌]*لیتر(?:ی)?|سی[ ‌]*سی|ml|cc)(?![[:alnum:]])',
            'g'
        ) AS m
    )
$$;
ALTER TABLE tax_official_items ADD COLUMN volumes_ml numeric[]
    GENERATED ALWAYS AS (tax_catalog_volume_ml(description)) STORED;
CREATE INDEX tax_official_items_volumes_idx ON tax_official_items USING gin(volumes_ml)
    WHERE present_in_latest AND volumes_ml <> '{}';
