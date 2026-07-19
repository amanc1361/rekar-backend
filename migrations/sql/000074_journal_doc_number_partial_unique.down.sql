-- بازگردانی به قید یکتای کامل روی (tenant_id, fiscal_year_id, document_number)
DROP INDEX IF EXISTS uq_entries_doc_num_active;

ALTER TABLE journal_entries
	ADD CONSTRAINT journal_entries_tenant_id_fiscal_year_id_document_number_key
	UNIQUE (tenant_id, fiscal_year_id, document_number);
