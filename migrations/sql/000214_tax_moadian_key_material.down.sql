ALTER TABLE tax_moadian_settings
    DROP COLUMN IF EXISTS csr_email,
    DROP COLUMN IF EXISTS csr_national_id,
    DROP COLUMN IF EXISTS csr_locality,
    DROP COLUMN IF EXISTS csr_province,
    DROP COLUMN IF EXISTS csr_organizational_unit,
    DROP COLUMN IF EXISTS csr_organization,
    DROP COLUMN IF EXISTS csr_common_name,
    DROP COLUMN IF EXISTS csr_pem,
    DROP COLUMN IF EXISTS public_key_pem;
