-- رکورد پیگیری پایدار عملیات مالی رابط فروشگاهی. این جدول پیش نویس سند مالی نیست
-- و هیچ اثر حسابداری یا انباری ندارد؛ فقط ورودی تغییرناپذیر درخواست را تا تعیین نتیجه نگه می دارد.
CREATE TABLE retail_financial_drafts (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    operation         VARCHAR(20) NOT NULL CHECK (operation IN ('purchase', 'receipt', 'payment')),
    client_request_id UUID NOT NULL,
    payload           JSONB NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    summary           TEXT NOT NULL,
    status            VARCHAR(12) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed')),
    success_href      TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT retail_financial_drafts_scope_unique UNIQUE (tenant_id, user_id, operation),
    CONSTRAINT retail_financial_drafts_request_unique UNIQUE (tenant_id, client_request_id),
    CONSTRAINT retail_financial_drafts_completion CHECK (
        (status = 'pending' AND success_href IS NULL) OR
        (status = 'completed' AND success_href IS NOT NULL)
    )
);

CREATE INDEX retail_financial_drafts_updated_idx ON retail_financial_drafts (updated_at);

