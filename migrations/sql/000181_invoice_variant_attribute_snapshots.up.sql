-- Keep printed variant values as part of the document, independently of later
-- catalog edits. Historical documents intentionally retain an empty snapshot.
ALTER TABLE sale_invoice_lines ADD COLUMN variant_attributes JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(variant_attributes) = 'array');
ALTER TABLE purchase_invoice_lines ADD COLUMN variant_attributes JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(variant_attributes) = 'array');
ALTER TABLE proforma_invoice_lines ADD COLUMN variant_attributes JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(variant_attributes) = 'array');
ALTER TABLE sale_return_lines ADD COLUMN variant_attributes JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(variant_attributes) = 'array');
ALTER TABLE purchase_return_lines ADD COLUMN variant_attributes JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(variant_attributes) = 'array');

CREATE FUNCTION store_snapshot_variant_attributes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.variant_id IS NOT DISTINCT FROM OLD.variant_id THEN
        NEW.variant_attributes := OLD.variant_attributes;
        RETURN NEW;
    END IF;
    IF NEW.variant_id IS NULL THEN
        NEW.variant_attributes := '[]'::jsonb;
    ELSE
        SELECT COALESCE(jsonb_agg(jsonb_build_object(
            'attribute_id', a.id, 'attribute_name', a.name,
            'value_id', av.id, 'value', av.value
        ) ORDER BY pa.sequence, a.id), '[]'::jsonb)
        INTO NEW.variant_attributes
        FROM product_variant_attribute_values x
        JOIN product_attributes a ON a.id = x.attribute_id
        JOIN product_attribute_values av ON av.id = x.value_id AND av.attribute_id = a.id
        JOIN product_attribute_assignments pa ON pa.product_id = x.product_id AND pa.attribute_id = a.id
        WHERE x.variant_id = NEW.variant_id;
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION store_snapshot_return_variant_attributes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'sale_return_lines' THEN
        SELECT variant_attributes INTO NEW.variant_attributes FROM sale_invoice_lines WHERE id = NEW.original_line_id;
    ELSE
        SELECT variant_attributes INTO NEW.variant_attributes FROM purchase_invoice_lines WHERE id = NEW.original_line_id;
    END IF;
    NEW.variant_attributes := COALESCE(NEW.variant_attributes, '[]'::jsonb);
    RETURN NEW;
END;
$$;

CREATE TRIGGER snapshot_variant_attributes BEFORE INSERT OR UPDATE OF variant_id, variant_attributes ON sale_invoice_lines FOR EACH ROW EXECUTE FUNCTION store_snapshot_variant_attributes();
CREATE TRIGGER snapshot_variant_attributes BEFORE INSERT OR UPDATE OF variant_id, variant_attributes ON purchase_invoice_lines FOR EACH ROW EXECUTE FUNCTION store_snapshot_variant_attributes();
CREATE TRIGGER snapshot_variant_attributes BEFORE INSERT OR UPDATE OF variant_id, variant_attributes ON proforma_invoice_lines FOR EACH ROW EXECUTE FUNCTION store_snapshot_variant_attributes();
CREATE TRIGGER snapshot_variant_attributes BEFORE INSERT OR UPDATE OF original_line_id, variant_attributes ON sale_return_lines FOR EACH ROW EXECUTE FUNCTION store_snapshot_return_variant_attributes();
CREATE TRIGGER snapshot_variant_attributes BEFORE INSERT OR UPDATE OF original_line_id, variant_attributes ON purchase_return_lines FOR EACH ROW EXECUTE FUNCTION store_snapshot_return_variant_attributes();
