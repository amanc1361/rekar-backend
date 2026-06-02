-- ════════════════════════════════════════════════════════════════════
-- Migration 000040: Phase 3.2 — Commission Base & Lifecycle Hardening
--
-- اضافه‌کردن فیلد base به رکورد commissions تا:
--   ۱) auto-approve دقیق per رفتار (collected vs gross/net) ممکن باشد
--   ۲) audit و گزارش‌گیری پایه محاسبه را ثبت کند
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE commissions
    ADD COLUMN IF NOT EXISTS base TEXT NOT NULL DEFAULT 'net'
        CHECK (base IN ('gross', 'net', 'collected'));

COMMENT ON COLUMN commissions.base IS
    'پایه محاسبه‌ی این کمیسیون (snapshot از قاعده‌ای که هنگام Confirm استفاده شد).
     gross/net: همان لحظه Confirm به approved می‌رود.
     collected: فقط پس از وصول کامل فاکتور approved می‌شود.';

-- index برای فیلتر هنگام OnPaymentReceived
CREATE INDEX IF NOT EXISTS idx_commissions_base_status
    ON commissions(tenant_id, sales_document_id, base, status)
    WHERE status = 'pending';
