-- Preserve historical surface lines as one piece.
ALTER TABLE sale_invoice_lines ADD COLUMN piece_count NUMERIC(20, 0);
UPDATE sale_invoice_lines SET piece_count = 1 WHERE length IS NOT NULL AND width IS NOT NULL;
ALTER TABLE sale_invoice_lines ADD CONSTRAINT sale_line_piece_count_chk CHECK (
    piece_count IS NULL OR (piece_count > 0 AND length IS NOT NULL AND width IS NOT NULL AND line_type = 'goods')
);
