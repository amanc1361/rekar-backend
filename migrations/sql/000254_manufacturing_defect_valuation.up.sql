ALTER TABLE production_receipts
  ADD COLUMN defect_recovery_value numeric(20,2) CHECK (defect_recovery_value > 0),
  ADD COLUMN defect_loss numeric(20,2) NOT NULL DEFAULT 0 CHECK (defect_loss >= 0);

INSERT INTO posting_field_definitions (key, field_type, title, description, is_active)
VALUES ('MFG_DEFECT_LOSS', 'amount', 'زیان کاهش ارزش محصول معیوب', 'تفاوت بهای تولید و ارزش قابل بازیافت محصول معیوب', TRUE)
ON CONFLICT (key) DO NOTHING;

INSERT INTO posting_contract_fields (document_type_id, field_id, is_required, sequence)
SELECT d.id, f.id, FALSE, 5 FROM posting_document_types d, posting_field_definitions f
WHERE d.code = 'PRODUCTION_COST' AND f.key = 'MFG_DEFECT_LOSS'
ON CONFLICT (document_type_id, field_id) DO NOTHING;

INSERT INTO posting_template_lines (document_type_id, sequence, title, amount_field_id, posting_side, default_moen_code, detail_source, default_tafsili_id, is_active)
SELECT d.id, x.seq, x.title, f.id, x.side, x.moen, x.detail_source,
       (SELECT id FROM coa_default_tafsilis WHERE moen_code=x.moen AND code='0000001'), TRUE
FROM posting_document_types d
JOIN posting_field_definitions f ON f.key='MFG_DEFECT_LOSS'
CROSS JOIN (VALUES
  (7, 'زیان کاهش ارزش محصول معیوب', 'debit', '70601', 'fixed'),
  (8, 'کالای در جریان ساخت — افت ارزش معیوب', 'credit', '10502', 'fixed')
) x(seq,title,side,moen,detail_source)
WHERE d.code='PRODUCTION_COST'
  AND NOT EXISTS (SELECT 1 FROM posting_template_lines l WHERE l.document_type_id=d.id AND l.amount_field_id=f.id AND l.posting_side=x.side);
