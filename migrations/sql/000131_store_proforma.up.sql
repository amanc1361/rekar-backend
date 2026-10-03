-- 000131_store_proforma
--
-- پیش‌فاکتور (فروشگاه): سند پیشنهاد تجاری بدون هیچ اثر حسابداری، انباری یا مالیاتی.
-- نه قالب سند، نه نوع سند انبار، نه نوع مدرک مالیاتی. انقضا محاسباتی است (valid_until < امروز).
-- تبدیل: فاکتور فروش تازه با روند عادی فروش ثبت می‌شود و source_proforma_id (یکتا) را نگه می‌دارد؛
-- هر پیش‌فاکتور حداکثر یک فاکتور فروش مستقیم.

CREATE TABLE proforma_invoices (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    invoice_number       BIGINT NOT NULL,     -- شماره‌ی پیش‌فاکتور
    invoice_date         DATE NOT NULL,       -- تاریخ پیش‌فاکتور
    valid_until          DATE NOT NULL,       -- اعتبار پیشنهاد
    party_id             UUID NOT NULL REFERENCES parties(id),
    settlement_type      VARCHAR(10) NOT NULL,
    default_warehouse_id UUID REFERENCES warehouses(id),
    vat_enabled          BOOLEAN NOT NULL DEFAULT FALSE,
    description          TEXT,
    gross_total          NUMERIC(20, 2) NOT NULL DEFAULT 0,
    line_discount_total  NUMERIC(20, 2) NOT NULL DEFAULT 0,
    lines_net_total      NUMERIC(20, 2) NOT NULL DEFAULT 0,
    additions_total      NUMERIC(20, 2) NOT NULL DEFAULT 0,
    deductions_total     NUMERIC(20, 2) NOT NULL DEFAULT 0,
    vat_total            NUMERIC(20, 2) NOT NULL DEFAULT 0,
    final_amount         NUMERIC(20, 2) NOT NULL DEFAULT 0,
    line_count           INT NOT NULL DEFAULT 0,
    attachment_key       TEXT,
    attachment_name      VARCHAR(255),
    attachment_type      VARCHAR(100),
    attachment_size      INT,
    client_request_id    UUID,
    created_by           UUID,
    updated_by           UUID,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT proforma_invoices_number_unique UNIQUE (tenant_id, invoice_number),
    CONSTRAINT proforma_invoices_request_unique UNIQUE (tenant_id, client_request_id),
    CONSTRAINT proforma_invoices_settlement CHECK (settlement_type IN ('cash', 'credit', 'mixed')),
    CONSTRAINT proforma_invoices_valid_until CHECK (valid_until >= invoice_date),
    CONSTRAINT proforma_invoices_final_non_negative CHECK (final_amount >= 0)
);
CREATE INDEX idx_proforma_tenant_date ON proforma_invoices (tenant_id, invoice_date DESC);
CREATE INDEX idx_proforma_party ON proforma_invoices (tenant_id, party_id);
CREATE INDEX idx_proforma_valid_until ON proforma_invoices (tenant_id, valid_until);

CREATE TABLE proforma_invoice_lines (LIKE sale_invoice_lines INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
ALTER TABLE proforma_invoice_lines
    ADD PRIMARY KEY (id),
    ADD CONSTRAINT proforma_lines_invoice_fk FOREIGN KEY (invoice_id) REFERENCES proforma_invoices(id) ON DELETE CASCADE,
    ADD CONSTRAINT proforma_lines_variant_fk FOREIGN KEY (variant_id) REFERENCES product_variants(id),
    ADD CONSTRAINT proforma_lines_warehouse_fk FOREIGN KEY (warehouse_id) REFERENCES warehouses(id),
    ADD CONSTRAINT proforma_lines_unit_fk FOREIGN KEY (unit_id) REFERENCES units(id),
    ADD CONSTRAINT proforma_lines_service_fk FOREIGN KEY (service_id) REFERENCES services(id),
    ADD CONSTRAINT proforma_lines_unique_no UNIQUE (invoice_id, line_no);

CREATE TABLE proforma_invoice_charges (LIKE sale_invoice_charges INCLUDING DEFAULTS INCLUDING CONSTRAINTS);
ALTER TABLE proforma_invoice_charges
    ADD PRIMARY KEY (id),
    ADD CONSTRAINT proforma_charges_invoice_fk FOREIGN KEY (invoice_id) REFERENCES proforma_invoices(id) ON DELETE CASCADE;
CREATE INDEX idx_proforma_charges_invoice ON proforma_invoice_charges (invoice_id);

-- پیوند فاکتور فروش ← پیش‌فاکتور مبدأ (منبع واحد پیوند؛ یکتا = یک تبدیل؛ محدودکننده = پیش‌فاکتور تبدیل‌شده حذف نمی‌شود)
ALTER TABLE sale_invoices ADD COLUMN source_proforma_id UUID REFERENCES proforma_invoices(id);
CREATE UNIQUE INDEX sale_invoices_source_proforma_unique ON sale_invoices (source_proforma_id) WHERE source_proforma_id IS NOT NULL;

INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'store:proforma:read',    'SAL', 'proforma', 'read',    'مشاهده و چاپ پیش‌فاکتور'),
    (gen_random_uuid(), 'store:proforma:create',  'SAL', 'proforma', 'create',  'ثبت پیش‌فاکتور'),
    (gen_random_uuid(), 'store:proforma:update',  'SAL', 'proforma', 'update',  'ویرایش پیش‌فاکتور'),
    (gen_random_uuid(), 'store:proforma:delete',  'SAL', 'proforma', 'delete',  'حذف پیش‌فاکتور'),
    (gen_random_uuid(), 'store:proforma:convert', 'SAL', 'proforma', 'convert', 'تبدیل پیش‌فاکتور به فاکتور فروش')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id
  FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id
  JOIN permissions np ON np.code = 'store:proforma:' || CASE WHEN op.action = 'create' THEN 'create' ELSE op.action END
 WHERE op.code LIKE 'store:sale:%'
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, (SELECT id FROM permissions WHERE code = 'store:proforma:convert')
  FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id WHERE op.code = 'store:sale:create'
ON CONFLICT DO NOTHING;
