package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
	"strings"
)

func ValidateQualityCriteria(criteria []domain.QualityCriterion) error {
	if len(criteria) == 0 || len(criteria) > 100 {
		return bad("INVALID_CRITERIA", "چک‌لیست باید یک تا ۱۰۰ معیار داشته باشد")
	}
	seen := map[string]bool{}
	for _, c := range criteria {
		if strings.TrimSpace(c.Key) == "" || len(c.Key) > 50 || seen[c.Key] || strings.TrimSpace(c.Name) == "" || len(c.Name) > 200 {
			return bad("INVALID_CRITERION", "هر معیار به کد یکتا و نام نیاز دارد")
		}
		seen[c.Key] = true
		switch c.Type {
		case "number":
			if c.Minimum != nil && c.Maximum != nil && c.Minimum.GreaterThan(*c.Maximum) {
				return bad("INVALID_RANGE", "حداقل معیار بیشتر از حداکثر است")
			}
		case "text", "boolean":
		case "choice":
			if len(c.Options) < 2 || len(c.Options) > 50 || len(c.AcceptedValues) == 0 {
				return bad("INVALID_OPTIONS", "گزینه‌ها و گزینه‌های قابل قبول را مشخص کنید")
			}
			options := map[string]bool{}
			for _, v := range c.Options {
				if strings.TrimSpace(v) == "" || options[v] || len(v) > 200 {
					return bad("INVALID_OPTIONS", "گزینه خالی یا تکراری مجاز نیست")
				}
				options[v] = true
			}
			for _, v := range c.AcceptedValues {
				if !options[v] {
					return bad("INVALID_OPTIONS", "گزینه قابل قبول در فهرست نیست")
				}
			}
		default:
			return bad("INVALID_CRITERION_TYPE", "نوع معیار معتبر نیست")
		}
	}
	return nil
}
func EvaluateQuality(t domain.QualityTemplate, measurements []domain.QualityMeasurement) (string, error) {
	if err := ValidateQualityCriteria(t.Criteria); err != nil {
		return "", err
	}
	if len(measurements) != len(t.Criteria) {
		return "", bad("MEASUREMENTS_REQUIRED", "نتیجه همه معیارها را وارد کنید")
	}
	values := map[string]domain.QualityMeasurement{}
	for _, m := range measurements {
		if _, exists := values[m.Key]; exists || len(m.Value) > 2000 {
			return "", bad("INVALID_MEASUREMENT", "نتیجه تکراری یا بیش از حد طولانی است")
		}
		values[m.Key] = m
	}
	result := "pass"
	for _, c := range t.Criteria {
		m, ok := values[c.Key]
		if !ok || strings.TrimSpace(m.Value) == "" {
			return "", bad("MEASUREMENTS_REQUIRED", "نتیجه معیار «"+c.Name+"» الزامی است")
		}
		accepted := true
		switch c.Type {
		case "number":
			v, err := decimal.NewFromString(m.Value)
			if err != nil || len(m.Value) > 100 {
				return "", bad("INVALID_MEASUREMENT", "مقدار عددی «"+c.Name+"» معتبر نیست")
			}
			accepted = (c.Minimum == nil || !v.LessThan(*c.Minimum)) && (c.Maximum == nil || !v.GreaterThan(*c.Maximum))
		case "boolean":
			if m.Value != "true" && m.Value != "false" {
				return "", bad("INVALID_MEASUREMENT", "نتیجه قبول یا رد را انتخاب کنید")
			}
			accepted = m.Value == "true"
		case "choice":
			valid := false
			for _, v := range c.Options {
				if v == m.Value {
					valid = true
				}
			}
			if !valid {
				return "", bad("INVALID_MEASUREMENT", "گزینه ثبت‌شده در چک‌لیست نیست")
			}
			accepted = false
			for _, v := range c.AcceptedValues {
				if v == m.Value {
					accepted = true
				}
			}
		case "text":
			if m.Accepted == nil {
				return "", bad("INVALID_MEASUREMENT", "ارزیابی بازرس برای معیار متنی الزامی است")
			}
			accepted = *m.Accepted
		}
		if !accepted {
			result = "fail"
		}
	}
	return result, nil
}
func (f *CostFlow) CreateQualityTemplate(ctx context.Context, tenant, user uuid.UUID, in domain.QualityTemplate) (*domain.QualityTemplate, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Version = strings.TrimSpace(in.Version)
	if in.Code == "" || len(in.Code) > 50 || in.Name == "" || len(in.Name) > 200 || in.Version == "" || len(in.Version) > 20 {
		return nil, bad("INVALID_QUALITY_TEMPLATE", "کد، نام و نسخه چک‌لیست الزامی است")
	}
	if err := ValidateQualityCriteria(in.Criteria); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in.Criteria)
	if err != nil {
		return nil, err
	}
	err = f.inTx(ctx, func(tx pgx.Tx) error {
		// Insert only: a revision is a new row with the same code and another version.
		err := tx.QueryRow(ctx, `INSERT INTO production_quality_templates(tenant_id,code,name,version,criteria,created_by)VALUES($1,$2,$3,$4,$5,$6)ON CONFLICT(tenant_id,code,version)DO NOTHING RETURNING id`, tenant, in.Code, in.Name, in.Version, raw, user).Scan(&in.ID)
		if err == pgx.ErrNoRows {
			return apperror.New("QUALITY_VERSION_EXISTS", "این نسخه قبلاً ثبت شده؛ نسخه جدیدی انتخاب کنید", 409)
		}
		if err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, in.ID, "production_quality_template", "created", nil, in)
	})
	return &in, err
}
func (f *CostFlow) ListQualityTemplates(ctx context.Context, tenant uuid.UUID, page int) ([]domain.QualityTemplate, int64, error) {
	if page < 1 {
		page = 1
	}
	var count int64
	if err := f.db.QueryRow(ctx, `SELECT count(*)FROM production_quality_templates WHERE tenant_id=$1`, tenant).Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(t)FROM production_quality_templates t WHERE tenant_id=$1 ORDER BY code,created_at DESC,id LIMIT 50 OFFSET $2`, tenant, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []domain.QualityTemplate{}
	for rows.Next() {
		var raw []byte
		var v domain.QualityTemplate
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, count, rows.Err()
}
func qualityTarget(ctx context.Context, tx pgx.Tx, tenant, order, target uuid.UUID, kind string) ([]byte, error) {
	var raw []byte
	var err error
	switch kind {
	case "material":
		err = tx.QueryRow(ctx, `SELECT jsonb_build_object('items',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'product_id',product_id,'variant_id',variant_id,'quantity',quantity,'unit_id',unit_id,'batch_id',batch_id,'serials',serials)ORDER BY id)FROM material_issue_items WHERE issue_id=i.id),'[]'::jsonb),'warehouse_id',warehouse_id)FROM material_issues i WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 AND status<>'cancelled'`, tenant, order, target).Scan(&raw)
	case "operation":
		err = tx.QueryRow(ctx, `SELECT jsonb_build_object('good',good_quantity,'defective',defective_quantity,'scrap',scrap_quantity,'labor',labor_minutes,'machine',machine_minutes)FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenant, order, target).Scan(&raw)
	case "receipt":
		err = tx.QueryRow(ctx, `SELECT jsonb_build_object('output_kind',output_kind,'defect_type',defect_type,'defect_reason',defect_reason,'quantity',quantity,'wasted_quantity',wasted_quantity,'variant_id',variant_id,'batch_number',batch_number,'serials',serials,'production_date',production_date,'expiration_date',expiration_date,'warehouse_id',warehouse_id)FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 AND status<>'cancelled'`, tenant, order, target).Scan(&raw)
	default:
		return nil, bad("INVALID_QUALITY_TARGET", "بازرسی باید به مصرف مواد، عملیات یا رسید مرتبط باشد")
	}
	if err == pgx.ErrNoRows {
		return nil, apperror.New("QUALITY_TARGET_NOT_FOUND", "مرجع بازرسی در این دستور یافت نشد", 404)
	}
	return raw, err
}
func (f *CostFlow) RecordQuality(ctx context.Context, tenant, user, order uuid.UUID, in domain.QualityInput) (uuid.UUID, error) {
	var id uuid.UUID
	in.RequestKey = strings.TrimSpace(in.RequestKey)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.RequestKey == "" || len(in.RequestKey) > 200 || len(in.Notes) > 4000 {
		return id, bad("INVALID_QUALITY_INPUT", "کلید یکتای درخواست و توضیح حداکثر ۴۰۰۰ حرفی لازم است")
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return id, err
	}
	err = f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		var equal bool
		err = tx.QueryRow(ctx, `SELECT id,payload=$4::jsonb FROM production_quality_inspections WHERE tenant_id=$1 AND production_order_id=$2 AND request_key=$3`, tenant, order, in.RequestKey, payload).Scan(&id, &equal)
		if err == nil {
			if !equal {
				return apperror.New("IDEMPOTENCY_CONFLICT", "این کلید بازرسی قبلاً با داده دیگری ثبت شده است", 409)
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if o.Status == "closed" || o.Status == "cancelled" {
			return bad("ORDER_CLOSED", "دستور بسته یا لغوشده بازرسی جدید نمی‌پذیرد")
		}
		target, err := qualityTarget(ctx, tx, tenant, order, in.TargetID, in.TargetType)
		if err != nil {
			return err
		}
		var templateRaw []byte
		err = tx.QueryRow(ctx, `SELECT to_jsonb(t)FROM production_quality_templates t WHERE tenant_id=$1 AND id=$2`, tenant, in.TemplateID).Scan(&templateRaw)
		if err == pgx.ErrNoRows {
			return bad("INVALID_QUALITY_TEMPLATE", "چک‌لیست متعلق به شرکت فعال نیست")
		}
		if err != nil {
			return err
		}
		var template domain.QualityTemplate
		if err := json.Unmarshal(templateRaw, &template); err != nil {
			return err
		}
		result, err := EvaluateQuality(template, in.Measurements)
		if err != nil {
			return err
		}
		if result == "pass" {
			if in.Disposition != "accept" {
				return bad("INVALID_DISPOSITION", "نتیجه قبول باید با تعیین تکلیف قبول ثبت شود")
			}
		} else {
			if in.Disposition != "rework" && in.Disposition != "scrap" && in.Disposition != "review" {
				return bad("INVALID_DISPOSITION", "برای نتیجه رد، دوباره‌کاری، ضایعات یا بررسی بیشتر انتخاب کنید")
			}
			if in.Notes == "" {
				return bad("REASON_REQUIRED", "علت رد را وارد کنید")
			}
		}
		var previous *uuid.UUID
		err = tx.QueryRow(ctx, `SELECT q.id FROM production_quality_inspections q WHERE tenant_id=$1 AND production_order_id=$2 AND target_type=$3 AND target_id=$4 AND NOT EXISTS(SELECT 1 FROM production_quality_inspections n WHERE n.tenant_id=q.tenant_id AND n.supersedes_id=q.id)ORDER BY inspected_at DESC,id DESC LIMIT 1`, tenant, order, in.TargetType, in.TargetID).Scan(&previous)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}
		if previous != nil && (in.SupersedesID == nil || *previous != *in.SupersedesID) {
			return bad("QUALITY_SUPERSESSION_REQUIRED", "بازرسی قبلی را به عنوان مرجع اصلاح انتخاب کنید")
		}
		if in.SupersedesID != nil && (previous == nil || *previous != *in.SupersedesID || in.Notes == "") {
			return bad("INVALID_QUALITY_SUPERSESSION", "اصلاح باید به آخرین بازرسی همین مرجع اشاره کند و علت داشته باشد")
		}
		measures, err := json.Marshal(in.Measurements)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO production_quality_inspections(tenant_id,production_order_id,template_id,template_snapshot,target_type,target_id,target_snapshot,request_key,payload,measurements,result,disposition,notes,inspector_id,supersedes_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)RETURNING id`, tenant, order, in.TemplateID, templateRaw, in.TargetType, in.TargetID, target, in.RequestKey, payload, measures, result, in.Disposition, in.Notes, user, in.SupersedesID).Scan(&id)
		if err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_quality_inspection", "recorded", nil, in)
	})
	return id, err
}
func (f *CostFlow) ApproveQuality(ctx context.Context, tenant, user, order, id uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		var kind string
		var target uuid.UUID
		var approved *uuid.UUID
		var raw []byte
		var superseded bool
		err = tx.QueryRow(ctx, `SELECT target_type,target_id,target_snapshot,approved_by,EXISTS(SELECT 1 FROM production_quality_inspections n WHERE n.tenant_id=q.tenant_id AND n.supersedes_id=q.id)FROM production_quality_inspections q WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenant, order, id).Scan(&kind, &target, &raw, &approved, &superseded)
		if err == pgx.ErrNoRows {
			return apperror.New("NOT_FOUND", "بازرسی یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if approved != nil {
			return nil
		}
		if superseded {
			return bad("QUALITY_SUPERSEDED", "بازرسی با رویداد جدید اصلاح شده است")
		}
		if o.Status == "closed" || o.Status == "cancelled" {
			return bad("ORDER_CLOSED", "دستور بسته یا لغوشده است")
		}
		current, err := qualityTarget(ctx, tx, tenant, order, target, kind)
		if err != nil {
			return err
		}
		var equal bool
		if err := tx.QueryRow(ctx, `SELECT $1::jsonb=$2::jsonb`, raw, current).Scan(&equal); err != nil {
			return err
		}
		if !equal {
			return bad("QUALITY_TARGET_CHANGED", "مرجع پس از بازرسی تغییر کرده؛ بازرسی اصلاحی ثبت کنید")
		}
		if _, err := tx.Exec(ctx, `UPDATE production_quality_inspections SET approved_by=$4,approved_at=now()WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenant, order, id, user); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_quality_inspection", "approved", nil, map[string]any{"approved_by": user})
	})
}
func (f *CostFlow) ListQuality(ctx context.Context, tenant, order uuid.UUID, page int) ([]domain.QualityInspection, int64, error) {
	if page < 1 {
		page = 1
	}
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	var count int64
	if err := f.db.QueryRow(ctx, `SELECT count(*)FROM production_quality_inspections WHERE tenant_id=$1 AND production_order_id=$2`, tenant, order).Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(q)||jsonb_build_object('superseded',EXISTS(SELECT 1 FROM production_quality_inspections n WHERE n.tenant_id=q.tenant_id AND n.supersedes_id=q.id))FROM production_quality_inspections q WHERE tenant_id=$1 AND production_order_id=$2 ORDER BY inspected_at DESC,id DESC LIMIT 50 OFFSET $3`, tenant, order, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []domain.QualityInspection{}
	for rows.Next() {
		var raw []byte
		var v domain.QualityInspection
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, count, rows.Err()
}

// Latest, approved inspection gates its own target. Optional QC never invents stock quarantine.
func validateTargetQuality(ctx context.Context, tx pgx.Tx, tenant, order, target uuid.UUID, kind string, required *uuid.UUID, allowDefective ...string) error {
	var snapshot []byte
	var result, disposition string
	var approved *uuid.UUID
	var template uuid.UUID
	err := tx.QueryRow(ctx, `SELECT target_snapshot,result,approved_by,template_id,disposition FROM production_quality_inspections q WHERE tenant_id=$1 AND production_order_id=$2 AND target_type=$3 AND target_id=$4 AND NOT EXISTS(SELECT 1 FROM production_quality_inspections n WHERE n.tenant_id=q.tenant_id AND n.supersedes_id=q.id)ORDER BY inspected_at DESC,id DESC LIMIT 1`, tenant, order, kind, target).Scan(&snapshot, &result, &approved, &template, &disposition)
	if err == pgx.ErrNoRows {
		if required == nil {
			return nil
		}
		return bad("QUALITY_REQUIRED", "بازرسی کیفیت این مرحله الزامی است")
	}
	if err != nil {
		return err
	}
	if required != nil && template != *required {
		return bad("QUALITY_TEMPLATE_MISMATCH", "بازرسی باید با نسخه چک‌لیست تثبیت‌شده انجام شود")
	}
	if approved == nil || (result != "pass" && !(len(allowDefective) > 0 && allowDefective[0] != "" && disposition == allowDefective[0])) {
		return bad("QUALITY_PENDING", "آخرین بازرسی مرجع هنوز قبول و تأیید نشده است")
	}
	current, err := qualityTarget(ctx, tx, tenant, order, target, kind)
	if err != nil {
		return err
	}
	var equal bool
	if err := tx.QueryRow(ctx, `SELECT $1::jsonb=$2::jsonb`, snapshot, current).Scan(&equal); err != nil {
		return err
	}
	if !equal {
		return bad("QUALITY_TARGET_CHANGED", "داده مرجع بعد از بازرسی تغییر کرده است")
	}
	return nil
}

type QualityTargetOption struct {
	ID         uuid.UUID  `json:"id"`
	Type       string     `json:"type"`
	Label      string     `json:"label"`
	TemplateID *uuid.UUID `json:"template_id"`
}

func (f *CostFlow) QualityTargets(ctx context.Context, tenant, order uuid.UUID) ([]QualityTargetOption, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	rows, err := f.db.Query(ctx, `SELECT id,'material',issue_no,NULL::uuid FROM material_issues WHERE tenant_id=$1 AND production_order_id=$2 AND status<>'cancelled'
 UNION ALL SELECT id,'receipt',receipt_no,NULL::uuid FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND status<>'cancelled'
 UNION ALL SELECT id,'operation',specification->>'name',NULLIF(specification->>'quality_template_id','')::uuid FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 ORDER BY 2,3,1`, tenant, order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QualityTargetOption{}
	for rows.Next() {
		var v QualityTargetOption
		if err := rows.Scan(&v.ID, &v.Type, &v.Label, &v.TemplateID); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

type OutputSummary struct {
	Healthy     decimal.Decimal `json:"healthy"`
	Defective   decimal.Decimal `json:"defective"`
	Reworkable  decimal.Decimal `json:"reworkable"`
	Irreparable decimal.Decimal `json:"irreparable"`
	Scrap       decimal.Decimal `json:"scrap"`
}

func (f *CostFlow) OutputSummary(ctx context.Context, tenant, order uuid.UUID) (*OutputSummary, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	out := &OutputSummary{}
	err := f.db.QueryRow(ctx, `SELECT COALESCE(SUM(quantity)FILTER(WHERE output_kind='healthy'),0),COALESCE(SUM(CASE WHEN output_kind='defective' THEN quantity ELSE defective_quantity END),0),COALESCE(SUM(CASE WHEN defect_type='reworkable' THEN CASE WHEN output_kind='defective' THEN quantity ELSE defective_quantity END ELSE 0 END),0),COALESCE(SUM(CASE WHEN defect_type='irreparable' THEN CASE WHEN output_kind='defective' THEN quantity ELSE defective_quantity END ELSE 0 END),0),COALESCE(SUM(wasted_quantity),0)FROM production_receipts r LEFT JOIN production_order_outputs x ON x.id=r.order_output_id WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.status='posted'AND(x.id IS NULL OR x.role='main')`, tenant, order).Scan(&out.Healthy, &out.Defective, &out.Reworkable, &out.Irreparable, &out.Scrap)
	return out, err
}
