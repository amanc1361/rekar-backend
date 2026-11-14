ALTER TABLE payment_transactions
    ADD COLUMN IF NOT EXISTS return_url TEXT;

COMMENT ON COLUMN payment_transactions.return_url IS
    'Validated storefront URL used after a payment gateway callback';
