-- 000149_remove_cash_bank_module
--
-- حذف کامل ماژول قدیمی «صندوق و بانک» (CSH)؛ جایگزین: خزانه‌داری.
--   ۱) صندوق‌ها و حساب‌های بانکی قدیمی ← حساب‌های نقدی خزانه‌داری (cash_accounts) با همان تفصیلی (مانده و گردش
--      حسابداری‌شان همان می‌ماند)؛ نقشه‌ی شناسه‌ها برای ردیابی نگه داشته می‌شود.
--   ۲) اتصال صندوق‌های فروشگاهی و دستگاه/تسویه/پرداخت‌های POS به همان حساب‌های خزانه‌داری.
--   ۳) تراکنش‌ها و تراکنش‌های بانکی قدیمی بایگانی می‌شوند (اسناد حسابداری‌شان دست نمی‌خورد)؛ جدول‌های قدیمی حذف.
--   ۴) ماژول CSH و دسترسی‌هایش حذف؛ اشتراک/پلن آن به خزانه‌داری منتقل.

-- ── ۱) نقشه و انتقال حساب‌ها ──
CREATE TABLE IF NOT EXISTS legacy_treasury_account_map (
    legacy_id       UUID PRIMARY KEY,
    tenant_id       UUID NOT NULL,
    legacy_kind     VARCHAR(20) NOT NULL,     -- cash_box | bank_account
    legacy_code     TEXT,
    legacy_name     TEXT,
    cash_account_id UUID                      -- حساب نقدی خزانه‌داری (خالی = بدون تفصیلی، منتقل نشد)
);

DO $$
BEGIN
  IF to_regclass('public.cash_boxes') IS NOT NULL THEN
    INSERT INTO legacy_treasury_account_map (legacy_id, tenant_id, legacy_kind, legacy_code, legacy_name, cash_account_id)
    SELECT b.id, b.tenant_id, 'cash_box', b.code, b.name, c.id
      FROM cash_boxes b LEFT JOIN cash_accounts c ON c.accounting_detail_id = b.accounting_detail_id
    ON CONFLICT (legacy_id) DO NOTHING;
    INSERT INTO cash_accounts (tenant_id, kind, code, title, description, accounting_detail_id, is_active)
    SELECT DISTINCT ON (b.accounting_detail_id) b.tenant_id, 'cash',
           CASE WHEN EXISTS (SELECT 1 FROM cash_accounts x WHERE x.tenant_id = b.tenant_id AND x.code = b.code)
                THEN b.code || '-' || left(b.id::text, 4) ELSE b.code END,
           b.name, NULLIF(b.description, ''), b.accounting_detail_id, b.is_active
      FROM cash_boxes b JOIN legacy_treasury_account_map m ON m.legacy_id = b.id
     WHERE m.cash_account_id IS NULL AND b.accounting_detail_id IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM cash_accounts x WHERE x.accounting_detail_id = b.accounting_detail_id);
    UPDATE legacy_treasury_account_map m SET cash_account_id = c.id
      FROM cash_boxes b JOIN cash_accounts c ON c.accounting_detail_id = b.accounting_detail_id
     WHERE m.legacy_id = b.id AND m.cash_account_id IS NULL;
  END IF;

  IF to_regclass('public.bank_accounts') IS NOT NULL THEN
    INSERT INTO legacy_treasury_account_map (legacy_id, tenant_id, legacy_kind, legacy_code, legacy_name, cash_account_id)
    SELECT b.id, b.tenant_id, 'bank_account', b.code, b.name, c.id
      FROM bank_accounts b LEFT JOIN cash_accounts c ON c.accounting_detail_id = b.accounting_detail_id
    ON CONFLICT (legacy_id) DO NOTHING;
    INSERT INTO cash_accounts (tenant_id, kind, code, title, bank_name, branch_name, branch_code, account_number, card_number, iban,
                               owner_name, description, accounting_detail_id, is_active)
    SELECT DISTINCT ON (b.accounting_detail_id) b.tenant_id, 'bank',
           CASE WHEN EXISTS (SELECT 1 FROM cash_accounts x WHERE x.tenant_id = b.tenant_id AND x.code = b.code)
                THEN b.code || '-' || left(b.id::text, 4) ELSE b.code END,
           b.name, NULLIF(b.bank_name, ''), NULLIF(b.branch_name, ''), NULLIF(b.branch_code, ''), NULLIF(b.account_number, ''),
           NULLIF(b.card_number, ''), NULLIF(b.iban, ''), NULLIF(b.holder_name, ''), NULLIF(b.description, ''), b.accounting_detail_id, b.is_active
      FROM bank_accounts b JOIN legacy_treasury_account_map m ON m.legacy_id = b.id
     WHERE m.cash_account_id IS NULL AND b.accounting_detail_id IS NOT NULL
       AND NOT EXISTS (SELECT 1 FROM cash_accounts x WHERE x.accounting_detail_id = b.accounting_detail_id);
    UPDATE legacy_treasury_account_map m SET cash_account_id = c.id
      FROM bank_accounts b JOIN cash_accounts c ON c.accounting_detail_id = b.accounting_detail_id
     WHERE m.legacy_id = b.id AND m.cash_account_id IS NULL;
  END IF;
END $$;

-- ── ۲) اتصال‌های صندوق فروشگاهی و POS ← حساب‌های خزانه‌داری ──
ALTER TABLE pos_registers   DROP CONSTRAINT IF EXISTS pos_registers_cash_box_id_fkey;
ALTER TABLE pos_registers   DROP CONSTRAINT IF EXISTS pos_registers_bank_account_id_fkey;
ALTER TABLE pos_devices     DROP CONSTRAINT IF EXISTS pos_devices_bank_account_id_fkey;
ALTER TABLE pos_settlements DROP CONSTRAINT IF EXISTS pos_settlements_bank_account_id_fkey;

UPDATE pos_registers r SET cash_box_id = m.cash_account_id FROM legacy_treasury_account_map m WHERE m.legacy_id = r.cash_box_id;
UPDATE pos_registers r SET bank_account_id = m.cash_account_id FROM legacy_treasury_account_map m WHERE m.legacy_id = r.bank_account_id;
UPDATE pos_payments p SET bank_account_id = m.cash_account_id FROM legacy_treasury_account_map m WHERE m.legacy_id = p.bank_account_id;
UPDATE pos_devices d SET bank_account_id = m.cash_account_id FROM legacy_treasury_account_map m WHERE m.legacy_id = d.bank_account_id AND m.cash_account_id IS NOT NULL;
UPDATE pos_settlements s SET bank_account_id = m.cash_account_id FROM legacy_treasury_account_map m WHERE m.legacy_id = s.bank_account_id AND m.cash_account_id IS NOT NULL;
-- ستون‌های اختیاری که به حساب منتقل‌نشده اشاره داشتند، خالی (ستون‌های اجباری دست‌نخورده؛ قید تازه NOT VALID)
UPDATE pos_registers SET cash_box_id = NULL WHERE cash_box_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM cash_accounts c WHERE c.id = cash_box_id);
UPDATE pos_registers SET bank_account_id = NULL WHERE bank_account_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM cash_accounts c WHERE c.id = bank_account_id);
UPDATE pos_payments SET bank_account_id = NULL WHERE bank_account_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM cash_accounts c WHERE c.id = bank_account_id);

ALTER TABLE pos_registers ADD CONSTRAINT pos_registers_cash_box_id_fkey FOREIGN KEY (cash_box_id) REFERENCES cash_accounts (id) ON DELETE SET NULL;
ALTER TABLE pos_registers ADD CONSTRAINT pos_registers_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES cash_accounts (id) ON DELETE SET NULL;
ALTER TABLE pos_devices ADD CONSTRAINT pos_devices_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES cash_accounts (id) NOT VALID;
ALTER TABLE pos_settlements ADD CONSTRAINT pos_settlements_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES cash_accounts (id) NOT VALID;
COMMENT ON COLUMN pos_registers.cash_box_id IS 'حساب نقدی خزانه‌داری (صندوق) — cash_accounts';
COMMENT ON COLUMN pos_registers.bank_account_id IS 'حساب نقدی خزانه‌داری (بانک) — cash_accounts';

-- ── ۳) بایگانی تراکنش‌ها و حذف جدول‌های قدیمی ──
ALTER TABLE IF EXISTS treasury_transactions DROP CONSTRAINT IF EXISTS treasury_transactions_cash_box_id_fkey;
ALTER TABLE IF EXISTS treasury_transactions DROP CONSTRAINT IF EXISTS treasury_transactions_bank_account_id_fkey;
ALTER TABLE IF EXISTS bank_transactions DROP CONSTRAINT IF EXISTS bank_transactions_bank_account_id_fkey;
ALTER TABLE IF EXISTS treasury_transactions RENAME TO legacy_treasury_transactions_archive;
ALTER TABLE IF EXISTS bank_transactions RENAME TO legacy_bank_transactions_archive;
CREATE TABLE IF NOT EXISTS legacy_treasury_transactions_archive (tenant_id UUID NOT NULL, fiscal_year_id UUID);
CREATE TABLE IF NOT EXISTS legacy_bank_transactions_archive (tenant_id UUID NOT NULL);
COMMENT ON TABLE legacy_treasury_transactions_archive IS 'بایگانی تراکنش‌های ماژول حذف‌شده‌ی «صندوق و بانک»؛ حساب‌ها در legacy_treasury_account_map';
DROP TABLE IF EXISTS treasury_settings, cash_boxes, bank_accounts CASCADE;

-- ── ۴) ماژول CSH و دسترسی‌ها ──
UPDATE tenant_subscriptions s SET module_code = 'TREASURY'
 WHERE s.module_code = 'CSH' AND NOT EXISTS (SELECT 1 FROM tenant_subscriptions t WHERE t.tenant_id = s.tenant_id AND t.module_code = 'TREASURY');
DELETE FROM tenant_subscriptions WHERE module_code = 'CSH';
INSERT INTO plan_modules (plan_id, module_code, yearly_price, lifetime_price)
SELECT plan_id, 'TREASURY', yearly_price, lifetime_price FROM plan_modules WHERE module_code = 'CSH' ON CONFLICT DO NOTHING;
DELETE FROM plan_modules WHERE module_code = 'CSH';
DELETE FROM tenant_module_overrides WHERE module_code = 'CSH';
DELETE FROM module_prices WHERE module_code = 'CSH';
DELETE FROM module_dependencies WHERE module_code = 'CSH' OR requires = 'CSH';
DELETE FROM module_features WHERE module_code = 'CSH';
DELETE FROM permissions WHERE module_code = 'CSH'
   OR code IN ('treasury:bank:create', 'treasury:bank:read', 'treasury:bank:update', 'treasury:bank:delete',
               'treasury:cash_box:create', 'treasury:cash_box:read', 'treasury:cash_box:update', 'treasury:cash_box:delete');
DELETE FROM modules WHERE code = 'CSH';
