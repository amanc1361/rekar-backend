-- 000136_treasury_vouchers_cheques
--
-- قبض دریافت/پرداخت (سرآمد + ردیف هر روش؛ مستقل از فاکتور)، چک‌های دریافتی/صادره و تاریخچه‌ی عملیات چک.

CREATE TABLE treasury_cheques (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    direction         VARCHAR(10) NOT NULL CHECK (direction IN ('received', 'issued')),
    cheque_number     VARCHAR(30) NOT NULL,
    sayad_id          VARCHAR(16),
    amount            NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    issue_date        DATE,
    due_date          DATE NOT NULL,
    bank_name         VARCHAR(100),
    branch_name       VARCHAR(100),
    account_number    VARCHAR(40),
    drawer_name       VARCHAR(200),                       -- صاحب حساب / صادرکننده
    party_id          UUID NOT NULL REFERENCES parties(id),-- دریافت از / صادر برای
    phone             VARCHAR(20),
    cash_account_id   UUID REFERENCES cash_accounts(id),   -- صادره: حساب بانکی ما؛ دریافتی: بانک واگذاری/وصول
    holder_party_id   UUID REFERENCES parties(id),         -- چک خرج‌شده: دارنده‌ی فعلی
    status            VARCHAR(20) NOT NULL,
    origin_voucher_id UUID,                                -- قبضی که چک را ایجاد کرد (FK پس از جدول قبض)
    description       TEXT,
    version           INT NOT NULL DEFAULT 1,
    created_by        UUID,
    updated_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT treasury_cheques_status CHECK (
        (direction = 'received' AND status IN ('on_hand', 'deposited', 'collected', 'bounced', 'spent', 'cancelled'))
     OR (direction = 'issued' AND status IN ('issued', 'cleared', 'bounced', 'cancelled'))),
    CONSTRAINT treasury_cheques_issued_account CHECK (direction = 'received' OR cash_account_id IS NOT NULL)
);
CREATE UNIQUE INDEX treasury_cheques_sayad_unique ON treasury_cheques (tenant_id, sayad_id) WHERE sayad_id IS NOT NULL AND status <> 'cancelled';
CREATE UNIQUE INDEX treasury_cheques_issued_unique ON treasury_cheques (tenant_id, cash_account_id, cheque_number) WHERE direction = 'issued' AND status <> 'cancelled';
CREATE INDEX idx_treasury_cheques_due ON treasury_cheques (tenant_id, direction, status, due_date);
CREATE INDEX idx_treasury_cheques_party ON treasury_cheques (tenant_id, party_id);

CREATE TABLE treasury_vouchers (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    kind               VARCHAR(10) NOT NULL CHECK (kind IN ('receipt', 'payment')),
    voucher_number     BIGINT NOT NULL,
    voucher_date       DATE NOT NULL,
    party_id           UUID NOT NULL REFERENCES parties(id),
    total_amount       NUMERIC(20, 2) NOT NULL CHECK (total_amount > 0),
    description        TEXT,
    status             VARCHAR(10) NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'cancelled')),
    journal_voucher_id UUID,
    client_request_id  UUID,
    version            INT NOT NULL DEFAULT 1,
    created_by         UUID,
    updated_by         UUID,
    cancelled_by       UUID,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    cancelled_at       TIMESTAMPTZ,
    cancel_reason      TEXT,
    CONSTRAINT treasury_vouchers_number_unique UNIQUE (tenant_id, kind, voucher_number),
    CONSTRAINT treasury_vouchers_request_unique UNIQUE (tenant_id, client_request_id)
);
CREATE INDEX idx_treasury_vouchers_list ON treasury_vouchers (tenant_id, kind, voucher_date DESC);
CREATE INDEX idx_treasury_vouchers_party ON treasury_vouchers (tenant_id, party_id);
ALTER TABLE treasury_cheques ADD CONSTRAINT treasury_cheques_origin_fk FOREIGN KEY (origin_voucher_id) REFERENCES treasury_vouchers(id);

-- ردیف هر روش دریافت/پرداخت
CREATE TABLE treasury_voucher_lines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    voucher_id      UUID NOT NULL REFERENCES treasury_vouchers(id) ON DELETE CASCADE,
    line_no         INT NOT NULL,
    method          VARCHAR(20) NOT NULL,
    cash_account_id UUID REFERENCES cash_accounts(id),
    cheque_id       UUID REFERENCES treasury_cheques(id),
    amount          NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    reference       VARCHAR(100),        -- شماره‌ی پیگیری / حواله
    line_date       DATE,
    description     VARCHAR(300),
    CONSTRAINT treasury_voucher_lines_unique_no UNIQUE (voucher_id, line_no),
    CONSTRAINT treasury_voucher_lines_method CHECK (
        (method IN ('cash', 'pos', 'transfer', 'bank', 'petty') AND cash_account_id IS NOT NULL AND cheque_id IS NULL)
     OR (method IN ('cheque_in', 'cheque_out', 'cheque_spend') AND cheque_id IS NOT NULL))
);
CREATE INDEX idx_treasury_voucher_lines_account ON treasury_voucher_lines (cash_account_id);
CREATE INDEX idx_treasury_voucher_lines_cheque ON treasury_voucher_lines (cheque_id);

-- تاریخچه‌ی عملیات چک (هرگز حذف نمی‌شود)
CREATE TABLE treasury_cheque_events (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    cheque_id           UUID NOT NULL REFERENCES treasury_cheques(id),
    event               VARCHAR(20) NOT NULL,
    event_date          DATE NOT NULL,
    from_status         VARCHAR(20),
    to_status           VARCHAR(20) NOT NULL,
    party_id            UUID REFERENCES parties(id),
    cash_account_id     UUID REFERENCES cash_accounts(id),
    treasury_voucher_id UUID REFERENCES treasury_vouchers(id),
    journal_voucher_id  UUID,
    reason              VARCHAR(300),
    description         TEXT,
    user_id             UUID,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_treasury_cheque_events ON treasury_cheque_events (cheque_id, created_at);

INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'treasury:read',            'TREASURY', 'treasury', 'read',    'مشاهده‌ی خزانه‌داری، گزارش‌ها و چاپ'),
    (gen_random_uuid(), 'treasury:account:manage',  'TREASURY', 'account',  'manage',  'مدیریت حساب‌های نقدی'),
    (gen_random_uuid(), 'treasury:receipt:create',  'TREASURY', 'receipt',  'create',  'ثبت قبض دریافت'),
    (gen_random_uuid(), 'treasury:payment:create',  'TREASURY', 'payment',  'create',  'ثبت قبض پرداخت'),
    (gen_random_uuid(), 'treasury:voucher:update',  'TREASURY', 'voucher',  'update',  'ویرایش قبض'),
    (gen_random_uuid(), 'treasury:voucher:cancel',  'TREASURY', 'voucher',  'cancel',  'ابطال قبض'),
    (gen_random_uuid(), 'treasury:cheque:spend',    'TREASURY', 'cheque',   'spend',   'خرج چک دریافتی'),
    (gen_random_uuid(), 'treasury:reconcile:manage','TREASURY', 'reconcile','manage',  'تطبیق بانکی'),
    (gen_random_uuid(), 'treasury:message:send',    'TREASURY', 'message',  'send',    'ارسال پیام و پیامک خزانه')
ON CONFLICT (code) DO NOTHING;
-- نقش‌هایی که دسترسی قدیمی متناظر داشتند
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id
  FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id
  JOIN (VALUES ('treasury:transaction:read', 'treasury:read'), ('treasury:bank:read', 'treasury:read'), ('treasury:report:read', 'treasury:read'),
               ('treasury:bank:create', 'treasury:account:manage'), ('treasury:cash_box:create', 'treasury:account:manage'),
               ('treasury:transaction:create', 'treasury:receipt:create'), ('treasury:transaction:create', 'treasury:payment:create'),
               ('treasury:transaction:create', 'treasury:voucher:update'), ('treasury:transaction:void', 'treasury:voucher:cancel'),
               ('treasury:cheque:operate', 'treasury:cheque:spend'), ('treasury:reconcile:match', 'treasury:reconcile:manage'),
               ('treasury:cheque:operate', 'treasury:message:send')) AS m(old_code, new_code) ON m.old_code = op.code
  JOIN permissions np ON np.code = m.new_code
ON CONFLICT DO NOTHING;
