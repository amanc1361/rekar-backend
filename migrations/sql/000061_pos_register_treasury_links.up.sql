-- 000061_pos_register_treasury_links
-- اتصال صندوق فروشگاه (pos_registers) به خزانه:
--   cash_box_id    → صندوق نقدی خزانه (پرداخت نقدی به آن واریز می‌شود)
--   bank_account_id→ حساب بانکی خزانه (پرداخت کارتی به آن واریز می‌شود)
-- این امکان می‌دهد فروش POS پول را به صندوق/بانک واقعی منتقل کند و
-- مطالبات فاکتور را تسویه کند.

ALTER TABLE pos_registers
  ADD COLUMN IF NOT EXISTS cash_box_id    UUID REFERENCES cash_boxes(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS bank_account_id UUID REFERENCES bank_accounts(id) ON DELETE SET NULL;
