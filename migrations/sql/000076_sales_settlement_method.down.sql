ALTER TABLE sales_documents
    DROP COLUMN IF EXISTS auto_payment_id,
    DROP COLUMN IF EXISTS settlement_account_id,
    DROP COLUMN IF EXISTS settlement_method;
