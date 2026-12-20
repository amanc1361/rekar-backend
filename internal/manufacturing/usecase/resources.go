package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"strings"
)

func (f *CostFlow) SaveWorkCenter(ctx context.Context, tenantID, userID uuid.UUID, in domain.WorkCenter) (*domain.WorkCenter, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || len(in.Code) > 50 || in.Name == "" || len(in.Name) > 800 || in.DailyMinutes.IsNegative() {
		return nil, bad("INVALID_WORK_CENTER", "کد، نام و ظرفیت غیرمنفی مرکز کاری الزامی است")
	}
	if in.ID == uuid.Nil {
		in.ID = uuid.New()
	}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if in.CostCenterID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cost_centers WHERE tenant_id=$1 AND id=$2 AND center_type='production' AND is_active)`, tenantID, in.CostCenterID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_COST_CENTER", "مرکز هزینه فعال تولیدی همین شرکت را انتخاب کنید")
			}
		}
		ct, err := tx.Exec(ctx, `INSERT INTO production_work_centers(id,tenant_id,code,name,cost_center_id,daily_minutes,is_active)VALUES($1,$2,$3,$4,$5,$6,$7)
   ON CONFLICT(id)DO UPDATE SET code=EXCLUDED.code,name=EXCLUDED.name,cost_center_id=EXCLUDED.cost_center_id,daily_minutes=EXCLUDED.daily_minutes,is_active=EXCLUDED.is_active,updated_at=now()WHERE production_work_centers.tenant_id=EXCLUDED.tenant_id`, in.ID, tenantID, in.Code, in.Name, in.CostCenterID, in.DailyMinutes, in.IsActive)
		if err != nil {
			return uniqueMfgError(err)
		}
		if ct.RowsAffected() == 0 {
			return apperror.New("NOT_FOUND", "مرکز کاری یافت نشد", 404)
		}
		return auditProduction(ctx, tx, tenantID, userID, in.ID, "production_work_center", "saved", nil, in)
	})
	if err != nil {
		return nil, err
	}
	return &in, nil
}
func (f *CostFlow) SaveResource(ctx context.Context, tenantID, userID uuid.UUID, in domain.ProductionResource) (*domain.ProductionResource, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || len(in.Code) > 50 || in.Name == "" || len(in.Name) > 800 {
		return nil, bad("INVALID_RESOURCE", "کد و نام معتبر منبع الزامی است")
	}
	if in.ResourceType != "machine" && in.ResourceType != "equipment" && in.ResourceType != "line" && in.ResourceType != "team" {
		return nil, bad("INVALID_RESOURCE_TYPE", "نوع منبع نامعتبر است")
	}
	if in.ID == uuid.Nil {
		in.ID = uuid.New()
	}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if in.WorkCenterID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_work_centers WHERE tenant_id=$1 AND id=$2 AND is_active)`, tenantID, in.WorkCenterID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_WORK_CENTER", "مرکز کاری فعال همین شرکت را انتخاب کنید")
			}
		}
		ct, err := tx.Exec(ctx, `INSERT INTO production_resources(id,tenant_id,work_center_id,code,name,resource_type,is_active)VALUES($1,$2,$3,$4,$5,$6,$7)
   ON CONFLICT(id)DO UPDATE SET work_center_id=EXCLUDED.work_center_id,code=EXCLUDED.code,name=EXCLUDED.name,resource_type=EXCLUDED.resource_type,is_active=EXCLUDED.is_active,updated_at=now()WHERE production_resources.tenant_id=EXCLUDED.tenant_id`, in.ID, tenantID, in.WorkCenterID, in.Code, in.Name, in.ResourceType, in.IsActive)
		if err != nil {
			return uniqueMfgError(err)
		}
		if ct.RowsAffected() == 0 {
			return apperror.New("NOT_FOUND", "منبع یافت نشد", 404)
		}
		return auditProduction(ctx, tx, tenantID, userID, in.ID, "production_resource", "saved", nil, in)
	})
	if err != nil {
		return nil, err
	}
	return &in, nil
}
func (f *CostFlow) ProductionResources(ctx context.Context, tenantID uuid.UUID) ([]domain.WorkCenter, []domain.ProductionResource, error) {
	centers := []domain.WorkCenter{}
	resources := []domain.ProductionResource{}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(c) FROM production_work_centers c WHERE tenant_id=$1 ORDER BY code LIMIT 1000`, tenantID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			rows.Close()
			return nil, nil, err
		}
		var c domain.WorkCenter
		if err := json.Unmarshal(raw, &c); err != nil {
			rows.Close()
			return nil, nil, err
		}
		centers = append(centers, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	rows, err = f.db.Query(ctx, `SELECT to_jsonb(r) FROM production_resources r WHERE tenant_id=$1 ORDER BY code LIMIT 2000`, tenantID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, nil, err
		}
		var r domain.ProductionResource
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, nil, err
		}
		resources = append(resources, r)
	}
	return centers, resources, rows.Err()
}
