-- Keep source rows and their attachments for exact undo, outside active books.
ALTER TABLE journal_entries ADD COLUMN merged_into_entry_id UUID REFERENCES journal_entries(id) ON DELETE RESTRICT;
ALTER TABLE journal_entries ADD COLUMN aggregation_reversed_at TIMESTAMPTZ;
ALTER TABLE journal_entries ADD CONSTRAINT journal_merged_source_deleted CHECK (merged_into_entry_id IS NULL OR (deleted_at IS NOT NULL AND merged_into_entry_id <> id));
ALTER TABLE journal_entries ADD CONSTRAINT journal_reversed_aggregation_deleted CHECK (aggregation_reversed_at IS NULL OR deleted_at IS NOT NULL);
CREATE INDEX idx_journal_merged_into ON journal_entries(merged_into_entry_id) WHERE merged_into_entry_id IS NOT NULL;
-- Reserve an automatic document's identity while its voucher is merged.
CREATE UNIQUE INDEX uq_journal_source_merged_reservation ON journal_entries(tenant_id,source_module,source_document_type,source_document_id)
WHERE source_document_id IS NOT NULL AND status <> 'voided' AND (deleted_at IS NULL OR merged_into_entry_id IS NOT NULL);

-- Preserve original document numbers until undo restores their records.
CREATE UNIQUE INDEX uq_journal_document_merged_reservation ON journal_entries(tenant_id,fiscal_year_id,document_number)
WHERE deleted_at IS NULL OR merged_into_entry_id IS NOT NULL;
