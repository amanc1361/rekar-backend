-- RC_IITP.IS v7.9 table 43 rule 7 requires VAT rate/amount zero for
-- taxpayers that have not been called under the VAT registration waves.
-- Keep the existing behaviour for upgraded tenants until they explicitly
-- record their official VAT call status.
ALTER TABLE tax_moadian_settings
    ADD COLUMN vat_called BOOLEAN NOT NULL DEFAULT TRUE;
