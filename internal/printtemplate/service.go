// Package printtemplate — قالب‌های چاپ شخصی‌سازی‌شده (قالب‌ساز بلوکی) برای اسناد فروشگاه.
// محتوای قالب برای این بسته مات است (JSON): نمایش و صفحه‌بندی با موتور چاپ فرانت؛ این‌جا فقط نگهداری، اعتبارسنجی پایه و
// قاعده‌ی «یک قالب پیش‌فرض برای هر نوع سند و کاغذ».
package printtemplate

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const maxConfigBytes = 1 << 20 // ۱ مگابایت (شامل تصویر مهر/امضای فشرده)

var docTypes = map[string]bool{"sale": true, "purchase": true, "proforma": true, "sale_return": true, "purchase_return": true}
var papers = map[string]bool{"a4": true, "a5": true, "receipt": true}

type Template struct {
	ID        uuid.UUID       `json:"id"`
	DocType   string          `json:"doc_type"`
	Paper     string          `json:"paper"`
	Name      string          `json:"name"`
	Config    json.RawMessage `json:"config"`
	IsDefault bool            `json:"is_default"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type Input struct {
	DocType string          `json:"doc_type"`
	Paper   string          `json:"paper"`
	Name    string          `json:"name"`
	Config  json.RawMessage `json:"config"`
}

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func (in *Input) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 100 {
		return bad("INVALID_NAME", "نام قالب الزامی است (حداکثر ۱۰۰ نویسه)")
	}
	if !docTypes[in.DocType] {
		return bad("INVALID_DOC_TYPE", "نوع سند نامعتبر است")
	}
	if !papers[in.Paper] {
		return bad("INVALID_PAPER", "اندازه‌ی کاغذ نامعتبر است")
	}
	if len(in.Config) == 0 || len(in.Config) > maxConfigBytes {
		return bad("INVALID_CONFIG", "محتوای قالب خالی یا بیش از حد بزرگ است (تصویرها را کوچک‌تر کنید)")
	}
	if !validConfig(in.Config) {
		return bad("INVALID_CONFIG", "محتوای قالب نامعتبر است")
	}
	return nil
}

const cols = `id, doc_type, paper, name, config, is_default, updated_at`

func scan(row pgx.Row) (*Template, error) {
	t := &Template{}
	err := row.Scan(&t.ID, &t.DocType, &t.Paper, &t.Name, &t.Config, &t.IsDefault, &t.UpdatedAt)
	return t, err
}

// List — قالب‌های شرکت (اختیاری: یک نوع سند)
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, docType string) ([]*Template, error) {
	rows, err := s.db.Query(ctx, `SELECT `+cols+` FROM print_templates WHERE tenant_id = $1 AND ($2::text = '' OR doc_type = $2::text)
	                               ORDER BY doc_type, paper, is_default DESC, name`, tenantID, docType)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Template{}
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (*Template, error) {
	t, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+` FROM print_templates WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "قالب یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

// Create — نخستین قالب هر نوع سند/کاغذ خودکار پیش‌فرض می‌شود
func (s *Service) Create(ctx context.Context, tenantID, userID uuid.UUID, in Input) (*Template, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := lockTemplates(ctx, tx, tenantID); err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO print_templates (tenant_id, doc_type, paper, name, config, is_default, created_by)
	      VALUES ($1, $2::text, $3::text, $4, $5::jsonb, NOT EXISTS (SELECT 1 FROM print_templates WHERE tenant_id = $1 AND doc_type = $2::text AND paper = $3::text AND is_default), $6)
	      RETURNING id`, tenantID, in.DocType, in.Paper, in.Name, string(in.Config), userID).Scan(&id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// Update — نام و محتوا (نوع سند و کاغذ قالب ثابت است)
func (s *Service) Update(ctx context.Context, tenantID, id uuid.UUID, in Input) (*Template, error) {
	cur, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	in.DocType, in.Paper = cur.DocType, cur.Paper
	if err := in.validate(); err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(ctx, `UPDATE print_templates SET name = $3, config = $4::jsonb, updated_at = NOW() WHERE tenant_id = $1 AND id = $2`,
		tenantID, id, in.Name, string(in.Config)); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// SetDefault — همین قالب پیش‌فرض نوع سند/کاغذ خودش می‌شود (در یک تراکنش)
func (s *Service) SetDefault(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := lockTemplates(ctx, tx, tenantID); err != nil {
		return err
	}
	cur, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM print_templates WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("NOT_FOUND", "قالب یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if _, err := tx.Exec(ctx, `UPDATE print_templates SET is_default = FALSE WHERE tenant_id = $1 AND doc_type = $2 AND paper = $3 AND is_default`,
		tenantID, cur.DocType, cur.Paper); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE print_templates SET is_default = TRUE, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return tx.Commit(ctx)
}

// Delete — اگر قالب پیش‌فرض بود، تازه‌ترین قالب دیگر همان نوع/کاغذ پیش‌فرض می‌شود
func (s *Service) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := lockTemplates(ctx, tx, tenantID); err != nil {
		return err
	}
	cur, err := scan(tx.QueryRow(ctx, `SELECT `+cols+` FROM print_templates WHERE tenant_id = $1 AND id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("NOT_FOUND", "قالب یافت نشد", 404)
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM print_templates WHERE tenant_id = $1 AND id = $2`, tenantID, id); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cur.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE print_templates SET is_default = TRUE WHERE id = (SELECT id FROM print_templates
		      WHERE tenant_id = $1 AND doc_type = $2 AND paper = $3 ORDER BY updated_at DESC LIMIT 1)`, tenantID, cur.DocType, cur.Paper); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

// Lock the parent row: all default changes for a tenant share the same lock,
// including creation when no template row exists yet.
func lockTemplates(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) error {
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tenants WHERE id = $1 FOR UPDATE`, tenantID).Scan(&id); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// VariantAttributes exposes only print-column choices inside the current tenant.
type VariantAttribute struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	SampleValues []string  `json:"sample_values"`
}

func (s *Service) VariantAttributes(ctx context.Context, tenantID uuid.UUID) ([]VariantAttribute, error) {
	rows, err := s.db.Query(ctx, `SELECT a.id, a.name, ARRAY(SELECT v.value FROM product_attribute_values v WHERE v.attribute_id = a.id AND v.is_active ORDER BY v.sort_order, v.id LIMIT 2) FROM product_attributes a WHERE a.tenant_id = $1 AND a.is_active ORDER BY a.name, a.id`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []VariantAttribute{}
	for rows.Next() {
		var a VariantAttribute
		if err := rows.Scan(&a.ID, &a.Name, &a.SampleValues); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
