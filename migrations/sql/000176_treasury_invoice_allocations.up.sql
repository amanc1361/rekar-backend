-- تخصیص قبض های خزانه داری به فاکتورهای فروشگاه.
-- قبض دریافت فقط به فروش و قبض پرداخت فقط به خرید متصل می شود؛ این قاعده در سرویس
-- همراه با کنترل شرکت، طرف حساب، سقف قبض و مانده فاکتور اعمال می شود.
CREATE TABLE treasury_invoice_allocations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    voucher_id          UUID NOT NULL REFERENCES treasury_vouchers(id) ON DELETE RESTRICT,
    sale_invoice_id     UUID REFERENCES sale_invoices(id) ON DELETE RESTRICT,
    purchase_invoice_id UUID REFERENCES purchase_invoices(id) ON DELETE RESTRICT,
    amount              NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT treasury_invoice_allocations_one_invoice CHECK (
        (sale_invoice_id IS NOT NULL AND purchase_invoice_id IS NULL) OR
        (sale_invoice_id IS NULL AND purchase_invoice_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX treasury_invoice_allocations_sale_unique
    ON treasury_invoice_allocations (voucher_id, sale_invoice_id)
    WHERE sale_invoice_id IS NOT NULL;
CREATE UNIQUE INDEX treasury_invoice_allocations_purchase_unique
    ON treasury_invoice_allocations (voucher_id, purchase_invoice_id)
    WHERE purchase_invoice_id IS NOT NULL;
CREATE INDEX treasury_invoice_allocations_sale_lookup
    ON treasury_invoice_allocations (tenant_id, sale_invoice_id);
CREATE INDEX treasury_invoice_allocations_purchase_lookup
    ON treasury_invoice_allocations (tenant_id, purchase_invoice_id);

