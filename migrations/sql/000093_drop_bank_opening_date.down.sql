-- 000093_drop_bank_opening_date (down) — مقادیر قبلی بازنمی‌گردند
ALTER TABLE bank_accounts ADD COLUMN IF NOT EXISTS opening_date DATE NOT NULL DEFAULT CURRENT_DATE;
