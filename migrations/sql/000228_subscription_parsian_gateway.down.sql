ALTER TABLE public.zarinpal_config
    DROP CONSTRAINT IF EXISTS zarinpal_config_provider_check,
    DROP COLUMN IF EXISTS parsian_pin_encrypted,
    DROP COLUMN IF EXISTS provider;
