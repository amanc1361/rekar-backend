-- Explicit cash movements only. POS sale receipts/refunds already belong to their
-- register records and must not be counted a second time here.
CREATE TABLE treasury_shift_cash (
    voucher_id UUID PRIMARY KEY REFERENCES treasury_vouchers(id),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    shift_id UUID NOT NULL REFERENCES register_shifts(id),
    cash_account_id UUID NOT NULL REFERENCES cash_accounts(id),
    cash_amount NUMERIC(20,2) NOT NULL CHECK (cash_amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX treasury_shift_cash_shift_idx ON treasury_shift_cash (tenant_id, shift_id);
