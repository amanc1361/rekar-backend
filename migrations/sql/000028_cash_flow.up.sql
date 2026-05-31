-- ════════════════════════════════════════════════════════════════════
-- Migration 000028: Cash Flow Statement Support
-- — افزودن نشانگرهای cash و دسته‌بندی activity برای صورت جریان وجوه نقد
-- — Cash Flow categories: operating | investing | financing
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) ستون is_cash برای حساب‌های ledger
-- ──────────────────────────────────────────────────────────────────
-- این flag تعیین می‌کند که آیا حساب «وجه نقد یا معادل نقد» است یا نه
-- استاندارد بین‌المللی: cash = صندوق + بانک‌های جاری + سپرده‌های کوتاه‌مدت ≤۳ماه
ALTER TABLE ledger_accounts
  ADD COLUMN IF NOT EXISTS is_cash BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN ledger_accounts.is_cash IS
  'آیا این حساب جزء وجه نقد یا معادل نقد است (برای صورت جریان وجوه نقد)';

-- index برای query سریع
CREATE INDEX IF NOT EXISTS idx_ledger_accounts_is_cash
  ON ledger_accounts(tenant_id, is_cash) WHERE is_cash = TRUE;

-- ──────────────────────────────────────────────────────────────────
-- ۲) ستون cash_flow_category — دسته‌بندی activity
-- ──────────────────────────────────────────────────────────────────
-- هر حساب می‌تواند به یکی از این فعالیت‌ها mapping شود:
--   operating  — عملیاتی (درآمد، هزینه، مالیات، طرف‌حساب مشتری/تأمین‌کننده)
--   investing  — سرمایه‌گذاری (دارایی ثابت، سرمایه‌گذاری بلندمدت)
--   financing  — تأمین مالی (تسهیلات، سرمایه، تقسیم سود)
--   none       — جریان نقد محسوب نمی‌شود (پیش‌فرض)
ALTER TABLE ledger_accounts
  ADD COLUMN IF NOT EXISTS cash_flow_category TEXT NOT NULL DEFAULT 'none'
    CHECK (cash_flow_category IN ('operating', 'investing', 'financing', 'none'));

COMMENT ON COLUMN ledger_accounts.cash_flow_category IS
  'دسته‌بندی فعالیت برای صورت جریان وجوه نقد';

CREATE INDEX IF NOT EXISTS idx_ledger_accounts_cf_category
  ON ledger_accounts(tenant_id, cash_flow_category)
  WHERE cash_flow_category != 'none';

-- ──────────────────────────────────────────────────────────────────
-- ۳) نشانه‌گذاری خودکار حساب‌های موجود (با کدهای استاندارد ایران)
-- ──────────────────────────────────────────────────────────────────

-- حساب‌های نقد و بانک (group 101) — is_cash = TRUE
-- شامل: صندوق ریال، صندوق ارز، بانک جاری ریال/ارز، سپرده کوتاه‌مدت
UPDATE ledger_accounts
SET is_cash = TRUE
WHERE (
  code LIKE '101%' AND code != '101'    -- زیرحساب‌های نقد و بانک (نه خود گروه)
);

-- ── دسته‌بندی پیش‌فرض cash flow category ──

-- 1) Operating Activities — حساب‌های عملیاتی:
-- درآمدها، هزینه‌ها، حساب‌های دریافتنی/پرداختنی تجاری، مالیات
UPDATE ledger_accounts SET cash_flow_category = 'operating'
WHERE account_type IN ('revenue', 'expense', 'contra_revenue')
   OR code LIKE '102%'   -- حساب‌های دریافتنی تجاری (مشتریان)
   OR code LIKE '103%'   -- موجودی کالا و مواد
   OR code LIKE '104%'   -- پیش‌پرداخت‌ها
   OR code LIKE '201%'   -- حساب‌های پرداختنی تجاری
   OR code LIKE '202%'   -- پیش‌دریافت‌ها
   OR code LIKE '203%'   -- مالیات پرداختنی
   OR code LIKE '204%'   -- حقوق پرداختنی
;

-- 2) Investing Activities — سرمایه‌گذاری:
-- دارایی‌های ثابت، سرمایه‌گذاری‌های بلندمدت
UPDATE ledger_accounts SET cash_flow_category = 'investing'
WHERE code LIKE '105%'   -- سپرده‌های بلندمدت
   OR code LIKE '106%'   -- سرمایه‌گذاری در سهام
   OR code LIKE '11%'    -- دارایی‌های ثابت مشهود
   OR code LIKE '12%'    -- دارایی‌های نامشهود
;

-- 3) Financing Activities — تأمین مالی:
-- تسهیلات بانکی، سرمایه، تقسیم سود
UPDATE ledger_accounts SET cash_flow_category = 'financing'
WHERE code LIKE '205%'   -- تسهیلات بانکی کوتاه‌مدت
   OR code LIKE '208%'   -- اضافه برداشت بانکی
   OR code LIKE '21%'    -- تسهیلات بلندمدت
   OR code LIKE '3%'     -- حقوق صاحبان سهام (سرمایه، اندوخته)
;

-- 4) Cash و حساب‌های واسطه‌ای → none (تأثیر مستقیم بر cash flow ندارند)
UPDATE ledger_accounts SET cash_flow_category = 'none'
WHERE is_cash = TRUE
   OR code IN ('811', '821')   -- حساب اختتامیه و افتتاحیه
;

-- ──────────────────────────────────────────────────────────────────
-- ۴) seed برای حساب‌های پایه که در صورت‌های نقدی ممکن است مرجع شوند
-- ──────────────────────────────────────────────────────────────────
-- در آینده می‌توان حساب‌های بیشتری اضافه کرد
