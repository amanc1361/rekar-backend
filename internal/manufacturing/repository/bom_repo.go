package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type BOMRepo struct{ db *pgxpool.Pool }

func NewBOMRepo(db *pgxpool.Pool) *BOMRepo { return &BOMRepo{db: db} }

const bomSelectColumns = `b.id, b.tenant_id, b.product_id, b.code, b.name, COALESCE(b.description,''),
	b.version, b.output_quantity, b.output_unit, b.is_default, b.is_active, COALESCE(b.notes,''),
	b.created_at, b.updated_at, p.code, p.name, b.published_at, b.published_by, b.revision_of_id,b.output_variant_id,b.purpose,b.minutes_per_unit`

func scanBOM(row pgx.Row) (*domain.BillOfMaterials, error) {
	b := &domain.BillOfMaterials{}
	err := row.Scan(
		&b.ID, &b.TenantID, &b.ProductID, &b.Code, &b.Name, &b.Description,
		&b.Version, &b.OutputQuantity, &b.OutputUnit, &b.IsDefault, &b.IsActive, &b.Notes,
		&b.CreatedAt, &b.UpdatedAt, &b.ProductCode, &b.ProductName, &b.PublishedAt, &b.PublishedBy, &b.RevisionOfID, &b.OutputVariantID, &b.Purpose, &b.MinutesPerUnit,
	)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// requireProducts — محصول و همه‌ی مواد اولیه باید کالای همین شرکت باشند (نه شناسه‌ی گونه یا شناسه‌ی نامعتبر)؛
// بدون این بررسی فرمول با شناسه‌ی نامعتبر درج می‌شد و چون خواندنش به products وصل است «یافت نشد» می‌داد.
func requireProducts(ctx context.Context, tx pgx.Tx, b *domain.BillOfMaterials, items []*domain.BOMItem) error {
	seen := map[uuid.UUID]bool{b.ProductID: true}
	ids := []uuid.UUID{b.ProductID}
	for _, it := range items {
		if !seen[it.ComponentProductID] {
			seen[it.ComponentProductID] = true
			ids = append(ids, it.ComponentProductID)
		}
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE tenant_id = $1 AND id = ANY($2)`, b.TenantID, ids).Scan(&n); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if n != len(ids) {
		return apperror.New("INVALID_PRODUCT", "محصول یا یکی از مواد اولیه در فهرست کالاها یافت نشد", 400)
	}
	for _, ref := range []struct {
		product uuid.UUID
		variant *uuid.UUID
	}{{b.ProductID, b.OutputVariantID}} {
		if err := requireVariant(ctx, tx, b.TenantID, ref.product, ref.variant); err != nil {
			return err
		}
	}
	for _, it := range items {
		if err := requireVariant(ctx, tx, b.TenantID, it.ComponentProductID, it.ComponentVariantID); err != nil {
			return err
		}
		if it.UnitID == nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM product_units WHERE product_id = $1 AND unit_id = $2 AND is_active)
		                              OR EXISTS (SELECT 1 FROM products WHERE id = $1 AND base_unit_id = $2)`, it.ComponentProductID, *it.UnitID).Scan(&ok); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if !ok {
			return apperror.New("INVALID_UNIT", "واحد یکی از مواد اولیه از واحدهای تعریف‌شده‌ی آن کالا نیست", 400)
		}
	}
	return nil
}

func (r *BOMRepo) Create(ctx context.Context, b *domain.BillOfMaterials, items []*domain.BOMItem) error {
	if b.Purpose == "" {
		b.Purpose = "production"
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := requireProducts(ctx, tx, b, items); err != nil {
		return err
	}
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO bills_of_materials
		(id, tenant_id, product_id, code, name, description, version,
		 output_quantity, output_unit, is_default, is_active, notes,output_variant_id,purpose,minutes_per_unit)
		VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10,$11,NULLIF($12,''),$13,$14,$15)`,
		b.ID, b.TenantID, b.ProductID, b.Code, b.Name, b.Description, b.Version,
		b.OutputQuantity, b.OutputUnit, b.IsDefault, b.IsActive, b.Notes, b.OutputVariantID, b.Purpose, b.MinutesPerUnit,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("BOM_CODE_TAKEN", "این کد BOM قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}

	for _, it := range items {
		if it.ID == uuid.Nil {
			it.ID = uuid.New()
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO bom_items
			(id, tenant_id, bom_id, component_product_id, quantity, unit, wastage_percent, sort_order, notes, unit_id,component_variant_id)
			VALUES ($1,$2,$3,$4,$5,COALESCE((SELECT name FROM units WHERE id = $10), $6),$7,$8,NULLIF($9,''),$10,$11)`,
			it.ID, b.TenantID, b.ID, it.ComponentProductID, it.Quantity, it.Unit,
			it.WastagePercent, it.SortOrder, it.Notes, it.UnitID, it.ComponentVariantID,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	return tx.Commit(ctx)
}

func (r *BOMRepo) Update(ctx context.Context, b *domain.BillOfMaterials, items []*domain.BOMItem) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var published bool
	if err := tx.QueryRow(ctx, `SELECT published_at IS NOT NULL FROM bills_of_materials WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, b.TenantID, b.ID).Scan(&published); err != nil {
		return err
	}
	if published {
		return apperror.New("BOM_PUBLISHED", "نسخه منتشرشده قابل ویرایش نیست؛ نسخه جدید بسازید", 409)
	}
	if err := requireProducts(ctx, tx, b, items); err != nil {
		return err
	}
	ct, err := tx.Exec(ctx, `
		UPDATE bills_of_materials SET
			name = $3, description = NULLIF($4,''), version = $5,
			output_quantity = $6, output_unit = $7, is_default = $8,
			is_active = $9, notes = NULLIF($10,''),output_variant_id=$11, minutes_per_unit=$12, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2`,
		b.TenantID, b.ID, b.Name, b.Description, b.Version,
		b.OutputQuantity, b.OutputUnit, b.IsDefault,
		b.IsActive, b.Notes, b.OutputVariantID, b.MinutesPerUnit,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("BOM_NOT_FOUND", "فرمول ساخت یافت نشد", 404)
	}

	// حذف اقلام قبلی + درج جدید (ساده‌ترین روش)
	_, err = tx.Exec(ctx, `DELETE FROM bom_items WHERE tenant_id = $1 AND bom_id = $2`, b.TenantID, b.ID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	for _, it := range items {
		if it.ID == uuid.Nil {
			it.ID = uuid.New()
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO bom_items
			(id, tenant_id, bom_id, component_product_id, quantity, unit, wastage_percent, sort_order, notes, unit_id,component_variant_id)
			VALUES ($1,$2,$3,$4,$5,COALESCE((SELECT name FROM units WHERE id = $10), $6),$7,$8,NULLIF($9,''),$10,$11)`,
			it.ID, b.TenantID, b.ID, it.ComponentProductID, it.Quantity, it.Unit,
			it.WastagePercent, it.SortOrder, it.Notes, it.UnitID, it.ComponentVariantID,
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	return tx.Commit(ctx)
}

func (r *BOMRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var published bool
	if err := tx.QueryRow(ctx, `SELECT published_at IS NOT NULL FROM bills_of_materials WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&published); err != nil {
		if err == pgx.ErrNoRows {
			return apperror.New("BOM_NOT_FOUND", "فرمول ساخت یافت نشد", 404)
		}
		return err
	}
	if published {
		return apperror.New("BOM_PUBLISHED", "نسخه منتشرشده قابل حذف نیست", 409)
	}
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND bom_id=$2) OR EXISTS(SELECT 1 FROM bills_of_materials WHERE tenant_id=$1 AND revision_of_id=$2)`, tenantID, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return apperror.New("BOM_IN_USE", "این فرمول در دستور یا نسخه دیگری استفاده شده و قابل حذف نیست", 409)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM bills_of_materials WHERE tenant_id=$1 AND id=$2`, tenantID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *BOMRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.BillOfMaterials, error) {
	b, err := scanBOM(r.db.QueryRow(ctx, `
		SELECT `+bomSelectColumns+`
		FROM bills_of_materials b
		JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE b.tenant_id = $1 AND b.id = $2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("BOM_NOT_FOUND", "فرمول ساخت یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// خواندن اقلام
	rows, err := r.db.Query(ctx, `
		SELECT bi.id, bi.tenant_id, bi.bom_id, bi.component_product_id, bi.quantity,
		       COALESCE(u.name, NULLIF(bi.unit, ''), bu.name, ''), bi.unit_id, COALESCE(pu.conversion_factor, 1), COALESCE(bu.name, bi.unit, ''),
		       bi.wastage_percent, bi.sort_order, COALESCE(bi.notes,''), bi.created_at,
		       p.code, p.name, p.product_type,bi.component_variant_id
		FROM bom_items bi
		JOIN products p ON p.id = bi.component_product_id AND p.tenant_id = bi.tenant_id
		LEFT JOIN units u ON u.id = bi.unit_id
		LEFT JOIN units bu ON bu.id = p.base_unit_id
		LEFT JOIN product_units pu ON pu.product_id = bi.component_product_id AND pu.unit_id = bi.unit_id
		WHERE bi.bom_id = $1 AND bi.tenant_id = $2
		ORDER BY bi.sort_order, bi.created_at`, id, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	b.Items = make([]*domain.BOMItem, 0)
	for rows.Next() {
		it := &domain.BOMItem{}
		if err := rows.Scan(
			&it.ID, &it.TenantID, &it.BOMID, &it.ComponentProductID, &it.Quantity, &it.Unit, &it.UnitID, &it.Factor, &it.BaseUnit,
			&it.WastagePercent, &it.SortOrder, &it.Notes, &it.CreatedAt,
			&it.ComponentCode, &it.ComponentName, &it.ComponentType, &it.ComponentVariantID,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		b.Items = append(b.Items, it)
	}
	return b, nil
}

func (r *BOMRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.BillOfMaterials, error) {
	b, err := scanBOM(r.db.QueryRow(ctx, `
		SELECT `+bomSelectColumns+`
		FROM bills_of_materials b
		JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE b.tenant_id = $1 AND b.code = $2`, tenantID, code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil // not found — برای GetByCode، nil بهتر از خطا
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

func (r *BOMRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.BOMListFilter) ([]*domain.BillOfMaterials, int64, error) {
	args := []any{tenantID}
	conds := []string{"b.tenant_id = $1"}
	if filter.ProductID != nil {
		args = append(args, *filter.ProductID)
		conds = append(conds, "b.product_id = $"+itoa(len(args)))
	}
	if filter.IsActive != nil {
		args = append(args, *filter.IsActive)
		conds = append(conds, "b.is_active = $"+itoa(len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(b.code ILIKE $"+i+" OR b.name ILIKE $"+i+" OR p.name ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM bills_of_materials b JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id WHERE `+where, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 200 {
		per = 50
	}
	args = append(args, per, (page-1)*per)
	q := `SELECT ` + bomSelectColumns + `
		FROM bills_of_materials b JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE ` + where + `
		ORDER BY b.created_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.BillOfMaterials, 0)
	for rows.Next() {
		b, err := scanBOM(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, b)
	}
	return out, total, nil
}

func (r *BOMRepo) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.BillOfMaterials, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+bomSelectColumns+`
		FROM bills_of_materials b JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE b.tenant_id = $1 AND b.product_id = $2 AND b.is_active = TRUE
		ORDER BY b.is_default DESC, b.version DESC`, tenantID, productID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.BillOfMaterials, 0)
	for rows.Next() {
		b, err := scanBOM(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *BOMRepo) GetDefaultForProduct(ctx context.Context, tenantID, productID uuid.UUID) (*domain.BillOfMaterials, error) {
	b, err := scanBOM(r.db.QueryRow(ctx, `
		SELECT `+bomSelectColumns+`
		FROM bills_of_materials b JOIN products p ON p.id = b.product_id AND p.tenant_id = b.tenant_id
		WHERE b.tenant_id = $1 AND b.product_id = $2 AND b.is_default = TRUE AND b.is_active = TRUE
		LIMIT 1`, tenantID, productID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return b, nil
}

// helper
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := []byte{}
	for n := i; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}
	return string(digits)
}

func requireVariant(ctx context.Context, tx pgx.Tx, tenantID, productID uuid.UUID, variantID *uuid.UUID) error {
	if variantID == nil {
		return nil
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_variants WHERE tenant_id=$1 AND product_id=$2 AND id=$3 AND is_active)`, tenantID, productID, variantID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return apperror.New("INVALID_VARIANT", "گونه به کالای انتخابی این شرکت تعلق ندارد", 400)
	}
	return nil
}
