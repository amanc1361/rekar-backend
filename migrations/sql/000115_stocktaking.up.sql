-- 000115_stocktaking
--
-- انبارگردانی: پیش‌نویس ← شروع (snapshot و قفل انبار) ← شمارش ← نهایی‌سازی
-- اتمی (حواله‌ی کسری و رسید فزونی از موتور رسید و حواله) یا لغو.
-- داده‌ی عملیاتی وجود ندارد (تأیید مالک محصول)؛ انبارگردانی‌های قبلی پاک می‌شوند.

DELETE FROM stock_count_lines;
DELETE FROM stock_counts;

ALTER TYPE stock_count_status RENAME VALUE 'completed' TO 'finalized';

-- ── سرصفحه ──────────────────────────────────────────────────────────
ALTER TABLE stock_counts RENAME COLUMN completed_at TO finalized_at;
ALTER TABLE stock_counts
    ALTER COLUMN status SET DEFAULT 'draft',
    ALTER COLUMN status SET NOT NULL,
    ADD COLUMN title        VARCHAR(200) NOT NULL DEFAULT '',
    ADD COLUMN snapshot_at  TIMESTAMPTZ,
    ADD COLUMN started_at   TIMESTAMPTZ,
    ADD COLUMN started_by   UUID,
    ADD COLUMN finalized_by UUID,
    ADD COLUMN cancelled_at TIMESTAMPTZ,
    ADD COLUMN cancelled_by UUID,
    ADD COLUMN updated_by   UUID;
-- هر انبار حداکثر یک شمارش فعال (پیش‌نویس‌های متعدد مجاز)
CREATE UNIQUE INDEX uq_stock_counts_active_warehouse ON stock_counts (warehouse_id) WHERE status = 'counting';
CREATE INDEX idx_stock_counts_warehouse_status ON stock_counts (warehouse_id, status);

CREATE TABLE stock_count_sequences (
    tenant_id   UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    last_number INT NOT NULL DEFAULT 0
);

-- ── ردیف ────────────────────────────────────────────────────────────
-- NULL یعنی «شمارش نشده»؛ صفر یعنی «شمارش شد و صفر بود» — هرگز یکی نیستند.
ALTER TABLE stock_count_lines DROP COLUMN unit_cost;
ALTER TABLE stock_count_lines RENAME COLUMN note TO description;
ALTER TABLE stock_count_lines RENAME COLUMN system_quantity TO system_quantity_snapshot;
ALTER TABLE stock_count_lines
    ALTER COLUMN system_quantity_snapshot DROP NOT NULL,
    ALTER COLUMN system_quantity_snapshot DROP DEFAULT,
    ADD COLUMN count_unit_id         UUID REFERENCES units(id),
    ADD COLUMN conversion_factor     NUMERIC(20,6),
    ADD COLUMN base_counted_quantity NUMERIC(20,4),
    ADD COLUMN difference            NUMERIC(20,4),
    ADD COLUMN counted_at            TIMESTAMPTZ,
    ADD COLUMN counted_by            UUID,
    ADD COLUMN version               INT NOT NULL DEFAULT 1, -- همزمانی خوش‌بینانه‌ی شمارش
    ADD COLUMN line_no               INT NOT NULL DEFAULT 0,
    ADD CONSTRAINT stock_count_lines_counted_nonneg CHECK (counted_quantity IS NULL OR counted_quantity >= 0);
CREATE INDEX idx_stock_count_lines_uncounted ON stock_count_lines (count_id) WHERE counted_quantity IS NULL;

-- بچ: شمارش هر بچ جدا (snapshot هر بچ هنگام شروع؛ بچ تازه‌ی یافت‌شده با شماره)
CREATE TABLE stock_count_line_batches (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    line_id                  UUID NOT NULL REFERENCES stock_count_lines(id) ON DELETE CASCADE,
    batch_id                 UUID REFERENCES inventory_batches(id),
    batch_number             VARCHAR(100) NOT NULL CHECK (btrim(batch_number) <> ''),
    production_date          DATE,
    expiration_date          DATE,
    system_quantity_snapshot NUMERIC(20,4) NOT NULL DEFAULT 0,
    counted_quantity         NUMERIC(20,4) CHECK (counted_quantity IS NULL OR counted_quantity >= 0), -- به واحد اصلی
    UNIQUE (line_id, batch_number)
);

-- سریال: سریال‌های مورد انتظار (snapshot) در برابر سریال‌های یافت‌شده
CREATE TABLE stock_count_line_serials (
    line_id       UUID NOT NULL REFERENCES stock_count_lines(id) ON DELETE CASCADE,
    serial_number VARCHAR(100) NOT NULL CHECK (btrim(serial_number) <> ''),
    expected      BOOLEAN NOT NULL DEFAULT FALSE,
    counted       BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (line_id, serial_number)
);

-- ── هویت مدرک مبدأ برای سندهای اصلاحی (و جلوگیری از تکرار) ─────────
ALTER TABLE inventory_transactions
    ADD COLUMN source_module          VARCHAR(40),
    ADD COLUMN source_document_id     UUID,
    ADD COLUMN source_document_number VARCHAR(60);
CREATE UNIQUE INDEX uq_inv_tx_source ON inventory_transactions (tenant_id, source_module, source_document_id, direction)
    WHERE source_module IS NOT NULL AND status <> 'cancelled';
