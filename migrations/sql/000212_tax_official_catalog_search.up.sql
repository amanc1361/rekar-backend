CREATE INDEX tax_official_items_code_pattern_idx
    ON tax_official_items (code varchar_pattern_ops);
