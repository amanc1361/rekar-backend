-- 000129_invoice_charge_description_optional
-- شرح ردیف اضافات/کسورات فاکتور اختیاری است (بقیه‌ی قیدها می‌مانند)
ALTER TABLE purchase_invoice_charges DROP CONSTRAINT purchase_charges_values,
    ADD CONSTRAINT purchase_charges_values CHECK (amount >= 0 AND percent >= 0 AND percent <= 100);
ALTER TABLE sale_invoice_charges DROP CONSTRAINT purchase_charges_values,
    ADD CONSTRAINT sale_charges_values CHECK (amount >= 0 AND percent >= 0 AND percent <= 100);
