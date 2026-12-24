-- Refuse downgrade while the new provider is selected, preserving configuration.
ALTER TABLE public.zarinpal_config DROP CONSTRAINT zarinpal_config_provider_check;
ALTER TABLE public.zarinpal_config ADD CONSTRAINT zarinpal_config_provider_check
    CHECK (provider IN ('zarinpal', 'parsian'));
ALTER TABLE public.zarinpal_config DROP COLUMN zibal_merchant_encrypted;
