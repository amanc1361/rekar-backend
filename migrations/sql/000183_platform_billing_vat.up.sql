CREATE TABLE platform_billing_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    vat_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    vat_rate_percent NUMERIC(5,2) NOT NULL DEFAULT 10 CHECK (vat_rate_percent >= 0 AND vat_rate_percent <= 100),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO platform_billing_settings (id, vat_enabled, vat_rate_percent)
VALUES (1, TRUE, 10)
ON CONFLICT (id) DO NOTHING;
