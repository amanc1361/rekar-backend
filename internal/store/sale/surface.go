package sale

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/shopspring/decimal"
)

// UnitGroupArea — گروه واحد سطحی (units.unit_group)؛ تشخیص بر اساس گروه واحد، نه نام واحد
const UnitGroupArea = "area"

// QuantityScale — دقت مقدار ردیف (numeric(20,4) در فاکتور و Inventory)
const QuantityScale = 4

// SurfaceQuantity — مقدار ردیف سطحی = طول × عرض × تعداد، گرد به دقت مقدار
func SurfaceQuantity(length, width decimal.Decimal, count ...decimal.Decimal) decimal.Decimal {
	pieces := decimal.NewFromInt(1)
	if len(count) > 0 {
		pieces = count[0]
	}
	return length.Mul(width).Mul(pieces).Round(QuantityScale)
}

// applySurface — ردیف کالای فروش با واحد سطحی: طول و عرض الزامی و مقدار را سرور حساب می‌کند (به مقدار ارسالی اعتماد نمی‌شود)؛
// سایر ردیف‌ها: ابعاد پاک می‌شود تا هیچ اثری بر محاسبه نداشته باشد. یک Query برای گروه واحد همه‌ی ردیف‌ها.
func applySurface(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, lines []invoicing.LineInput) error {
	var variants []uuid.UUID
	var units []uuid.UUID
	for _, l := range lines {
		if l.LineType == invoicing.LineGoods && l.VariantID != nil {
			variants = append(variants, *l.VariantID)
			u := uuid.Nil
			if l.UnitID != nil {
				u = *l.UnitID
			}
			units = append(units, u)
		}
	}
	group := map[[2]uuid.UUID]string{}
	if len(variants) > 0 {
		// واحد ردیف (یا واحد اصلی کالا وقتی واحد مشخص نیست)
		rows, err := tx.Query(ctx, `
			SELECT x.v, x.u, COALESCE(u.unit_group::text, '')
			  FROM unnest($2::uuid[], $3::uuid[]) AS x(v, u)
			  JOIN product_variants pv ON pv.id = x.v AND pv.tenant_id = $1
			  JOIN products p ON p.id = pv.product_id
			  LEFT JOIN units u ON u.id = CASE WHEN x.u = '00000000-0000-0000-0000-000000000000' THEN p.base_unit_id ELSE x.u END`,
			tenantID, variants, units)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v, u uuid.UUID
			var g string
			if err := rows.Scan(&v, &u, &g); err != nil {
				rows.Close()
				return err
			}
			group[[2]uuid.UUID{v, u}] = g
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	for i := range lines {
		l := &lines[i]
		surface := false
		if l.LineType == invoicing.LineGoods && l.VariantID != nil {
			u := uuid.Nil
			if l.UnitID != nil {
				u = *l.UnitID
			}
			surface = group[[2]uuid.UUID{*l.VariantID, u}] == UnitGroupArea
		}
		if !surface {
			l.Length, l.Width, l.PieceCount = nil, nil, nil
			continue
		}
		if l.Length == nil || l.Width == nil || !l.Length.IsPositive() || !l.Width.IsPositive() {
			return invoicing.RuleErr("SURFACE_DIMENSIONS_REQUIRED", fmt.Sprintf("ردیف %d: برای واحد سطحی، طول و عرض بزرگ‌تر از صفر را وارد کنید", i+1))
		}
		if l.PieceCount == nil {
			one := decimal.NewFromInt(1)
			l.PieceCount = &one
		}
		if !l.PieceCount.IsPositive() || !l.PieceCount.Equal(l.PieceCount.Truncate(0)) {
			return invoicing.RuleErr("SURFACE_COUNT_INVALID", fmt.Sprintf("ردیف %d: تعداد کالای سطحی باید عدد صحیح بزرگ‌تر از صفر باشد", i+1))
		}
		ln, wd := l.Length.Round(QuantityScale), l.Width.Round(QuantityScale)
		l.Length, l.Width = &ln, &wd
		l.Quantity = SurfaceQuantity(ln, wd, *l.PieceCount)
		if !l.Quantity.IsPositive() {
			return invoicing.RuleErr("SURFACE_QUANTITY_ZERO", fmt.Sprintf("ردیف %d: حاصل طول × عرض × تعداد در دقت مقدار صفر است", i+1))
		}
	}
	return nil
}

// saveDimensions — ابعاد ردیف‌های سطحی همراه ردیف (پس از درج ردیف‌ها، در همان تراکنش)
func saveDimensions(ctx context.Context, tx pgx.Tx, invoiceID uuid.UUID, r *invoicing.Resolved) error {
	b := &pgx.Batch{}
	for i, l := range r.Lines {
		if l.In.Length != nil && l.In.Width != nil {
			b.Queue(`UPDATE sale_invoice_lines SET length = $3, width = $4, piece_count = $5 WHERE invoice_id = $1 AND line_no = $2`, invoiceID, i+1, *l.In.Length, *l.In.Width, l.In.PieceCount)
		}
	}
	if b.Len() == 0 {
		return nil
	}
	return tx.SendBatch(ctx, b).Close()
}

// loadDimensions — گروه واحد ردیف‌های کالا و ابعاد ردیف‌های سطحی (یک Query) برای نمایش، ویرایش، کپی و چاپ
func loadDimensions(ctx context.Context, db *pgxpool.Pool, invoiceID uuid.UUID, lines []invoicing.Line) error {
	rows, err := db.Query(ctx, `
		SELECT l.line_no, COALESCE(u.unit_group::text, ''), l.length, l.width, l.piece_count
		  FROM sale_invoice_lines l
		  JOIN product_variants pv ON pv.id = l.variant_id
		  JOIN products p ON p.id = pv.product_id
		  LEFT JOIN units u ON u.id = COALESCE(l.unit_id, p.base_unit_id)
		 WHERE l.invoice_id = $1 AND l.line_type = 'goods'`, invoiceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var no int
		var g string
		var ln, wd, count *decimal.Decimal
		if err := rows.Scan(&no, &g, &ln, &wd, &count); err != nil {
			return err
		}
		for i := range lines {
			if lines[i].LineNo == no {
				lines[i].UnitGroup, lines[i].Length, lines[i].Width, lines[i].PieceCount = g, ln, wd, count
			}
		}
	}
	return rows.Err()
}
