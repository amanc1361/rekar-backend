ALTER TABLE tax_unit_codes DROP CONSTRAINT IF EXISTS tax_unit_codes_unit_code_check;
DELETE FROM tax_unit_codes WHERE length(unit_code) > 5;
ALTER TABLE tax_unit_codes ALTER COLUMN unit_code TYPE VARCHAR(5);
ALTER TABLE tax_unit_codes ADD CONSTRAINT tax_unit_codes_unit_code_check CHECK (unit_code ~ '^[0-9]{1,5}$');
