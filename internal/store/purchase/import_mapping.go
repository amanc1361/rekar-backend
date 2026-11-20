package purchase

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/store/invoicing"
)

var importTaxCode = regexp.MustCompile("^[0-9]{13}$")

// Only link a confirmed catalog entry to an item resolved by this invoice's tenant.
func saveImportMappings(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, lines []invoicing.ResolvedLine, mappings []TaxMapping) error {
	if len(mappings) == 0 {
		return nil
	}
	if len(mappings) > len(lines) {
		return invoicing.RuleErr("INVALID_TAX_ROWS", "تعداد شناسه‌ها از تعداد ردیف‌ها بیشتر است")
	}
	y, m, d := jalali.FromGregorian(time.Now())
	for _, candidate := range mappings {
		if candidate.LineIndex < 0 || candidate.LineIndex >= len(lines) || !importTaxCode.MatchString(candidate.ItemCode) {
			return invoicing.RuleErr("INVALID_TAX_ROW", "ردیف یا شناسه مالیاتی نامعتبر است")
		}
		row := lines[candidate.LineIndex]
		item := row.In.VariantID
		if row.In.LineType == LineService {
			item = row.In.ServiceID
		}
		if item == nil {
			return invoicing.RuleErr("INVALID_TAX_ROW", "قلم ردیف مشخص نیست")
		}
		var active bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM tax_official_units WHERE code=$1 AND is_active)", candidate.UnitCode).Scan(&active); err != nil {
			return err
		}
		if !active {
			return invoicing.RuleErr("INVALID_TAX_UNIT", "واحد رسمی فعال را انتخاب کنید")
		}
		var valid, inserted bool
		err := tx.QueryRow(ctx, `WITH official AS (
			SELECT code, description, vat_rate, run_date FROM tax_official_items
			WHERE code=$4 AND present_in_latest AND run_date<=$5 AND (expiration_date IS NULL OR expiration_date>=$5)
			ORDER BY run_date DESC LIMIT 1
		), saved AS (
			INSERT INTO tax_item_codes(tenant_id,item_type,item_id,tax_item_code,official_description,official_vat_rate,official_run_date,verified_at,verification_source)
			SELECT $1,$2,$3,code,description,vat_rate,run_date,NOW(),'official_catalog' FROM official
			ON CONFLICT (tenant_id,item_type,item_id) DO NOTHING RETURNING 1
		) SELECT EXISTS(SELECT 1 FROM official), EXISTS(SELECT 1 FROM saved)`, tenant, row.In.LineType, item, candidate.ItemCode, y*10000+m*100+d).Scan(&valid, &inserted)
		if err != nil {
			return err
		}
		if !valid {
			return invoicing.RuleErr("INACTIVE_TAX_CODE", "شناسه در کاتالوگ جاری فعال نیست")
		}
		if !inserted {
			var existing string
			err = tx.QueryRow(ctx, "SELECT tax_item_code FROM tax_item_codes WHERE tenant_id=$1 AND item_type=$2 AND item_id=$3", tenant, row.In.LineType, item).Scan(&existing)
			if errors.Is(err, pgx.ErrNoRows) {
				return invoicing.RuleErr("INACTIVE_TAX_CODE", "شناسه در کاتالوگ جاری فعال نیست")
			}
			if err != nil {
				return err
			}
			if existing != candidate.ItemCode {
				return invoicing.RuleErr("TAX_CODE_CONFLICT", "شناسه ثبت‌شده برای «"+row.Name+"» متفاوت است؛ پیشنهاد ثبت شناسه را بردارید")
			}
		}
		_, err = tx.Exec(ctx, "INSERT INTO tax_unit_codes(tenant_id,unit_name,unit_code) VALUES ($1,$2,$3) ON CONFLICT (tenant_id,unit_name) DO NOTHING", tenant, row.Unit, candidate.UnitCode)
		if err != nil {
			return err
		}
		var stored string
		if err = tx.QueryRow(ctx, "SELECT unit_code FROM tax_unit_codes WHERE tenant_id=$1 AND unit_name=$2", tenant, row.Unit).Scan(&stored); err != nil {
			return err
		}
		if stored != candidate.UnitCode {
			return invoicing.RuleErr("TAX_UNIT_CONFLICT", "برای واحد «"+row.Unit+"» کد رسمی دیگری ثبت شده است")
		}
	}
	return nil
}
