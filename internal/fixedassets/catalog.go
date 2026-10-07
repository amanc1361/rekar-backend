package fixedassets

// گروه دارایی، محل استقرار و تحویل‌گیرنده

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── گروه دارایی ───────────────────────────────────────────────────────────

type Category struct {
	ID                      uuid.UUID       `json:"id"`
	Code                    string          `json:"code"`
	Name                    string          `json:"name"`
	AccountingDetailID      uuid.UUID       `json:"accounting_detail_id"`
	AccountingDetailCode    string          `json:"accounting_detail_code"`
	DefaultUsefulLifeMonths int             `json:"default_useful_life_months"`
	DefaultMethod           Method          `json:"default_method"`
	DefaultDecliningRate    decimal.Decimal `json:"default_declining_rate"`
	DefaultSalvagePercent   decimal.Decimal `json:"default_salvage_percent"`
	IsActive                bool            `json:"is_active"`
	AssetCount              int             `json:"asset_count"`
}

type CategoryInput struct {
	Code                    string          `json:"code"`
	Name                    string          `json:"name"`
	DefaultUsefulLifeMonths int             `json:"default_useful_life_months"`
	DefaultMethod           Method          `json:"default_method"`
	DefaultDecliningRate    decimal.Decimal `json:"default_declining_rate"`
	DefaultSalvagePercent   decimal.Decimal `json:"default_salvage_percent"`
	IsActive                *bool           `json:"is_active"`
}

func (in *CategoryInput) normalize() error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return bad("INVALID_INPUT", "کد و نام گروه الزامی است")
	}
	if in.DefaultUsefulLifeMonths <= 0 {
		in.DefaultUsefulLifeMonths = 60
	}
	if in.DefaultMethod == "" {
		in.DefaultMethod = MethodStraightLine
	}
	if !in.DefaultMethod.Valid() {
		return bad("INVALID_METHOD", "روش استهلاک نامعتبر است")
	}
	if in.DefaultMethod == MethodDecliningBalance && !in.DefaultDecliningRate.IsPositive() {
		return bad("INVALID_RATE", "نرخ استهلاک نزولی باید بزرگ‌تر از صفر باشد")
	}
	if in.DefaultSalvagePercent.IsNegative() || in.DefaultSalvagePercent.GreaterThan(decimal.NewFromInt(100)) {
		return bad("INVALID_SALVAGE", "درصد ارزش اسقاط باید بین ۰ تا ۱۰۰ باشد")
	}
	return nil
}

const categoryCols = `c.id, c.code, c.name, c.accounting_detail_id, COALESCE(t.code, ''), c.default_useful_life_months, c.default_method,
	c.default_declining_rate, c.default_salvage_percent, c.is_active,
	(SELECT count(*) FROM fa_assets a WHERE a.category_id = c.id)`

func scanCategory(row pgx.Row) (*Category, error) {
	c := &Category{}
	err := row.Scan(&c.ID, &c.Code, &c.Name, &c.AccountingDetailID, &c.AccountingDetailCode, &c.DefaultUsefulLifeMonths, &c.DefaultMethod,
		&c.DefaultDecliningRate, &c.DefaultSalvagePercent, &c.IsActive, &c.AssetCount)
	return c, err
}

func (s *Service) ListCategories(ctx context.Context, tenantID uuid.UUID) ([]*Category, error) {
	rows, err := s.db.Query(ctx, `SELECT `+categoryCols+` FROM fa_categories c LEFT JOIN tafsili_accounts t ON t.id = c.accounting_detail_id
	                               WHERE c.tenant_id = $1 ORDER BY c.code`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetCategory(ctx context.Context, tenantID, id uuid.UUID) (*Category, error) {
	c, err := scanCategory(s.db.QueryRow(ctx, `SELECT `+categoryCols+` FROM fa_categories c LEFT JOIN tafsili_accounts t ON t.id = c.accounting_detail_id
	                                            WHERE c.tenant_id = $1 AND c.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("گروه دارایی")
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

// CreateCategory — گروه با تفصیلی خودش (نوع ۶۱)، هر دو در یک تراکنش
func (s *Service) CreateCategory(ctx context.Context, tenantID uuid.UUID, in CategoryInput) (*Category, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		detail, err := s.details.Provision(ctx, tx, tenantID, tafsiliTypeAssetCategory, in.Name)
		if err != nil {
			return err
		}
		active := in.IsActive == nil || *in.IsActive
		err = tx.QueryRow(ctx, `INSERT INTO fa_categories (tenant_id, code, name, accounting_detail_id, default_useful_life_months, default_method,
		                        default_declining_rate, default_salvage_percent, is_active)
		                        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			tenantID, in.Code, in.Name, detail, in.DefaultUsefulLifeMonths, in.DefaultMethod, in.DefaultDecliningRate, in.DefaultSalvagePercent, active).Scan(&id)
		return uniqueErr(err, "کد گروه تکراری است")
	})
	if err != nil {
		return nil, err
	}
	return s.GetCategory(ctx, tenantID, id)
}

func (s *Service) UpdateCategory(ctx context.Context, tenantID, id uuid.UUID, in CategoryInput) (*Category, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var detail uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT accounting_detail_id FROM fa_categories WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, id).Scan(&detail); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("گروه دارایی")
			}
			return apperror.ErrInternal.Wrap(err)
		}
		active := in.IsActive == nil || *in.IsActive
		if err := s.details.Update(ctx, tx, tenantID, detail, tafsiliTypeAssetCategory, in.Name, active); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE fa_categories SET code = $3, name = $4, default_useful_life_months = $5, default_method = $6,
		                         default_declining_rate = $7, default_salvage_percent = $8, is_active = $9, updated_at = NOW()
		                         WHERE tenant_id = $1 AND id = $2`,
			tenantID, id, in.Code, in.Name, in.DefaultUsefulLifeMonths, in.DefaultMethod, in.DefaultDecliningRate, in.DefaultSalvagePercent, active)
		return uniqueErr(err, "کد گروه تکراری است")
	})
	if err != nil {
		return nil, err
	}
	return s.GetCategory(ctx, tenantID, id)
}

// DeleteCategory — فقط گروه بی‌دارایی؛ تفصیلی‌اش هم حذف می‌شود (حسابداری اگر سند داشته باشد رد می‌کند)
func (s *Service) DeleteCategory(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var detail uuid.UUID
		var n int
		if err := tx.QueryRow(ctx, `SELECT accounting_detail_id, (SELECT count(*) FROM fa_assets WHERE category_id = $2)
		                             FROM fa_categories WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, id).Scan(&detail, &n); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return notFound("گروه دارایی")
			}
			return apperror.ErrInternal.Wrap(err)
		}
		if n > 0 {
			return apperror.New("CATEGORY_IN_USE", "این گروه دارایی دارد و حذف‌شدنی نیست؛ می‌توانید غیرفعالش کنید", 409)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM fa_categories WHERE tenant_id = $1 AND id = $2`, tenantID, id); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		return s.details.Remove(ctx, tx, tenantID, detail)
	})
}

// ── محل استقرار ───────────────────────────────────────────────────────────

type Location struct {
	ID         uuid.UUID  `json:"id"`
	ParentID   *uuid.UUID `json:"parent_id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	IsActive   bool       `json:"is_active"`
	AssetCount int        `json:"asset_count"`
}

type LocationInput struct {
	ParentID *uuid.UUID `json:"parent_id"`
	Code     string     `json:"code"`
	Name     string     `json:"name"`
	IsActive *bool      `json:"is_active"`
}

func (s *Service) ListLocations(ctx context.Context, tenantID uuid.UUID) ([]*Location, error) {
	rows, err := s.db.Query(ctx, `SELECT l.id, l.parent_id, l.code, l.name, l.is_active,
	                               (SELECT count(*) FROM fa_assets a WHERE a.location_id = l.id AND a.status NOT IN ('sold', 'disposed'))
	                               FROM fa_locations l WHERE l.tenant_id = $1 ORDER BY l.code`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Location{}
	for rows.Next() {
		l := &Location{}
		if err := rows.Scan(&l.ID, &l.ParentID, &l.Code, &l.Name, &l.IsActive, &l.AssetCount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) SaveLocation(ctx context.Context, tenantID uuid.UUID, id *uuid.UUID, in LocationInput) (uuid.UUID, error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return uuid.Nil, bad("INVALID_INPUT", "کد و نام محل الزامی است")
	}
	if in.ParentID != nil {
		var ok bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_locations WHERE tenant_id = $1 AND id = $2)`, tenantID, *in.ParentID).Scan(&ok); err != nil || !ok {
			return uuid.Nil, bad("INVALID_PARENT", "محل بالادست یافت نشد")
		}
		if id != nil && *in.ParentID == *id {
			return uuid.Nil, bad("INVALID_PARENT", "محل نمی‌تواند بالادست خودش باشد")
		}
	}
	active := in.IsActive == nil || *in.IsActive
	if id == nil {
		var nid uuid.UUID
		err := s.db.QueryRow(ctx, `INSERT INTO fa_locations (tenant_id, parent_id, code, name, is_active) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			tenantID, in.ParentID, in.Code, in.Name, active).Scan(&nid)
		return nid, uniqueErr(err, "کد محل تکراری است")
	}
	tag, err := s.db.Exec(ctx, `UPDATE fa_locations SET parent_id = $3, code = $4, name = $5, is_active = $6 WHERE tenant_id = $1 AND id = $2`,
		tenantID, *id, in.ParentID, in.Code, in.Name, active)
	if err := uniqueErr(err, "کد محل تکراری است"); err != nil {
		return uuid.Nil, err
	}
	if tag.RowsAffected() == 0 {
		return uuid.Nil, notFound("محل")
	}
	return *id, nil
}

func (s *Service) DeleteLocation(ctx context.Context, tenantID, id uuid.UUID) error {
	var used bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_assets WHERE location_id = $2) OR EXISTS (SELECT 1 FROM fa_transfers WHERE from_location_id = $2 OR to_location_id = $2)
	                               OR EXISTS (SELECT 1 FROM fa_locations WHERE parent_id = $2) OR NOT EXISTS (SELECT 1 FROM fa_locations WHERE tenant_id = $1 AND id = $2)`,
		tenantID, id).Scan(&used); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if used {
		return apperror.New("LOCATION_IN_USE", "این محل استفاده شده (یا یافت نشد) و حذف‌شدنی نیست؛ می‌توانید غیرفعالش کنید", 409)
	}
	_, err := s.db.Exec(ctx, `DELETE FROM fa_locations WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	return err
}

// ── تحویل‌گیرنده/مسئول ────────────────────────────────────────────────────

type Custodian struct {
	ID                 uuid.UUID  `json:"id"`
	Name               string     `json:"name"`
	Title              string     `json:"title"`
	AccountingDetailID *uuid.UUID `json:"accounting_detail_id"`
	IsActive           bool       `json:"is_active"`
	AssetCount         int        `json:"asset_count"`
}

type CustodianInput struct {
	Name               string     `json:"name"`
	Title              string     `json:"title"`
	AccountingDetailID *uuid.UUID `json:"accounting_detail_id"`
	IsActive           *bool      `json:"is_active"`
}

func (s *Service) ListCustodians(ctx context.Context, tenantID uuid.UUID) ([]*Custodian, error) {
	rows, err := s.db.Query(ctx, `SELECT c.id, c.name, COALESCE(c.title, ''), c.accounting_detail_id, c.is_active,
	                               (SELECT count(*) FROM fa_assets a WHERE a.custodian_id = c.id AND a.status NOT IN ('sold', 'disposed'))
	                               FROM fa_custodians c WHERE c.tenant_id = $1 ORDER BY c.name`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Custodian{}
	for rows.Next() {
		c := &Custodian{}
		if err := rows.Scan(&c.ID, &c.Name, &c.Title, &c.AccountingDetailID, &c.IsActive, &c.AssetCount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) SaveCustodian(ctx context.Context, tenantID uuid.UUID, id *uuid.UUID, in CustodianInput) (uuid.UUID, error) {
	in.Name, in.Title = strings.TrimSpace(in.Name), strings.TrimSpace(in.Title)
	if in.Name == "" {
		return uuid.Nil, bad("INVALID_INPUT", "نام تحویل‌گیرنده الزامی است")
	}
	if err := checkDetail(ctx, s.db, tenantID, in.AccountingDetailID, personDetailTypes, "تفصیلی شخص"); err != nil {
		return uuid.Nil, err
	}
	active := in.IsActive == nil || *in.IsActive
	if id == nil {
		var nid uuid.UUID
		err := s.db.QueryRow(ctx, `INSERT INTO fa_custodians (tenant_id, name, title, accounting_detail_id, is_active) VALUES ($1,$2,NULLIF($3,''),$4,$5) RETURNING id`,
			tenantID, in.Name, in.Title, in.AccountingDetailID, active).Scan(&nid)
		if err != nil {
			return uuid.Nil, apperror.ErrInternal.Wrap(err)
		}
		return nid, nil
	}
	tag, err := s.db.Exec(ctx, `UPDATE fa_custodians SET name = $3, title = NULLIF($4,''), accounting_detail_id = $5, is_active = $6 WHERE tenant_id = $1 AND id = $2`,
		tenantID, *id, in.Name, in.Title, in.AccountingDetailID, active)
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return uuid.Nil, notFound("تحویل‌گیرنده")
	}
	return *id, nil
}

func (s *Service) DeleteCustodian(ctx context.Context, tenantID, id uuid.UUID) error {
	var used bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_assets WHERE custodian_id = $2) OR EXISTS (SELECT 1 FROM fa_transfers WHERE from_custodian_id = $2 OR to_custodian_id = $2)
	                               OR NOT EXISTS (SELECT 1 FROM fa_custodians WHERE tenant_id = $1 AND id = $2)`, tenantID, id).Scan(&used); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if used {
		return apperror.New("CUSTODIAN_IN_USE", "این تحویل‌گیرنده سابقه دارد (یا یافت نشد) و حذف‌شدنی نیست؛ می‌توانید غیرفعالش کنید", 409)
	}
	_, err := s.db.Exec(ctx, `DELETE FROM fa_custodians WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	return err
}

// uniqueErr — نقض یکتایی ← پیام روشن
func uniqueErr(err error, msg string) error {
	if err == nil {
		return nil
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return apperror.New("DUPLICATE", msg, 409)
	}
	return apperror.ErrInternal.Wrap(err)
}

// ── انتخاب تفصیلی (فروشنده/خریدار/شریک، مرکز هزینه) — جست‌وجو با کد یا نام؛ فقط نوع‌های مجاز و فعال همین شرکت ──

type DetailOption struct {
	ID     uuid.UUID `json:"id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
	TypeID int16     `json:"type_id"`
}

func (s *Service) SearchDetails(ctx context.Context, tenantID uuid.UUID, kind, q string, limit int) ([]*DetailOption, error) {
	types := personDetailTypes
	if kind == "cost_center" {
		types = costCenterDetailTypes
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	q = strings.TrimSpace(q)
	rows, err := s.db.Query(ctx, `SELECT id, code, name, type_id FROM tafsili_accounts
	       WHERE tenant_id = $1 AND is_active AND type_id = ANY($2) AND ($3 = '' OR code LIKE $3 || '%' OR name ILIKE '%' || $3 || '%')
	       ORDER BY (code = $3) DESC, name LIMIT $4`, tenantID, types, q, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*DetailOption{}
	for rows.Next() {
		d := &DetailOption{}
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.TypeID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// defaultCategories — گروه‌های متداول (عمر مفید رایج؛ همه پس از ساخت قابل تغییرند)
var defaultCategories = []CategoryInput{
	{Code: "LAND", Name: "زمین", DefaultUsefulLifeMonths: 1, DefaultMethod: MethodNone},
	{Code: "BLDG", Name: "ساختمان", DefaultUsefulLifeMonths: 300, DefaultMethod: MethodStraightLine},
	{Code: "MACH", Name: "ماشین‌آلات", DefaultUsefulLifeMonths: 120, DefaultMethod: MethodStraightLine},
	{Code: "EQUIP", Name: "تأسیسات و تجهیزات", DefaultUsefulLifeMonths: 120, DefaultMethod: MethodStraightLine},
	{Code: "VEH", Name: "وسایل نقلیه", DefaultUsefulLifeMonths: 72, DefaultMethod: MethodStraightLine},
	{Code: "FURN", Name: "اثاثیه و منصوبات", DefaultUsefulLifeMonths: 120, DefaultMethod: MethodStraightLine},
	{Code: "OFFICE", Name: "تجهیزات اداری", DefaultUsefulLifeMonths: 60, DefaultMethod: MethodStraightLine},
	{Code: "IT", Name: "تجهیزات رایانه‌ای", DefaultUsefulLifeMonths: 36, DefaultMethod: MethodStraightLine},
	{Code: "TOOLS", Name: "ابزارآلات", DefaultUsefulLifeMonths: 48, DefaultMethod: MethodStraightLine},
}

// SeedDefaultCategories — گروه‌های متداولِ نبوده (با کد) ساخته می‌شوند؛ هر یک با تفصیلی خودش
func (s *Service) SeedDefaultCategories(ctx context.Context, tenantID uuid.UUID) (int, error) {
	n := 0
	for _, c := range defaultCategories {
		var exists bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_categories WHERE tenant_id = $1 AND code = $2)`, tenantID, c.Code).Scan(&exists); err != nil {
			return n, apperror.ErrInternal.Wrap(err)
		}
		if exists {
			continue
		}
		if _, err := s.CreateCategory(ctx, tenantID, c); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
