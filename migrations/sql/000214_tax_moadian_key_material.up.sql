ALTER TABLE tax_moadian_settings
    ADD COLUMN public_key_pem TEXT,
    ADD COLUMN csr_pem TEXT,
    ADD COLUMN csr_common_name VARCHAR(64),
    ADD COLUMN csr_organization VARCHAR(200),
    ADD COLUMN csr_organizational_unit VARCHAR(100),
    ADD COLUMN csr_province VARCHAR(100),
    ADD COLUMN csr_locality VARCHAR(100),
    ADD COLUMN csr_national_id VARCHAR(11),
    ADD COLUMN csr_email VARCHAR(254);
