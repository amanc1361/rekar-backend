package usecase

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"strings"
)

func (f *CostFlow) PublishBOM(ctx context.Context, tenantID, userID, bomID uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var published, active, items bool
		err := tx.QueryRow(ctx, `SELECT published_at IS NOT NULL,is_active,(purpose='rework'OR EXISTS(SELECT 1 FROM bom_items WHERE tenant_id=$1 AND bom_id=$2))
   FROM bills_of_materials WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, bomID).Scan(&published, &active, &items)
		if err == pgx.ErrNoRows {
			return apperror.New("BOM_NOT_FOUND", "فرمول ساخت یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if published {
			return nil
		}
		if !active || !items {
			return bad("BOM_NOT_READY", "فرمول فعال با حداقل یک ماده اولیه قابل انتشار است")
		}
		if _, err := tx.Exec(ctx, `UPDATE bills_of_materials SET published_at=now(),published_by=$3,updated_at=now() WHERE tenant_id=$1 AND id=$2`, tenantID, bomID, userID); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenantID, userID, bomID, "bill_of_materials", "published", nil, map[string]bool{"published": true})
	})
}

// ReviseBOM copies a version and its items atomically. The old code remains a
// stable lookup key for existing callers; the new version has its own code.
func (f *CostFlow) ReviseBOM(ctx context.Context, tenantID, userID, bomID uuid.UUID, code, version string) (uuid.UUID, error) {
	id := uuid.New()
	code = strings.TrimSpace(code)
	version = strings.TrimSpace(version)
	if code == "" || len(code) > 50 || version == "" || len(version) > 20 {
		return uuid.Nil, bad("INVALID_VERSION", "کد یکتا و نسخه معتبر را وارد کنید")
	}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		var old uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM bills_of_materials WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, bomID).Scan(&old); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("BOM_NOT_FOUND", "فرمول ساخت یافت نشد", 404)
			}
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO bills_of_materials(id,tenant_id,product_id,code,name,description,version,output_quantity,output_unit,is_default,is_active,notes,revision_of_id,output_variant_id,purpose,minutes_per_unit)
   SELECT $3,tenant_id,product_id,$4,name,description,$5,output_quantity,output_unit,false,true,notes,id,output_variant_id,purpose,minutes_per_unit FROM bills_of_materials WHERE tenant_id=$1 AND id=$2`, tenantID, bomID, id, code, version)
		if err != nil {
			if strings.Contains(err.Error(), "duplicate key") {
				return apperror.New("BOM_CODE_TAKEN", "کد نسخه قبلاً ثبت شده است", 409)
			}
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bom_items(tenant_id,bom_id,component_product_id,quantity,unit,unit_id,wastage_percent,sort_order,notes,component_variant_id)
   SELECT tenant_id,$3,component_product_id,quantity,unit,unit_id,wastage_percent,sort_order,notes,component_variant_id FROM bom_items WHERE tenant_id=$1 AND bom_id=$2`, tenantID, bomID, id); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenantID, userID, id, "bill_of_materials", "revision_created", map[string]any{"revision_of_id": bomID}, map[string]string{"code": code, "version": version})
	})
	return id, err
}
