ALTER TABLE public.zarinpal_config
    ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT 'zarinpal',
    ADD COLUMN IF NOT EXISTS parsian_pin_encrypted TEXT;

ALTER TABLE public.zarinpal_config
    ADD CONSTRAINT zarinpal_config_provider_check
    CHECK (provider IN ('zarinpal', 'parsian'));
