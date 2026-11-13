ALTER TABLE tax_submissions
    ADD COLUMN send_rule VARCHAR(20) NOT NULL DEFAULT 'ordinary'
        CHECK (send_rule IN ('ordinary', 'article9')),
    ADD COLUMN registered_at TIMESTAMPTZ,
    ADD COLUMN article9_confirmed_by UUID REFERENCES users(id),
    ADD COLUMN article9_confirmed_at TIMESTAMPTZ;

CREATE INDEX idx_tax_submissions_send_rule
    ON tax_submissions (tenant_id, send_rule, source_date);
