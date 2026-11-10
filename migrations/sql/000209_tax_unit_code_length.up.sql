-- RC_IITP.IS V7.9 defines mu as a numeric code with maximum length 8.
ALTER TABLE tax_unit_codes DROP CONSTRAINT IF EXISTS tax_unit_codes_unit_code_check;
ALTER TABLE tax_unit_codes ALTER COLUMN unit_code TYPE VARCHAR(8);
ALTER TABLE tax_unit_codes ADD CONSTRAINT tax_unit_codes_unit_code_check CHECK (unit_code ~ '^[0-9]{1,8}$');
