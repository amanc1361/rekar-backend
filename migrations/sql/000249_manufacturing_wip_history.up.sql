CREATE TABLE production_cost_history_metadata(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),installed_at timestamptz NOT NULL DEFAULT now());
INSERT INTO production_cost_history_metadata(singleton)VALUES(true);
ALTER TABLE production_order_costs ADD COLUMN cost_date date;
UPDATE production_order_costs SET cost_date=created_at::date;
ALTER TABLE production_order_costs ALTER COLUMN cost_date SET NOT NULL,ALTER COLUMN cost_date SET DEFAULT CURRENT_DATE;
CREATE TABLE production_cost_events(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),tenant_id uuid NOT NULL REFERENCES tenants(id),production_order_id uuid NOT NULL,
 source_type text NOT NULL,source_id uuid NOT NULL,event_date date NOT NULL,
 material_amount numeric(20,4)NOT NULL DEFAULT 0,labor_amount numeric(20,4)NOT NULL DEFAULT 0,overhead_amount numeric(20,4)NOT NULL DEFAULT 0,allocated_amount numeric(20,4)NOT NULL DEFAULT 0,
 source_snapshot jsonb NOT NULL,reconstructed boolean NOT NULL DEFAULT false,recorded_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(tenant_id,source_type,source_id),FOREIGN KEY(tenant_id,production_order_id)REFERENCES production_orders(tenant_id,id)
);
CREATE INDEX production_cost_events_period_idx ON production_cost_events(tenant_id,production_order_id,event_date,recorded_at,id);
-- Old deleted draft costs cannot be reconstructed. Migrated rows are explicitly
-- marked; this is a source-derived operational cost history, not another ledger.
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,material_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'issue',id,issue_date,total_cost,to_jsonb(m),true FROM material_issues m WHERE posted_at IS NOT NULL AND status IN('posted','cancelled');
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,material_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'issue_cancel',id,updated_at::date,-total_cost,to_jsonb(m),true FROM material_issues m WHERE posted_at IS NOT NULL AND status='cancelled';
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,material_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'return',id,return_date,-total_cost,to_jsonb(m),true FROM material_returns m WHERE posted_at IS NOT NULL AND status IN('posted','cancelled');
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,material_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'return_cancel',id,updated_at::date,total_cost,to_jsonb(m),true FROM material_returns m WHERE posted_at IS NOT NULL AND status='cancelled';
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'receipt',id,receipt_date,total_cost+waste_cost,to_jsonb(m),true FROM production_receipts m WHERE posted_at IS NOT NULL AND status IN('posted','cancelled');
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'receipt_cancel',id,updated_at::date,-total_cost-waste_cost,to_jsonb(m),true FROM production_receipts m WHERE posted_at IS NOT NULL AND status='cancelled';
INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,labor_amount,overhead_amount,source_snapshot,reconstructed)
 SELECT tenant_id,production_order_id,'cost',id,cost_date,CASE WHEN cost_type='labor'THEN amount ELSE 0 END,CASE WHEN cost_type='overhead'THEN amount ELSE 0 END,to_jsonb(m),true FROM production_order_costs m;
CREATE FUNCTION production_capture_cost_event()RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE s text;d date;mat numeric:=0;lab numeric:=0;ovh numeric:=0;alloc numeric:=0;j jsonb;tn uuid;ord uuid;src uuid;
BEGIN
 IF TG_TABLE_NAME='production_order_costs' THEN
  IF TG_OP='UPDATE' THEN
   IF NEW.amount IS DISTINCT FROM OLD.amount OR NEW.cost_type IS DISTINCT FROM OLD.cost_type OR NEW.cost_date IS DISTINCT FROM OLD.cost_date OR NEW.production_order_id IS DISTINCT FROM OLD.production_order_id THEN RAISE EXCEPTION 'Cost history is immutable; reverse the draft cost and create a replacement';END IF;RETURN NEW;
  END IF;
  IF TG_OP='DELETE'THEN j:=to_jsonb(OLD);s:='cost_delete';d:=CURRENT_DATE;lab:=CASE WHEN OLD.cost_type='labor'THEN -OLD.amount ELSE 0 END;ovh:=CASE WHEN OLD.cost_type='overhead'THEN -OLD.amount ELSE 0 END;
  ELSE j:=to_jsonb(NEW);s:='cost';d:=NEW.cost_date;lab:=CASE WHEN NEW.cost_type='labor'THEN NEW.amount ELSE 0 END;ovh:=CASE WHEN NEW.cost_type='overhead'THEN NEW.amount ELSE 0 END;END IF;
 ELSE
  IF NEW.status IS NOT DISTINCT FROM OLD.status THEN RETURN NEW;END IF;
  IF NEW.status='posted'AND OLD.status='draft' THEN
   j:=to_jsonb(NEW);
   IF TG_TABLE_NAME='material_issues'THEN s:='issue';d:=NEW.issue_date;mat:=NEW.total_cost;
   ELSIF TG_TABLE_NAME='material_returns'THEN s:='return';d:=NEW.return_date;mat:=-NEW.total_cost;
   ELSE s:='receipt';d:=NEW.receipt_date;alloc:=NEW.total_cost+NEW.waste_cost;END IF;
  ELSIF NEW.status='cancelled'AND OLD.status='posted'THEN
   j:=to_jsonb(NEW);d:=CURRENT_DATE;
   IF TG_TABLE_NAME='material_issues'THEN s:='issue_cancel';mat:=-OLD.total_cost;
   ELSIF TG_TABLE_NAME='material_returns'THEN s:='return_cancel';mat:=OLD.total_cost;
   ELSE s:='receipt_cancel';alloc:=-OLD.total_cost-OLD.waste_cost;END IF;
  ELSE RETURN NEW;END IF;
 END IF;
 tn:=(j->>'tenant_id')::uuid;ord:=(j->>'production_order_id')::uuid;src:=(j->>'id')::uuid;
 INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,material_amount,labor_amount,overhead_amount,allocated_amount,source_snapshot)VALUES(tn,ord,s,src,d,mat,lab,ovh,alloc,j)ON CONFLICT(tenant_id,source_type,source_id)DO NOTHING;
 IF TG_OP='DELETE'THEN RETURN OLD;ELSE RETURN NEW;END IF;
END $$;
CREATE TRIGGER production_issue_cost_history AFTER UPDATE ON material_issues FOR EACH ROW EXECUTE FUNCTION production_capture_cost_event();
CREATE TRIGGER production_return_cost_history AFTER UPDATE ON material_returns FOR EACH ROW EXECUTE FUNCTION production_capture_cost_event();
CREATE TRIGGER production_receipt_cost_history AFTER UPDATE ON production_receipts FOR EACH ROW EXECUTE FUNCTION production_capture_cost_event();
CREATE TRIGGER production_additional_cost_history AFTER INSERT OR UPDATE OR DELETE ON production_order_costs FOR EACH ROW EXECUTE FUNCTION production_capture_cost_event();
