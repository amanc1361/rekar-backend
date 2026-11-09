package service

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Restorer — ایجاد tenant جدید از روی backup (tenant فعلی دست‌نخورده)
type Restorer struct {
	db *pgxpool.Pool
}

func NewRestorer(db *pgxpool.Pool) *Restorer { return &Restorer{db: db} }

// RestoreResult — اطلاعات tenant جدیدی که از backup ساخته شد
type RestoreResult struct {
	NewTenantID   uuid.UUID
	NewTenantName string
	TableCounts   map[string]int64
	Duration      float64 // seconds
}

// RestoreFromJSON — از یک zip JSON، یک tenant جدید می‌سازد
// new_tenant_name نام شرکت جدید را تعیین می‌کند
func (r *Restorer) RestoreFromJSON(
	ctx context.Context,
	backupFilePath, newTenantName string,
	ownerUserID uuid.UUID,
) (*RestoreResult, error) {
	start := time.Now()

	// خواندن zip
	zr, err := zip.OpenReader(backupFilePath)
	if err != nil {
		return nil, fmt.Errorf("باز کردن فایل backup: %w", err)
	}
	defer zr.Close()

	// خواندن metadata
	var metadata map[string]any
	for _, f := range zr.File {
		if f.Name == "metadata.json" {
			rc, _ := f.Open()
			_ = json.NewDecoder(rc).Decode(&metadata)
			rc.Close()
			break
		}
	}
	if metadata == nil {
		return nil, fmt.Errorf("فایل metadata.json در backup یافت نشد")
	}

	// ساخت tenant جدید در یک transaction
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("شروع transaction: %w", err)
	}
	defer tx.Rollback(ctx) //nolint

	newTenantID := uuid.New()
	_, err = tx.Exec(ctx, `
		INSERT INTO tenants (id, owner_id, name, is_active)
		VALUES ($1, $2, $3, TRUE)`,
		newTenantID, ownerUserID, newTenantName)
	if err != nil {
		return nil, fmt.Errorf("ایجاد tenant جدید: %w", err)
	}

	// اضافه کردن owner به members
	_, err = tx.Exec(ctx, `
		INSERT INTO tenant_members (tenant_id, user_id, role_id)
		SELECT $1, $2, r.id FROM roles r
		WHERE r.tenant_id = $1 AND r.is_default = TRUE AND r.is_owner_role = TRUE
		LIMIT 1`,
		newTenantID, ownerUserID)
	_ = err // ممکن است role هنوز نباشد — trigger بعداً درست می‌کند

	// mapping: old IDs → new IDs (برای هر جدول)
	idMap := map[uuid.UUID]uuid.UUID{}
	idMap[uuid.MustParse(fmt.Sprintf("%v", metadata["tenant_id"]))] = newTenantID

	counts := map[string]int64{}

	// ترتیب import: باید FK ها رعایت بشن
	importOrder := restoreOrder()

	tableFiles := map[string][]map[string]any{}
	for _, f := range zr.File {
		tbl := strings.TrimSuffix(f.Name, ".json")
		if tbl == "metadata" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		var rows []map[string]any
		_ = json.NewDecoder(rc).Decode(&rows)
		rc.Close()
		tableFiles[tbl] = rows
	}

	for _, tbl := range importOrder {
		rows, ok := tableFiles[tbl]
		if !ok || len(rows) == 0 {
			continue
		}
		// ممیزی و آخرین ویرایشگر credential به کاربر مالک مقصد اشاره کنند؛
		// شناسه‌های کاربر محیط مبدأ ممکن است در محیط بازیابی وجود نداشته باشند.
		if tbl == "tax_moadian_settings" {
			for _, row := range rows {
				row["updated_by"] = ownerUserID.String()
			}
		}
		if tbl == "tax_moadian_settings_audit" {
			for _, row := range rows {
				row["user_id"] = ownerUserID.String()
			}
		}
		n, err := r.importTable(ctx, tx, tbl, rows, newTenantID, idMap)
		if err != nil {
			return nil, fmt.Errorf("وارد کردن %s: %w", tbl, err)
		}
		counts[tbl] = n
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return &RestoreResult{
		NewTenantID:   newTenantID,
		NewTenantName: newTenantName,
		TableCounts:   counts,
		Duration:      time.Since(start).Seconds(),
	}, nil
}

// importTable — یک جدول را با tenant_id جدید import می‌کند
func (r *Restorer) importTable(
	ctx context.Context,
	tx pgx.Tx,
	table string,
	rows []map[string]any,
	newTenantID uuid.UUID,
	idMap map[uuid.UUID]uuid.UUID,
) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}

	var n int64
	for _, row := range rows {
		// جایگزینی tenant_id با مقدار جدید
		row["tenant_id"] = newTenantID.String()

		// جایگزینی id با UUID جدید و ذخیره mapping
		if oldIDStr, ok := row["id"].(string); ok {
			if oldID, err := uuid.Parse(oldIDStr); err == nil {
				newID := uuid.New()
				idMap[oldID] = newID
				row["id"] = newID.String()
			}
		}

		// اصلاح FK های داخلی (مثل document_id، journal_entry_id و...)
		for k, v := range row {
			if str, ok := v.(string); ok {
				if parsed, err := uuid.Parse(str); err == nil {
					if newID, found := idMap[parsed]; found {
						row[k] = newID.String()
					}
				}
			}
		}

		cols := make([]string, 0, len(row))
		vals := make([]any, 0, len(row))
		placeholders := make([]string, 0, len(row))
		i := 1
		for k, v := range row {
			cols = append(cols, k)
			vals = append(vals, v)
			placeholders = append(placeholders, fmt.Sprintf("$%d", i))
			i++
		}

		q := fmt.Sprintf(
			"INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING",
			table,
			strings.Join(cols, ","),
			strings.Join(placeholders, ","),
		)
		tag, execErr := tx.Exec(ctx, q, vals...)
		if execErr != nil {
			// اگر ستون ناشناخته بود، row را skip کن
			if strings.Contains(execErr.Error(), "column") {
				continue
			}
			return n, fmt.Errorf("insert into %s: %w", table, execErr)
		}
		n += tag.RowsAffected()
	}
	return n, nil
}

// RestoreFromSQL — از فایل SQL (zip حاوی backup.sql)
func (r *Restorer) RestoreFromSQL(
	ctx context.Context,
	backupFilePath, newTenantName string,
	ownerUserID uuid.UUID,
) (*RestoreResult, error) {
	// برای SQL فعلاً به JSON redirect می‌کنیم
	// در یک پیاده‌سازی کامل‌تر می‌توان statement‌ها را parse کرد
	_ = backupFilePath
	_ = newTenantName
	_ = ownerUserID
	return nil, fmt.Errorf("بازیابی SQL هنوز پشتیبانی نمی‌شود — از فرمت JSON استفاده کنید")
}

func restoreOrder() []string {
	return []string{
		"fiscal_years",
		"ledger_accounts",
		"journal_entry_templates",
		"journal_entries",
		"journal_lines",
		"warehouses",
		"products",
		"inventory_documents",
		"inventory_document_lines",
		"stock_movements",
		"customers",
		"sales_documents",
		"sales_document_lines",
		"sales_payments",
		"suppliers",
		"tax_moadian_settings",
		"tax_item_codes",
		"tax_unit_codes",
		"tax_submissions",
		"tax_submission_attempts",
		"tax_moadian_settings_audit",
		"tenant_settings",
	}
}

func DeleteFile(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
