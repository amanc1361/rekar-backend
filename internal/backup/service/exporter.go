package service

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exporter — صادرکننده‌ی backup برای یک tenant
type Exporter struct {
	db      *pgxpool.Pool
	dataDir string // مثلاً /data/backups
}

func NewExporter(db *pgxpool.Pool, dataDir string) *Exporter {
	return &Exporter{db: db, dataDir: dataDir}
}

// Result حاوی مسیر فایل ذخیره‌شده و متادیتا
type Result struct {
	FilePath      string
	FileSizeBytes int64
	SHA256        string
	TableCounts   map[string]int64
}

// ExportJSON — صادرکردن همه جداول مرتبط با tenant به فرمت JSON+ZIP
func (e *Exporter) ExportJSON(ctx context.Context, tenantID uuid.UUID) (*Result, error) {
	if err := os.MkdirAll(e.dataDir, 0750); err != nil {
		return nil, fmt.Errorf("mkdir dataDir: %w", err)
	}

	filename := fmt.Sprintf("backup_%s_%s_json.zip",
		tenantID.String()[:8], time.Now().UTC().Format("20060102_150405"))
	filePath := filepath.Join(e.dataDir, filename)

	f, err := os.Create(filePath)
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	counts := map[string]int64{}

	// برای هر جدول، یک ورودی JSON در zip
	for _, tbl := range tenantTables() {
		rows, err := e.exportTable(ctx, tbl, tenantID)
		if err != nil {
			return nil, fmt.Errorf("export %s: %w", tbl, err)
		}
		counts[tbl] = int64(len(rows))
		if len(rows) == 0 {
			continue
		}
		data, err := json.Marshal(rows)
		if err != nil {
			return nil, fmt.Errorf("marshal %s: %w", tbl, err)
		}
		w, err := zw.Create(tbl + ".json")
		if err != nil {
			return nil, fmt.Errorf("zip create %s: %w", tbl, err)
		}
		if _, err := w.Write(data); err != nil {
			return nil, fmt.Errorf("zip write %s: %w", tbl, err)
		}
	}

	// metadata.json
	meta := map[string]any{
		"tenant_id":    tenantID.String(),
		"format":       "json",
		"version":      "1",
		"exported_at":  time.Now().UTC().Format(time.RFC3339),
		"table_counts": counts,
	}
	metaData, _ := json.MarshalIndent(meta, "", "  ")
	mw, err := zw.Create("metadata.json")
	if err != nil {
		return nil, err
	}
	_, _ = mw.Write(metaData)

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zip close: %w", err)
	}

	return e.fileResult(filePath, counts)
}

// ExportSQL — صادرکردن با INSERT statements (شبیه pg_dump لایت)
func (e *Exporter) ExportSQL(ctx context.Context, tenantID uuid.UUID) (*Result, error) {
	if err := os.MkdirAll(e.dataDir, 0750); err != nil {
		return nil, fmt.Errorf("mkdir: %w", err)
	}

	filename := fmt.Sprintf("backup_%s_%s_sql.zip",
		tenantID.String()[:8], time.Now().UTC().Format("20060102_150405"))
	filePath := filepath.Join(e.dataDir, filename)

	f, err := os.Create(filePath)
	if err != nil {
		return nil, fmt.Errorf("create: %w", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	counts := map[string]int64{}

	w, err := zw.Create("backup.sql")
	if err != nil {
		return nil, err
	}

	header := fmt.Sprintf("-- Rekar Backup | tenant: %s | %s\n-- Format: SQL v1\n\n",
		tenantID.String(), time.Now().UTC().Format(time.RFC3339))
	_, _ = w.Write([]byte(header))

	for _, tbl := range tenantTables() {
		rows, err := e.exportTable(ctx, tbl, tenantID)
		if err != nil {
			return nil, fmt.Errorf("export %s: %w", tbl, err)
		}
		counts[tbl] = int64(len(rows))
		if len(rows) == 0 {
			continue
		}
		sql, err := rowsToInsertSQL(tbl, rows)
		if err != nil {
			return nil, fmt.Errorf("sql %s: %w", tbl, err)
		}
		_, _ = w.Write([]byte(sql + "\n"))
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zip close: %w", err)
	}

	return e.fileResult(filePath, counts)
}

// exportTable — یک جدول را برای tenantID استخراج می‌کند
func (e *Exporter) exportTable(
	ctx context.Context, table string, tenantID uuid.UUID,
) ([]map[string]any, error) {
	col := tenantColumn(table)
	query := fmt.Sprintf("SELECT * FROM %s WHERE %s = $1", table, col)
	if table == "tax_submission_attempts" {
		query = `SELECT a.* FROM tax_submission_attempts a JOIN tax_submissions s ON s.id=a.submission_id WHERE s.tenant_id=$1`
	}

	rows, err := e.db.Query(ctx, query, tenantID)
	if err != nil {
		// اگه جدول ستون tenant_id نداشت یا اصلاً وجود نداشت، خالی برگردانیم
		msg := err.Error()
		if strings.Contains(msg, "does not exist") &&
			(strings.Contains(msg, "column") || strings.Contains(msg, "relation")) {
			return nil, nil
		}
		return nil, err
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	var result []map[string]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		row := make(map[string]any, len(fields))
		for i, f := range fields {
			row[string(f.Name)] = vals[i]
		}
		result = append(result, row)
	}
	return result, nil
}

// rowsToInsertSQL — تبدیل ردیف‌ها به INSERT statements
func rowsToInsertSQL(table string, rows []map[string]any) (string, error) {
	if len(rows) == 0 {
		return "", nil
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("-- Table: %s (%d rows)\n", table, len(rows)))

	// columns از اولین ردیف
	cols := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		cols = append(cols, k)
	}

	for _, row := range rows {
		vals := make([]string, len(cols))
		for i, c := range cols {
			v := row[c]
			if v == nil {
				vals[i] = "NULL"
			} else {
				s := fmt.Sprintf("%v", v)
				// escape single quotes
				s = strings.ReplaceAll(s, "'", "''")
				vals[i] = "'" + s + "'"
			}
		}
		sb.WriteString(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING;\n",
			table,
			strings.Join(cols, ","),
			strings.Join(vals, ","),
		))
	}
	return sb.String(), nil
}

func (e *Exporter) fileResult(filePath string, counts map[string]int64) (*Result, error) {
	stat, err := os.Stat(filePath)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	buf := new(bytes.Buffer)
	h := sha256.New()
	data, _ := os.ReadFile(filePath)
	h.Write(data)
	_ = buf

	return &Result{
		FilePath:      filePath,
		FileSizeBytes: stat.Size(),
		SHA256:        hex.EncodeToString(h.Sum(nil)),
		TableCounts:   counts,
	}, nil
}

// tenantTables — جداولی که باید backup بشن (با tenant_id)
func tenantTables() []string {
	return []string{
		// accounting
		"fiscal_years",
		"ledger_accounts",
		"journal_entries",
		"journal_lines",
		"journal_entry_templates",
		// inventory
		"warehouses",
		"products",
		"inventory_documents",
		"inventory_document_lines",
		"stock_movements",
		// sales
		"customers",
		"sales_documents",
		"sales_document_lines",
		"sales_payments",
		"suppliers",
		// moadian
		"tax_moadian_settings",
		"tax_item_codes",
		"tax_unit_codes",
		"tax_submissions",
		"tax_submission_attempts",
		"tax_moadian_settings_audit",
		// tenant settings (آخر تا FK مشکل نشه در restore)
		"tenant_settings",
	}
}

// tenantColumn — ستون tenant_id برای هر جدول
func tenantColumn(table string) string {
	return "tenant_id"
}
