SELECT json_build_object(
  'version', 1,
  'fields', (SELECT json_agg(json_build_object('key', key, 'field_type', field_type, 'title', title, 'description', description, 'is_active', is_active) ORDER BY key)
               FROM posting_field_definitions),
  'document_types', (SELECT json_agg(json_build_object(
      'code', d.code, 'title', d.title, 'description_template', d.description_template, 'status', d.status,
      'contract', (SELECT json_agg(json_build_object('field', f.key, 'is_required', c.is_required, 'sequence', c.sequence) ORDER BY c.sequence)
                     FROM posting_contract_fields c JOIN posting_field_definitions f ON f.id = c.field_id WHERE c.document_type_id = d.id),
      'lines', (SELECT json_agg(json_build_object(
                  'sequence', l.sequence, 'title', l.title, 'amount_field', af.key, 'posting_side', l.posting_side,
                  'default_moen_code', l.default_moen_code, 'detail_source', l.detail_source,
                  'default_tafsili', CASE WHEN t.id IS NULL THEN NULL ELSE json_build_object('type_id', t.type_id, 'moen_code', t.moen_code, 'code', t.code) END,
                  'detail_field', df.key, 'description_template', l.description_template, 'is_active', l.is_active) ORDER BY l.sequence)
                  FROM posting_template_lines l
                  JOIN posting_field_definitions af ON af.id = l.amount_field_id
                  LEFT JOIN posting_field_definitions df ON df.id = l.detail_field_id
                  LEFT JOIN coa_default_tafsilis t ON t.id = l.default_tafsili_id
                 WHERE l.document_type_id = d.id)
    ) ORDER BY d.code) FROM posting_document_types d),
  'inventory_types', (SELECT json_agg(json_build_object(
      'code', t.code, 'title', t.title, 'direction', t.direction, 'accounting_document_code', d.code,
      'requires_accounting', t.requires_accounting, 'requires_counterparty', t.requires_counterparty, 'requires_project', t.requires_project,
      'requires_destination_warehouse', t.requires_destination_warehouse, 'paired_receipt_code', p.code, 'is_system', t.is_system,
      'is_active', t.is_active, 'sort_order', t.sort_order,
      'mappings', (SELECT json_agg(json_build_object('field', f.key, 'value_source', m.value_source, 'is_active', m.is_active) ORDER BY f.key)
                     FROM inventory_accounting_mappings m JOIN posting_field_definitions f ON f.id = m.posting_field_id WHERE m.transaction_type_id = t.id)
    ) ORDER BY t.direction, t.sort_order)
    FROM inventory_transaction_types t
    LEFT JOIN posting_document_types d ON d.id = t.accounting_document_type_id
    LEFT JOIN inventory_transaction_types p ON p.id = t.paired_receipt_type_id)
)
