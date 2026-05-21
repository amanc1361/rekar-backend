BEGIN;
DROP TABLE IF EXISTS recurring_entries;
DROP TABLE IF EXISTS entry_templates;
DROP TABLE IF EXISTS journal_aggregations;
DROP TABLE IF EXISTS journal_sequences;
DROP TYPE IF EXISTS sequence_type_enum;
DROP TABLE IF EXISTS journal_line_dimensions;
DROP TABLE IF EXISTS journal_lines;
DROP TABLE IF EXISTS journal_entries;
DROP TYPE IF EXISTS journal_source_enum;
DROP TYPE IF EXISTS journal_status_enum;
-- fiscal_years را drop نمی‌کنیم چون احتمالاً در migration های قبل ساخته شده
COMMIT;
