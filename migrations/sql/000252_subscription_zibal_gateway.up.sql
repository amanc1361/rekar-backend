ALTER TABLE public.zarinpal_config
    ADD COLUMN zibal_merchant_encrypted TEXT;
ALTER TABLE public.zarinpal_config DROP CONSTRAINT zarinpal_config_provider_check;
ALTER TABLE public.zarinpal_config ADD CONSTRAINT zarinpal_config_provider_check
    CHECK (provider IN ('zarinpal', 'parsian', 'zibal'));
