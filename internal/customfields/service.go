// Package customfields — فیلدهای اختصاصی اسناد فروشگاه: تعریف (برای هر شرکت و نوع سند) و مقدار (برای هر سند).
// مقدارها جدا از جدول‌های سند نگه داشته می‌شوند تا سرویس‌های فروش/خرید/برگشت بی‌تغییر بمانند.
package customfields

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// جدول هر نوع سند (بررسی وجود سند در همان شرکت)
var docTables = map[string]string{
	"sale": "sale_invoices", "purchase": "purchase_invoices", "proforma": "proforma_invoices",
	"sale_return": "sale_returns", "purchase_return": "purchase_returns",
}

type Def struct {
	ID        uuid.UUID `json:"id"`
	DocType   string    `json:"doc_type"`
	Label     string    `json:"label"`
	FieldType string    `json:"field_type"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
}

type DefInput struct {
	DocType   string `json:"doc_type"`
	Label     string `json:"label"`
	FieldType string `json:"field_type"`
	SortOrder int    `json:"sort_order"`
	IsActive  *bool  `json:"is_active"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func (in *DefInput) validate() error {
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" || len([]rune(in.Label)) > 60 {
		return bad("INVALID_LABEL", "عنوان فیلد الزامی است (حداکثر ۶۰ نویسه)")
	}
	if docTables[in.DocType] == "" {
		return bad("INVALID_DOC_TYPE", "نوع سند نامعتبر است")
	}
	if in.FieldType == "" {
		in.FieldType = "text"
	}
	if in.FieldType != "text" && in.FieldType != "number" && in.FieldType != "date" {
		return bad("INVALID_TYPE", "نوع فیلد نامعتبر است")
	}
	return nil
}

func (s *Service) ListDefs(ctx context.Context, tenantID uuid.UUID, docType string) ([]*Def, error) {
	rows, err := s.db.Query(ctx, `SELECT id, doc_type, label, field_type, sort_order, is_active FROM custom_field_defs
	      WHERE tenant_id = $1 AND ($2::text = '' OR doc_type = $2::text) ORDER BY doc_type, sort_order, created_at`, tenantID, docType)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Def{}
	for rows.Next() {
		d := &Def{}
		if err := rows.Scan(&d.ID, &d.DocType, &d.Label, &d.FieldType, &d.SortOrder, &d.IsActive); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) SaveDef(ctx context.Context, tenantID uuid.UUID, id *uuid.UUID, in DefInput) (uuid.UUID, error) {
	if err := in.validate(); err != nil {
		return uuid.Nil, err
	}
	active := in.IsActive == nil || *in.IsActive
	if id == nil {
		var nid uuid.UUID
		err := s.db.QueryRow(ctx, `INSERT INTO custom_field_defs (tenant_id, doc_type, label, field_type, sort_order, is_active)
		      VALUES ($1, $2::text, $3, $4::text, $5, $6) RETURNING id`, tenantID, in.DocType, in.Label, in.FieldType, in.SortOrder, active).Scan(&nid)
		if err != nil {
			return uuid.Nil, apperror.ErrInternal.Wrap(err)
		}
		return nid, nil
	}
	tag, err := s.db.Exec(ctx, `UPDATE custom_field_defs SET label = $3, field_type = $4::text, sort_order = $5, is_active = $6
	      WHERE tenant_id = $1 AND id = $2`, tenantID, *id, in.Label, in.FieldType, in.SortOrder, active)
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return uuid.Nil, apperror.New("NOT_FOUND", "فیلد یافت نشد", 404)
	}
	return *id, nil
}

func (s *Service) DeleteDef(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM custom_field_defs WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("NOT_FOUND", "فیلد یافت نشد", 404)
	}
	return nil
}

func (s *Service) docExists(ctx context.Context, tenantID uuid.UUID, docType string, docID uuid.UUID) error {
	table := docTables[docType]
	if table == "" {
		return bad("INVALID_DOC_TYPE", "نوع سند نامعتبر است")
	}
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+pgx.Identifier{table}.Sanitize()+` WHERE tenant_id = $1 AND id = $2)`, tenantID, docID).Scan(&ok); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !ok {
		return apperror.New("NOT_FOUND", "سند یافت نشد", 404)
	}
	return nil
}

// Values — مقدارهای فیلدهای یک سند: {شناسه‌ی فیلد: مقدار}
func (s *Service) Values(ctx context.Context, tenantID uuid.UUID, docType string, docID uuid.UUID) (map[string]string, error) {
	if err := s.docExists(ctx, tenantID, docType, docID); err != nil {
		return nil, err
	}
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT vals FROM document_custom_values WHERE tenant_id = $1 AND doc_type = $2 AND doc_id = $3`, tenantID, docType, docID).Scan(&raw)
	out := map[string]string{}
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	_ = json.Unmarshal(raw, &out)
	return out, nil
}

// SaveValues — فقط فیلدهای تعریف‌شده‌ی همین شرکت و نوع سند ذخیره می‌شوند؛ مقدار خالی حذف می‌شود
func (s *Service) SaveValues(ctx context.Context, tenantID uuid.UUID, docType string, docID uuid.UUID, vals map[string]string) error {
	return s.saveValues(ctx, tenantID, docType, docID, vals, uuid.Nil)
}

// Create-only users may initialize their own document once, with safe retries.
// Changing existing values requires the document's update permission.
func (s *Service) SaveInitialValues(ctx context.Context, tenantID uuid.UUID, docType string, docID, userID uuid.UUID, vals map[string]string) error {
	if userID == uuid.Nil {
		return apperror.New("PERMISSION_DENIED", "اجازه‌ی تغییر این سند را ندارید", 403)
	}
	return s.saveValues(ctx, tenantID, docType, docID, vals, userID)
}

func (s *Service) saveValues(ctx context.Context, tenantID uuid.UUID, docType string, docID uuid.UUID, vals map[string]string, initialBy uuid.UUID) error {
	if err := s.docExists(ctx, tenantID, docType, docID); err != nil {
		return err
	}
	defs, err := s.ListDefs(ctx, tenantID, docType)
	if err != nil {
		return err
	}
	clean := map[string]string{}
	for _, d := range defs {
		if v := strings.TrimSpace(vals[d.ID.String()]); v != "" {
			if len([]rune(v)) > 500 {
				return bad("VALUE_TOO_LONG", "مقدار «"+d.Label+"» بیش از حد طولانی است")
			}
			clean[d.ID.String()] = v
		}
	}
	b, _ := json.Marshal(clean)
	if initialBy != uuid.Nil {
		tag, err := s.db.Exec(ctx, `INSERT INTO document_custom_values (tenant_id, doc_type, doc_id, vals)
   SELECT $1, $2, $3, $4::jsonb WHERE EXISTS (SELECT 1 FROM `+pgx.Identifier{docTables[docType]}.Sanitize()+` WHERE tenant_id = $1 AND id = $3 AND created_by = $5)
   ON CONFLICT (tenant_id, doc_type, doc_id) DO UPDATE SET vals = document_custom_values.vals
   WHERE document_custom_values.vals = EXCLUDED.vals`, tenantID, docType, docID, string(b), initialBy)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if tag.RowsAffected() == 0 {
			return apperror.New("PERMISSION_DENIED", "تغییر فیلدهای سند نیازمند مجوز ویرایش است", 403)
		}
		return nil
	}
	_, err = s.db.Exec(ctx, `INSERT INTO document_custom_values (tenant_id, doc_type, doc_id, vals) VALUES ($1, $2, $3, $4::jsonb)
	      ON CONFLICT (tenant_id, doc_type, doc_id) DO UPDATE SET vals = EXCLUDED.vals, updated_at = NOW()`, tenantID, docType, docID, string(b))
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
