-- 000061_pos_register_treasury_links (down)
ALTER TABLE pos_registers
  DROP COLUMN IF EXISTS cash_box_id,
  DROP COLUMN IF EXISTS bank_account_id;
