package transactions

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ═══════════════════════════════════════════════════════════════════════
// مدیریت انواع عملیات و نگاشت حسابداری (پنل پلتفرم)
// ═══════════════════════════════════════════════════════════════════════

var codeRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

// ListTypes — انواع با کد نوع سند حسابداری و «استفاده‌شده»
func (s *Service) ListTypes(ctx context.Context, dir *domain.Direction, activeOnly bool) ([]*domain.TransactionType, error) {
	rows, err := s.db.Query(ctx, `
		SELECT t.id, t.code, t.title, t.direction, t.accounting_document_type_id, COALESCE(d.code, ''), t.requires_accounting,
		       t.requires_counterparty, t.requires_project, t.is_active, t.sort_order,
		       EXISTS (SELECT 1 FROM inventory_transactions x WHERE x.transaction_type_id = t.id),
		       t.requires_destination_warehouse, t.paired_receipt_type_id, t.is_system, t.requires_cost_center
		  FROM inventory_transaction_types t LEFT JOIN posting_document_types d ON d.id = t.accounting_document_type_id
		 WHERE ($1::inv_direction IS NULL OR t.direction = $1) AND (NOT $2 OR (t.is_active AND NOT t.is_system))
		 ORDER BY t.direction, t.sort_order, t.title`, dir, activeOnly)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []*domain.TransactionType{}
	for rows.Next() {
		t := &domain.TransactionType{}
		if err := rows.Scan(&t.ID, &t.Code, &t.Title, &t.Direction, &t.AccountingDocumentTypeID, &t.AccountingDocumentCode, &t.RequiresAccounting,
			&t.RequiresCounterparty, &t.RequiresProject, &t.IsActive, &t.SortOrder, &t.InUse,
			&t.RequiresDestinationWarehouse, &t.PairedReceiptTypeID, &t.IsSystem, &t.RequiresCostCenter); err != nil {
			return nil, wrap(err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveType — ساخت (id = Nil) یا ویرایش. کد و جهتِ نوعِ استفاده‌شده تغییرناپذیرند.
// با تغییر نوع سند حسابداری، نگاشت‌هایی که در قرارداد تازه نیستند برداشته می‌شوند.
func (s *Service) SaveType(ctx context.Context, t *domain.TransactionType) (*domain.TransactionType, error) {
	t.Code, t.Title = strings.TrimSpace(t.Code), strings.TrimSpace(t.Title)
	switch {
	case !codeRE.MatchString(t.Code):
		return nil, bad("INVALID_CODE", "کد باید با حرف لاتین بزرگ شروع شود و فقط A-Z، ارقام و _ داشته باشد")
	case t.Title == "":
		return nil, bad("TITLE_REQUIRED", "عنوان الزامی است")
	case t.Direction != domain.DirectionReceipt && t.Direction != domain.DirectionIssue:
		return nil, bad("INVALID_DIRECTION", "جهت باید رسید یا حواله باشد")
	case t.RequiresAccounting && t.AccountingDocumentTypeID == nil:
		return nil, bad("ACCOUNTING_TYPE_REQUIRED", "برای نوعی که ثبت حسابداری دارد، نوع سند حسابداری را انتخاب کنید")
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if t.AccountingDocumentTypeID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM posting_document_types WHERE id = $1)`, *t.AccountingDocumentTypeID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return bad("INVALID_ACCOUNTING_TYPE", "نوع سند حسابداری یافت نشد")
			}
		}
		if t.ID == uuid.Nil {
			return tx.QueryRow(ctx, `
				INSERT INTO inventory_transaction_types (code, title, direction, accounting_document_type_id, requires_accounting,
				       requires_counterparty, requires_project, is_active, sort_order, requires_cost_center)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`, t.Code, t.Title, t.Direction, t.AccountingDocumentTypeID,
				t.RequiresAccounting, t.RequiresCounterparty, t.RequiresProject, t.IsActive, t.SortOrder, t.RequiresCostCenter).Scan(&t.ID)
		}
		var code string
		var dir domain.Direction
		var inUse bool
		err := tx.QueryRow(ctx, `SELECT code, direction, EXISTS (SELECT 1 FROM inventory_transactions WHERE transaction_type_id = $1)
		                         FROM inventory_transaction_types WHERE id = $1 FOR UPDATE`, t.ID).Scan(&code, &dir, &inUse)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("TYPE_NOT_FOUND", "نوع عملیات یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if inUse && code != t.Code {
			return apperror.New("CODE_IMMUTABLE", "این نوع در سند استفاده شده؛ کد آن تغییرناپذیر است", 409)
		}
		if inUse && dir != t.Direction {
			return apperror.New("DIRECTION_IMMUTABLE", "این نوع در سند استفاده شده؛ جهت آن تغییرناپذیر است", 409)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inventory_transaction_types SET code = $2, title = $3, direction = $4, accounting_document_type_id = $5,
			       requires_accounting = $6, requires_counterparty = $7, requires_project = $8, is_active = $9, sort_order = $10,
			       requires_cost_center = $11, updated_at = NOW()
			 WHERE id = $1`, t.ID, t.Code, t.Title, t.Direction, t.AccountingDocumentTypeID, t.RequiresAccounting,
			t.RequiresCounterparty, t.RequiresProject, t.IsActive, t.SortOrder, t.RequiresCostCenter); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			DELETE FROM inventory_accounting_mappings m WHERE m.transaction_type_id = $1
			   AND NOT EXISTS (SELECT 1 FROM posting_contract_fields c WHERE c.document_type_id = $2 AND c.field_id = m.posting_field_id)`,
			t.ID, t.AccountingDocumentTypeID)
		return err
	})
	if err != nil {
		if strings.Contains(err.Error(), "inventory_transaction_types_code_key") {
			return nil, apperror.New("DUPLICATE_CODE", "این کد قبلاً استفاده شده است", 409)
		}
		return nil, wrap(err)
	}
	return t, nil
}

// MappingField — یک فیلد قرارداد نوع سند حسابداری و منبع مقدارش
type MappingField struct {
	FieldID     uuid.UUID           `json:"field_id"`
	Key         string              `json:"key"`
	Title       string              `json:"title"`
	FieldType   string              `json:"field_type"` // amount | detail
	Required    bool                `json:"required"`
	ValueSource *domain.ValueSource `json:"value_source"` // nil = نگاشت نشده
}

// MappingView — قرارداد حسابداری نوع، با نگاشت فعلی هر فیلد
func (s *Service) MappingView(ctx context.Context, typeID uuid.UUID) ([]MappingField, error) {
	rows, err := s.db.Query(ctx, `
		SELECT f.id, f.key, f.title, f.field_type, c.is_required, m.value_source
		  FROM inventory_transaction_types t
		  JOIN posting_contract_fields c ON c.document_type_id = t.accounting_document_type_id
		  JOIN posting_field_definitions f ON f.id = c.field_id
		  LEFT JOIN inventory_accounting_mappings m ON m.transaction_type_id = t.id AND m.posting_field_id = f.id AND m.is_active
		 WHERE t.id = $1 ORDER BY c.sequence`, typeID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []MappingField{}
	for rows.Next() {
		var m MappingField
		if err := rows.Scan(&m.FieldID, &m.Key, &m.Title, &m.FieldType, &m.Required, &m.ValueSource); err != nil {
			return nil, wrap(err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SaveMappings — نگاشت کامل یک نوع. فیلد باید در قرارداد باشد و منبع با نوع
// فیلد سازگار (مبلغ ← منبع مبلغ؛ تفصیلی ← منبع تفصیلی).
func (s *Service) SaveMappings(ctx context.Context, typeID uuid.UUID, in map[uuid.UUID]domain.ValueSource) error {
	fields, err := s.MappingView(ctx, typeID)
	if err != nil {
		return err
	}
	byID := map[uuid.UUID]MappingField{}
	for _, f := range fields {
		byID[f.FieldID] = f
	}
	for fid, src := range in {
		f, ok := byID[fid]
		if !ok {
			return bad("FIELD_NOT_IN_CONTRACT", "این فیلد در قرارداد نوع سند حسابداری نیست")
		}
		if !src.Valid() {
			return bad("INVALID_VALUE_SOURCE", "منبع مقدار نامعتبر است")
		}
		if (f.FieldType == "amount") != src.IsAmount() {
			return bad("SOURCE_TYPE_MISMATCH", "منبع «"+string(src)+"» با نوع فیلد «"+f.Title+"» سازگار نیست")
		}
	}
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM inventory_accounting_mappings WHERE transaction_type_id = $1`, typeID); err != nil {
			return err
		}
		b := &pgx.Batch{}
		for fid, src := range in {
			b.Queue(`INSERT INTO inventory_accounting_mappings (transaction_type_id, posting_field_id, value_source) VALUES ($1, $2, $3)`, typeID, fid, src)
		}
		return tx.SendBatch(ctx, b).Close()
	}))
}
