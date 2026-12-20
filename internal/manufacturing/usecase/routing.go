package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

func ValidateRoutingSteps(steps []domain.RoutingStep) error {
	if len(steps) == 0 || len(steps) > 500 {
		return bad("INVALID_STEPS", "مسیر باید بین یک تا ۵۰۰ مرحله داشته باشد")
	}
	byKey := map[string]domain.RoutingStep{}
	for _, s := range steps {
		if s.Key == "" || len(s.Key) > 50 || strings.TrimSpace(s.Name) == "" || len(s.Name) > 800 {
			return bad("INVALID_STEP", "کد یکتا و نام هر مرحله الزامی است")
		}
		if _, ok := byKey[s.Key]; ok {
			return bad("DUPLICATE_STEP", "کد مرحله در مسیر تکراری است")
		}
		if s.StandardMinutes.IsNegative() {
			return bad("INVALID_TIME", "زمان استاندارد نمی‌تواند منفی باشد")
		}
		if s.ConsumptionScope != "" && s.ConsumptionScope != "order" && s.ConsumptionScope != "operation" {
			return bad("INVALID_CONSUMPTION_SCOPE", "انتساب مصرف مرحله نامعتبر است")
		}
		byKey[s.Key] = s
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(key string) error {
		if state[key] == 1 {
			return bad("ROUTING_CYCLE", "وابستگی مراحل مسیر حلقه دارد")
		}
		if state[key] == 2 {
			return nil
		}
		s, ok := byKey[key]
		if !ok {
			return bad("INVALID_DEPENDENCY", "مرحله وابسته در این مسیر وجود ندارد")
		}
		state[key] = 1
		seen := map[string]bool{}
		for _, dep := range s.DependsOn {
			if seen[dep] {
				return bad("DUPLICATE_DEPENDENCY", "وابستگی یک مرحله تکرار شده است")
			}
			seen[dep] = true
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[key] = 2
		return nil
	}
	for key := range byKey {
		if err := visit(key); err != nil {
			return err
		}
	}
	return nil
}
func uniqueMfgError(err error) error {
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" {
		return apperror.New("DUPLICATE_CODE", "کد یا نسخه قبلاً ثبت شده است", 409)
	}
	return err
}
func routingReferences(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, r *domain.Routing) error {
	var product uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id,name,code FROM products WHERE tenant_id=$1 AND id=$2 AND is_active FOR KEY SHARE`, tenantID, r.ProductID).Scan(&product, &r.ProductName, &r.ProductCode); err != nil {
		if err == pgx.ErrNoRows {
			return bad("INVALID_PRODUCT", "محصول مسیر متعلق به شرکت فعال نیست یا غیرفعال است")
		}
		return err
	}
	for i := range r.Steps {
		s := &r.Steps[i]
		s.QualityTemplate = nil
		if s.QualityTemplateID != nil {
			var raw []byte
			if err := tx.QueryRow(ctx, `SELECT to_jsonb(t) FROM production_quality_templates t WHERE tenant_id=$1 AND id=$2`, tenantID, s.QualityTemplateID).Scan(&raw); err != nil {
				if err == pgx.ErrNoRows {
					return bad("INVALID_QUALITY_TEMPLATE", "چک‌لیست مرحله متعلق به شرکت فعال نیست")
				}
				return err
			}
			var template domain.QualityTemplate
			if err := json.Unmarshal(raw, &template); err != nil {
				return err
			}
			s.QualityTemplate = &template
		}
		s.WorkCenterName = ""
		s.ResourceName = ""
		if s.ConsumptionScope == "" {
			s.ConsumptionScope = "operation"
		}
		if s.DependsOn == nil {
			s.DependsOn = []string{}
		}
		if s.ResourceID != nil {
			var center *uuid.UUID
			err := tx.QueryRow(ctx, `SELECT name,work_center_id FROM production_resources WHERE tenant_id=$1 AND id=$2 AND is_active FOR SHARE`, tenantID, s.ResourceID).Scan(&s.ResourceName, &center)
			if err == pgx.ErrNoRows {
				return bad("INVALID_RESOURCE", "منبع مرحله متعلق به شرکت فعال نیست یا غیرفعال است")
			}
			if err != nil {
				return err
			}
			if center != nil && s.WorkCenterID != nil && *center != *s.WorkCenterID {
				return bad("RESOURCE_CENTER_MISMATCH", "منبع انتخابی به مرکز کاری این مرحله تعلق ندارد")
			}
			if s.WorkCenterID == nil {
				s.WorkCenterID = center
			}
		}
		if s.WorkCenterID != nil {
			if err := tx.QueryRow(ctx, `SELECT name FROM production_work_centers WHERE tenant_id=$1 AND id=$2 AND is_active FOR SHARE`, tenantID, s.WorkCenterID).Scan(&s.WorkCenterName); err != nil {
				if err == pgx.ErrNoRows {
					return bad("INVALID_WORK_CENTER", "مرکز کاری مرحله متعلق به شرکت فعال نیست یا غیرفعال است")
				}
				return err
			}
		}
	}
	return nil
}
func (f *CostFlow) SaveRouting(ctx context.Context, tenantID, userID uuid.UUID, id *uuid.UUID, in domain.Routing) (*domain.Routing, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Version = strings.TrimSpace(in.Version)
	if in.Code == "" || len(in.Code) > 50 || in.Name == "" || len(in.Name) > 800 || in.Version == "" || len(in.Version) > 20 {
		return nil, bad("INVALID_ROUTING", "کد، نام و نسخه معتبر مسیر را وارد کنید")
	}
	for _, date := range []*string{in.ValidFrom, in.ValidTo} {
		if date != nil {
			if _, err := time.Parse("2006-01-02", *date); err != nil {
				return nil, bad("INVALID_DATE", "تاریخ اعتبار باید میلادی با قالب YYYY-MM-DD باشد")
			}
		}
	}
	if in.ValidFrom != nil && in.ValidTo != nil && *in.ValidTo < *in.ValidFrom {
		return nil, bad("INVALID_DATE_RANGE", "پایان اعتبار قبل از شروع اعتبار است")
	}
	if err := ValidateRoutingSteps(in.Steps); err != nil {
		return nil, err
	}
	in.ID = uuid.New()
	in.PublishedAt = nil
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		var before any
		if id != nil {
			var raw []byte
			if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM production_routings r WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&raw); err != nil {
				if err == pgx.ErrNoRows {
					return apperror.New("ROUTING_NOT_FOUND", "مسیر تولید یافت نشد", 404)
				}
				return err
			}
			var old domain.Routing
			if err := json.Unmarshal(raw, &old); err != nil {
				return err
			}
			if old.PublishedAt != nil {
				return apperror.New("ROUTING_PUBLISHED", "نسخه منتشرشده مسیر تغییر نمی‌کند؛ نسخه جدید بسازید", 409)
			}
			if old.ProductID != in.ProductID || old.Code != in.Code || old.Version != in.Version {
				return bad("ROUTING_IDENTITY_FIXED", "محصول، کد و شماره نسخه مسیر را با ساخت نسخه جدید تغییر دهید")
			}
			in.ID = *id
			in.RevisionOfID = old.RevisionOfID
			before = old
		} else if in.RevisionOfID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_routings WHERE tenant_id=$1 AND id=$2 AND code=$3 AND product_id=$4)`, tenantID, in.RevisionOfID, in.Code, in.ProductID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_REVISION_SOURCE", "نسخه مبدأ به همین مسیر و محصول شرکت تعلق ندارد")
			}
		}
		if err := routingReferences(ctx, tx, tenantID, &in); err != nil {
			return err
		}
		steps, err := json.Marshal(in.Steps)
		if err != nil {
			return err
		}
		if id == nil {
			_, err = tx.Exec(ctx, `INSERT INTO production_routings(id,tenant_id,product_id,code,name,version,revision_of_id,steps,valid_from,valid_to,is_active)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, in.ID, tenantID, in.ProductID, in.Code, in.Name, in.Version, in.RevisionOfID, steps, in.ValidFrom, in.ValidTo, in.IsActive)
		} else {
			_, err = tx.Exec(ctx, `UPDATE production_routings SET name=$3,steps=$4,valid_from=$5,valid_to=$6,is_active=$7,updated_at=now() WHERE tenant_id=$1 AND id=$2`, tenantID, in.ID, in.Name, steps, in.ValidFrom, in.ValidTo, in.IsActive)
		}
		if err != nil {
			return uniqueMfgError(err)
		}
		return auditProduction(ctx, tx, tenantID, userID, in.ID, "production_routing", "saved", before, in)
	})
	if err != nil {
		return nil, err
	}
	return &in, nil
}
func (f *CostFlow) GetRouting(ctx context.Context, tenantID, id uuid.UUID) (*domain.Routing, error) {
	var raw []byte
	if err := f.db.QueryRow(ctx, `SELECT to_jsonb(r)||jsonb_build_object('product_name',p.name,'product_code',p.code) FROM production_routings r JOIN products p ON p.id=r.product_id AND p.tenant_id=r.tenant_id WHERE r.tenant_id=$1 AND r.id=$2`, tenantID, id).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperror.New("ROUTING_NOT_FOUND", "مسیر تولید یافت نشد", 404)
		}
		return nil, err
	}
	var r domain.Routing
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	return &r, nil
}
func (f *CostFlow) ListRoutings(ctx context.Context, tenantID uuid.UUID, product *uuid.UUID, search string, page, per int) ([]domain.Routing, int64, error) {
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 50
	}
	search = "%" + strings.TrimSpace(search) + "%"
	var total int64
	if err := f.db.QueryRow(ctx, `SELECT count(*) FROM production_routings WHERE tenant_id=$1 AND ($2::uuid IS NULL OR product_id=$2) AND (code ILIKE $3 OR name ILIKE $3)`, tenantID, product, search).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(r)||jsonb_build_object('product_name',p.name,'product_code',p.code) FROM production_routings r JOIN products p ON p.id=r.product_id AND p.tenant_id=r.tenant_id WHERE r.tenant_id=$1 AND ($2::uuid IS NULL OR r.product_id=$2) AND (r.code ILIKE $3 OR r.name ILIKE $3)ORDER BY r.code,r.created_at DESC,r.id LIMIT $4 OFFSET $5`, tenantID, product, search, per, (page-1)*per)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []domain.Routing{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		var r domain.Routing
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}
func (f *CostFlow) PublishRouting(ctx context.Context, tenantID, userID, id uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM production_routings r WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&raw); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("ROUTING_NOT_FOUND", "مسیر تولید یافت نشد", 404)
			}
			return err
		}
		var r domain.Routing
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if r.PublishedAt != nil {
			return nil
		}
		if !r.IsActive {
			return bad("ROUTING_INACTIVE", "مسیر غیرفعال قابل انتشار نیست")
		}
		if err := ValidateRoutingSteps(r.Steps); err != nil {
			return err
		}
		if err := routingReferences(ctx, tx, tenantID, &r); err != nil {
			return err
		}
		steps, err := json.Marshal(r.Steps)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE production_routings SET published_at=now(),published_by=$3,steps=$4,updated_at=now()WHERE tenant_id=$1 AND id=$2`, tenantID, id, userID, steps); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenantID, userID, id, "production_routing", "published", nil, r)
	})
}
func (f *CostFlow) AssignRouting(ctx context.Context, tenantID, userID, orderID uuid.UUID, routingID *uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		if o.Status != "draft" {
			return bad("ORDER_NOT_EDITABLE", "مسیر فقط روی دستور پیش‌نویس قابل تغییر است")
		}
		if routingID != nil {
			var product uuid.UUID
			var active bool
			if err := tx.QueryRow(ctx, `SELECT product_id,is_active FROM production_routings WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, routingID).Scan(&product, &active); err != nil {
				if err == pgx.ErrNoRows {
					return bad("INVALID_ROUTING", "مسیر انتخابی متعلق به شرکت فعال نیست")
				}
				return err
			}
			if product != o.ProductID || !active {
				return bad("ROUTING_PRODUCT_MISMATCH", "مسیر باید فعال و متعلق به محصول دستور باشد")
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_orders SET routing_id=$3,updated_at=now()WHERE tenant_id=$1 AND id=$2`, tenantID, orderID, routingID); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenantID, userID, orderID, "production_order", "routing_assigned", nil, map[string]any{"routing_id": routingID})
	})
}

// Freeze at approval; instantiate operations at release, all in the order tx.
func freezeOrderRouting(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, o *orderHead, target domain.ProductionOrderStatus) error {
	var routingID *uuid.UUID
	var snapshot []byte
	if err := tx.QueryRow(ctx, `SELECT routing_id,routing_snapshot FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenantID, o.ID).Scan(&routingID, &snapshot); err != nil {
		return err
	}
	if routingID == nil {
		return nil
	}
	if len(snapshot) == 0 {
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(r) FROM production_routings r WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, routingID).Scan(&snapshot); err != nil {
			return err
		}
		var r domain.Routing
		if err := json.Unmarshal(snapshot, &r); err != nil {
			return err
		}
		today := time.Now().UTC().Format("2006-01-02")
		if !r.IsActive || r.PublishedAt == nil || r.ProductID != o.ProductID {
			return bad("ROUTING_NOT_PUBLISHED", "مسیر فعال و منتشرشده همین محصول را انتخاب کنید")
		}
		if r.ValidFrom != nil && *r.ValidFrom > today || r.ValidTo != nil && *r.ValidTo < today {
			return bad("ROUTING_EXPIRED", "نسخه مسیر در تاریخ تثبیت معتبر نیست")
		}
		if err := ValidateRoutingSteps(r.Steps); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE production_orders SET routing_snapshot=$3,routing_snapshot_at=now()WHERE tenant_id=$1 AND id=$2`, tenantID, o.ID, snapshot); err != nil {
			return err
		}
	}
	if target == domain.OrderStatusReleased || target == domain.OrderStatusInProgress {
		var r domain.Routing
		if err := json.Unmarshal(snapshot, &r); err != nil {
			return err
		}
		for i, s := range r.Steps {
			raw, err := json.Marshal(s)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO production_operations(tenant_id,production_order_id,step_key,sequence,specification)VALUES($1,$2,$3,$4,$5)ON CONFLICT(tenant_id,production_order_id,step_key)DO NOTHING`, tenantID, o.ID, s.Key, i+1, raw); err != nil {
				return err
			}
		}
	}
	return nil
}
