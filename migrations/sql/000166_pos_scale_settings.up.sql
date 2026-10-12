-- 000166_pos_scale_settings
-- بارکد ترازو (کالای وزنی) برای هر شرکت: پیشوند(ها)، طول کد کالا (PLU = کد کالا در ریکار)، نوع و طول مقدار (وزن گرم یا مبلغ)
CREATE TABLE IF NOT EXISTS pos_scale_settings (
    tenant_id    UUID PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    prefixes     VARCHAR(60) NOT NULL DEFAULT '21,22,23,24,25,26,27,28,29',
    code_length  SMALLINT NOT NULL DEFAULT 5 CHECK (code_length BETWEEN 3 AND 7),
    value_kind   VARCHAR(10) NOT NULL DEFAULT 'weight' CHECK (value_kind IN ('weight', 'price')),
    value_length SMALLINT NOT NULL DEFAULT 5 CHECK (value_length BETWEEN 4 AND 6),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
