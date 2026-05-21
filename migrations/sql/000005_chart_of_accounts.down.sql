BEGIN;
DROP TABLE IF EXISTS exchange_rates;
DROP TABLE IF EXISTS currencies;
DROP TABLE IF EXISTS ledger_accounts;
DROP TYPE IF EXISTS account_nature_enum;
DROP TYPE IF EXISTS account_type_enum;
DROP TABLE IF EXISTS floating_subs;
DROP TABLE IF EXISTS dimension_types;
COMMIT;
