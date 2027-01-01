// Package docshare — لینک اشتراک اسناد فروشگاه برای مشتری (بدون ورود به سیستم).
// صفحه‌ی عمومی سند را با قالب چاپ پیش‌فرض شرکت نشان می‌دهد؛ فقط فیلدهای لازم چاپ از طرف حساب بیرون می‌رود.
package docshare

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/customfields"
	"github.com/saas-accounting/backend/internal/printtemplate"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// DocLoader — سند کامل (همان JSON رابط معمول) برای یک نوع سند؛ ماژول فروشگاه در container تزریق می‌کند
type DocLoader func(ctx context.Context, tenantID, id uuid.UUID) (any, error)

// PartyLoader — طرف حساب (هر ساختاری؛ فقط فیلدهای چاپ برداشته می‌شود)
type PartyLoader func(ctx context.Context, tenantID, id uuid.UUID) (any, error)

// ReadPerm — مجوز خواندن هر نوع سند (دیدن لینک فعال)
var ReadPerm = map[string]string{
	"sale": "store:sale:read", "sale_return": "store:sale:read", "proforma": "store:proforma:read",
	"purchase": "store:purchase:read", "purchase_return": "store:purchase:read",
}

// ManagePerm — ساخت/ابطال لینک عمومی افشای سند به بیرون است و مجوز
// خواندن کافی نیست؛ مجوز ویرایش همان نوع سند لازم است (مالک همیشه).
var ManagePerm = map[string]string{
	"sale": "store:sale:update", "sale_return": "store:sale:update", "proforma": "store:proforma:update",
	"purchase": "store:purchase:update", "purchase_return": "store:purchase:update",
}

// ShareTTL — عمر هر لینک تازه. لینک‌های پیش از فاز ۲ در مایگریشن
// 000258 دست‌کم ۳۰ روز مهلت گذار از زمان اجرا گرفته‌اند.
const ShareTTL = 30 * 24 * time.Hour

// فیلدهای طرف حساب که چاپ لازم دارد (نه یادداشت، سقف اعتبار، …)
var partyKeys = []string{"legal_kind", "national_id", "economic_code", "mobile", "phone", "postal_code", "address", "province_name", "city_name"}

type Share struct {
	ID           uuid.UUID  `json:"id"`
	Token        string     `json:"token"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	ViewCount    int        `json:"view_count"`
	LastViewedAt *time.Time `json:"last_viewed_at"`
}

type Service struct {
	db        *pgxpool.Pool
	loaders   map[string]DocLoader
	party     PartyLoader
	templates *printtemplate.Service
	fields    *customfields.Service
}

func NewService(db *pgxpool.Pool, loaders map[string]DocLoader, party PartyLoader, t *printtemplate.Service, f *customfields.Service) *Service {
	return &Service{db: db, loaders: loaders, party: party, templates: t, fields: f}
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

const cols = `id, token, created_at, expires_at, view_count, last_viewed_at`

func scan(row pgx.Row) (*Share, error) {
	s := &Share{}
	return s, row.Scan(&s.ID, &s.Token, &s.CreatedAt, &s.ExpiresAt, &s.ViewCount, &s.LastViewedAt)
}

func (s *Service) loader(docType string) (DocLoader, error) {
	l := s.loaders[docType]
	if l == nil {
		return nil, apperror.New("INVALID_DOC_TYPE", "نوع سند نامعتبر است", 400)
	}
	return l, nil
}

// Active — لینک فعال سند (یا nil)
func (s *Service) Active(ctx context.Context, tenantID uuid.UUID, docType string, docID uuid.UUID) (*Share, error) {
	sh, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+` FROM document_shares WHERE tenant_id = $1 AND doc_type = $2 AND doc_id = $3 AND revoked_at IS NULL AND expires_at > NOW()`, tenantID, docType, docID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return sh, nil
}

// Create — لینک فعال موجود یا لینک جدید (سند باید در همین شرکت وجود داشته باشد)
func (s *Service) Create(ctx context.Context, tenantID, userID uuid.UUID, docType string, docID uuid.UUID) (*Share, error) {
	l, err := s.loader(docType)
	if err != nil {
		return nil, err
	}
	if _, err := l(ctx, tenantID, docID); err != nil {
		return nil, err
	}
	// لینک منقضیِ باطل‌نشده جای لینک تازه را نگیرد (ایندکس یکتای فعال).
	if _, err := s.db.Exec(ctx, `UPDATE document_shares SET revoked_at = NOW()
	      WHERE tenant_id = $1 AND doc_type = $2 AND doc_id = $3
	        AND revoked_at IS NULL AND expires_at <= NOW()`, tenantID, docType, docID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if sh, err := s.Active(ctx, tenantID, docType, docID); err != nil || sh != nil {
		return sh, err
	}
	tok, err := newToken()
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	_, err = s.db.Exec(ctx, `INSERT INTO document_shares (tenant_id, doc_type, doc_id, token, created_by, expires_at) VALUES ($1, $2, $3, $4, $5, NOW() + make_interval(secs => $6))
	      ON CONFLICT DO NOTHING`, tenantID, docType, docID, tok, userID, ShareTTL.Seconds())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Active(ctx, tenantID, docType, docID)
}

// Lookup — نوع سند و سازنده‌ی لینک برای بررسی مجوز ابطال
func (s *Service) Lookup(ctx context.Context, tenantID, id uuid.UUID) (docType string, createdBy *uuid.UUID, err error) {
	err = s.db.QueryRow(ctx, `SELECT doc_type, created_by FROM document_shares
	      WHERE tenant_id = $1 AND id = $2 AND revoked_at IS NULL`, tenantID, id).Scan(&docType, &createdBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, apperror.New("NOT_FOUND", "لینک یافت نشد", 404)
	}
	if err != nil {
		return "", nil, apperror.ErrInternal.Wrap(err)
	}
	return docType, createdBy, nil
}

func (s *Service) Revoke(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `UPDATE document_shares SET revoked_at = NOW() WHERE tenant_id = $1 AND id = $2 AND revoked_at IS NULL`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("NOT_FOUND", "لینک یافت نشد", 404)
	}
	return nil
}

type Public struct {
	DocType  string              `json:"doc_type"`
	Doc      any                 `json:"doc"`
	Party    map[string]any      `json:"party"`
	Company  map[string]any      `json:"company"`
	Template json.RawMessage     `json:"template"`
	Custom   []map[string]string `json:"custom"`
}

// Valid — لینک فعال است؟ (برای تولید PDF؛ بازدید ثبت نمی‌شود)
func (s *Service) Valid(ctx context.Context, token string) bool {
	if len(token) < 20 || len(token) > 64 {
		return false
	}
	var ok bool
	_ = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM document_shares WHERE token = $1 AND revoked_at IS NULL AND expires_at > NOW())`, token).Scan(&ok)
	return ok
}

// Resolve — محتوای صفحه‌ی عمومی با توکن (لینک باطل/ناموجود ← یافت نشد)؛ countView: ثبت بازدید (صفحه‌ی ساخت PDF ثبت نمی‌کند)
func (s *Service) Resolve(ctx context.Context, token string, countView bool) (*Public, error) {
	notFound := apperror.New("NOT_FOUND", "این لینک معتبر نیست یا باطل شده است", 404)
	if len(token) < 20 || len(token) > 64 {
		return nil, notFound
	}
	var tenantID, docID uuid.UUID
	var docType string
	err := s.db.QueryRow(ctx, `UPDATE document_shares SET view_count = view_count + CASE WHEN $2 THEN 1 ELSE 0 END,
	        last_viewed_at = CASE WHEN $2 THEN NOW() ELSE last_viewed_at END
	      WHERE token = $1 AND revoked_at IS NULL AND expires_at > NOW() RETURNING tenant_id, doc_type, doc_id`, token, countView).Scan(&tenantID, &docType, &docID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	l, err := s.loader(docType)
	if err != nil {
		return nil, notFound
	}
	doc, err := l(ctx, tenantID, docID)
	if err != nil {
		return nil, notFound // سند حذف‌شده
	}
	out := &Public{DocType: docType, Doc: sanitizePublicDoc(doc), Party: map[string]any{}, Company: map[string]any{}, Custom: []map[string]string{}}
	// شرکت
	var name, legal, nid, tax, logo *string
	if err := s.db.QueryRow(ctx, `SELECT name, legal_name, national_id, tax_id, logo_url FROM tenants WHERE id = $1`, tenantID).Scan(&name, &legal, &nid, &tax, &logo); err == nil {
		out.Company = map[string]any{"name": name, "legal_name": legal, "national_id": nid, "tax_id": tax, "logo_url": logo}
	}
	// طرف حساب: فقط فیلدهای چاپ
	var head struct {
		PartyID uuid.UUID `json:"party_id"`
	}
	if b, err := json.Marshal(doc); err == nil && json.Unmarshal(b, &head) == nil && head.PartyID != uuid.Nil && s.party != nil {
		if p, err := s.party(ctx, tenantID, head.PartyID); err == nil {
			var all map[string]any
			if b, err := json.Marshal(p); err == nil && json.Unmarshal(b, &all) == nil {
				for _, k := range partyKeys {
					if v, ok := all[k]; ok {
						out.Party[k] = v
					}
				}
			}
		}
	}
	// قالب پیش‌فرض A4 (یا A5) همان نوع سند
	if list, err := s.templates.List(ctx, tenantID, docType); err == nil {
		for _, paper := range []string{"a4", "a5"} {
			for _, t := range list {
				if t.Paper == paper && t.IsDefault && out.Template == nil {
					out.Template = t.Config
				}
			}
		}
	}
	// فیلدهای اختصاصی
	if defs, err := s.fields.ListDefs(ctx, tenantID, docType); err == nil {
		if vals, err := s.fields.Values(ctx, tenantID, docType, docID); err == nil {
			for _, d := range defs {
				if v := vals[d.ID.String()]; d.IsActive && v != "" {
					out.Custom = append(out.Custom, map[string]string{"k": d.Label, "v": v, "type": d.FieldType})
				}
			}
		}
	}
	return out, nil
}
