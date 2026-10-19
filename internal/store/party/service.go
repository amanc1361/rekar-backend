// Package party — طرف حساب در ماژول Store.
//
// وابستگی‌ها: Store → Accounting (فقط از راه سرویس تفصیلی موجودیت‌های Accounting). هر طرف حساب دقیقاً
// یک نوع دارد و یک تفصیلی حسابداری از رده‌ی متناظر؛ Store هیچ مانده یا گردش
// مالی نگه نمی‌دارد (Accounting منبع حقیقت است).
package party

import (
	"context"
	"errors"
	"fmt"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/shopspring/decimal"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// Type — نوع طرف حساب (دقیقاً یکی)
type Type string

const (
	TypeBuyerSeller Type = "buyer_seller" // خریدار / فروشنده
	TypeMarketer    Type = "marketer"     // بازاریاب
	TypeEmployee    Type = "employee"     // کارکن
)

// detailKind — نگاشت مرکزی نوع طرف حساب ← نوع تفصیلی (ثابت‌های Accounting)
var detailKind = map[Type]posting.EntityKind{
	TypeBuyerSeller: posting.EntityBuyerSeller,
	TypeMarketer:    posting.EntityMarketer,
	TypeEmployee:    posting.EntityEmployee,
}

// DetailProvisioner — سرویس موجود Accounting برای تفصیلیِ موجودیت‌ها
// (posting.DetailProvisioning)؛ در تراکنش فراخوان
type DetailProvisioner interface {
	Provision(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind posting.EntityKind, name string) (uuid.UUID, error)
	Update(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID, kind posting.EntityKind, name string, active bool) error
	Remove(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID) error
}

// OpeningPoster — موتور سند Accounting (posting.Engine) برای سند مانده‌ی قبلی؛ در تراکنش فراخوان
type OpeningPoster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
}

func (t Type) Valid() bool { _, ok := detailKind[t]; return ok }

type LegalKind string

const (
	LegalIndividual LegalKind = "individual" // حقیقی
	LegalEntity     LegalKind = "legal"      // حقوقی
)

// Party — طرف حساب
type Party struct {
	ID                  uuid.UUID       `json:"id"`
	Code                string          `json:"code"`
	Name                string          `json:"name"`
	Type                Type            `json:"party_type"`
	LegalKind           LegalKind       `json:"legal_kind"`
	NationalID          string          `json:"national_id"`
	EconomicCode        string          `json:"economic_code"`
	Mobile              string          `json:"mobile"`
	Phone               string          `json:"phone"`
	Email               string          `json:"email"`
	CountryID           *int16          `json:"country_id"`
	CountryName         string          `json:"country_name"`
	ProvinceID          *int32          `json:"province_id"`
	ProvinceName        string          `json:"province_name"`
	CityID              *int32          `json:"city_id"`
	CityName            string          `json:"city_name"`
	Address             string          `json:"address"`
	PostalCode          string          `json:"postal_code"`
	SendActivityBySMS   bool            `json:"send_activity_by_sms"`
	SendActivityByEmail bool            `json:"send_activity_by_email"`
	AccountingDetailID  uuid.UUID       `json:"accounting_detail_id"`
	AccountingCode      string          `json:"accounting_detail_code"`
	IsActive            bool            `json:"is_active"`
	OpeningStatus       OpeningStatus   `json:"opening_status"`
	OpeningAmount       decimal.Decimal `json:"opening_amount"`
	OpeningVoucherID    *uuid.UUID      `json:"opening_voucher_id"`
	Description         string          `json:"description"`
	CreatedAt           time.Time       `json:"created_at"`
}

// Input — ساخت/ویرایش. کد خالی = شماره‌ی بعدی خودکار.
// OpeningStatus — وضعیت قبلی طرف حساب
type OpeningStatus string

const (
	OpeningNone     OpeningStatus = "none"     // بی‌حساب
	OpeningDebtor   OpeningStatus = "debtor"   // بدهکار — طرف حساب به شرکت بدهکار است
	OpeningCreditor OpeningStatus = "creditor" // بستانکار — شرکت به طرف حساب بدهکار است
)

// سند «مانده‌ی قبلی طرف حساب» در گروه اسناد فروشگاه موتور سند
const (
	sourceModule      = "STORE"
	sourceDocType     = "PARTY_OPENING"
	openingDocType    = "STORE_PARTY_OPENING"
	fieldPartyDetail  = "STORE_PARTY_TAFS"
	fieldDebitAmount  = "STORE_PARTY_DEBIT"
	fieldCreditAmount = "STORE_PARTY_CREDIT"
)

type Input struct {
	// Code — خالی = خودکار (بیشترین کد عددی + ۱)؛ وگرنه همان کد (یکتا در شرکت)
	Code                string    `json:"code"`
	Name                string    `json:"name"`
	Type                Type      `json:"party_type"`
	LegalKind           LegalKind `json:"legal_kind"`
	NationalID          string    `json:"national_id"`
	EconomicCode        string    `json:"economic_code"`
	Mobile              string    `json:"mobile"`
	Phone               string    `json:"phone"`
	Email               string    `json:"email"`
	CountryID           *int16    `json:"country_id"`
	ProvinceID          *int32    `json:"province_id"`
	CityID              *int32    `json:"city_id"`
	Address             string    `json:"address"`
	PostalCode          string    `json:"postal_code"`
	SendActivityBySMS   bool      `json:"send_activity_by_sms"`
	SendActivityByEmail bool      `json:"send_activity_by_email"`
	IsActive            *bool     `json:"is_active"`
	// وضعیت قبلی؛ برای بدهکار/بستانکار مبلغ و دوره مالی فعال (تاریخ سند = آغاز دوره) لازم است
	OpeningStatus OpeningStatus   `json:"opening_status"`
	OpeningAmount decimal.Decimal `json:"opening_amount"`
	FiscalYearID  uuid.UUID       `json:"fiscal_year_id"`
	Description   string          `json:"description"`
}

type Service struct {
	db      *pgxpool.Pool
	details DetailProvisioner
	poster  OpeningPoster
}

func NewService(db *pgxpool.Pool, details DetailProvisioner, poster OpeningPoster) *Service {
	return &Service{db: db, details: details, poster: poster}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func wrap(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "parties_tenant_id_code_key" {
		return apperror.New("PARTY_CODE_DUPLICATE", "طرف حسابی با این کد وجود دارد", 409)
	}
	return apperror.ErrInternal.Wrap(err)
}

var (
	mobileRe = regexp.MustCompile(`^(\+98|0098|98|0)?9\d{9}$`)
	faDigits = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
		"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9")
)

// normalize — یکسان‌سازی و قواعد کسب‌وکار (منبع حقیقت؛ فرانت فقط تجربه‌ی کاربری است)
func normalize(in *Input) error {
	trim := func(s string) string { return strings.TrimSpace(s) }
	in.Code, in.Name, in.Address, in.Description = trim(faDigits.Replace(in.Code)), trim(in.Name), trim(in.Address), trim(in.Description)
	in.NationalID, in.EconomicCode = trim(faDigits.Replace(in.NationalID)), trim(faDigits.Replace(in.EconomicCode))
	in.Mobile = strings.NewReplacer(" ", "", "-", "").Replace(trim(faDigits.Replace(in.Mobile)))
	in.Phone, in.PostalCode = trim(faDigits.Replace(in.Phone)), trim(faDigits.Replace(in.PostalCode))
	in.Email = strings.ToLower(trim(in.Email))
	if in.Name == "" {
		return bad("PARTY_NAME_REQUIRED", "نام طرف حساب الزامی است")
	}
	if len([]rune(in.Code)) > 30 {
		return bad("PARTY_CODE_TOO_LONG", "کد طرف حساب حداکثر ۳۰ نویسه است")
	}
	switch in.OpeningStatus {
	case "", OpeningNone:
		in.OpeningStatus, in.OpeningAmount = OpeningNone, decimal.Zero
	case OpeningDebtor, OpeningCreditor:
		if !in.OpeningAmount.IsPositive() {
			return bad("OPENING_AMOUNT_REQUIRED", "مبلغ وضعیت قبلی را وارد کنید")
		}
		if in.FiscalYearID == uuid.Nil {
			return bad("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست")
		}
	default:
		return bad("OPENING_STATUS_INVALID", "وضعیت قبلی نامعتبر است")
	}
	if in.Type == "" {
		return bad("PARTY_TYPE_REQUIRED", "نوع طرف حساب را انتخاب کنید")
	}
	if !in.Type.Valid() {
		return bad("PARTY_TYPE_INVALID", "نوع طرف حساب نامعتبر است")
	}
	if in.LegalKind == "" {
		in.LegalKind = LegalIndividual
	}
	if in.LegalKind != LegalIndividual && in.LegalKind != LegalEntity {
		return bad("LEGAL_KIND_INVALID", "شخصیت طرف حساب باید حقیقی یا حقوقی باشد")
	}
	if in.Mobile != "" && !mobileRe.MatchString(in.Mobile) {
		return bad("MOBILE_INVALID", "شماره موبایل نامعتبر است")
	}
	if in.Email != "" {
		if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
			return bad("EMAIL_INVALID", "آدرس ایمیل نامعتبر است")
		}
	}
	// ارسال گردش حساب فقط برای خریدار/فروشنده؛ نوع دیگر ← هر دو خاموش
	if in.Type != TypeBuyerSeller {
		in.SendActivityBySMS, in.SendActivityByEmail = false, false
	}
	if in.SendActivityBySMS && in.Mobile == "" {
		return bad("SMS_NEEDS_MOBILE", "برای فعال‌سازی ارسال گردش حساب از طریق پیامک، شماره موبایل طرف حساب را وارد کنید.")
	}
	if in.SendActivityByEmail && in.Email == "" {
		return bad("EMAIL_NEEDS_EMAIL", "برای فعال‌سازی ارسال گردش حساب از طریق ایمیل، آدرس ایمیل معتبر طرف حساب را وارد کنید.")
	}
	if in.ProvinceID != nil && in.CountryID == nil || in.CityID != nil && in.ProvinceID == nil {
		return bad("ADDRESS_INCOMPLETE", "استان بدون کشور، یا شهر بدون استان انتخاب نمی‌شود")
	}
	return nil
}

// checkGeo — استان متعلق به کشور و شهر متعلق به استان (پیام روشن؛ FK ترکیبی هم تضمین می‌کند)
func checkGeo(ctx context.Context, tx pgx.Tx, in *Input) error {
	if in.CountryID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM geo_countries WHERE id = $1)`, *in.CountryID).Scan(&ok); err != nil || !ok {
			return bad("COUNTRY_INVALID", "کشور نامعتبر است")
		}
	}
	if in.ProvinceID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM geo_provinces WHERE id = $1 AND country_id = $2)`, *in.ProvinceID, *in.CountryID).Scan(&ok); err != nil || !ok {
			return bad("PROVINCE_NOT_IN_COUNTRY", "استان انتخاب‌شده متعلق به کشور انتخاب‌شده نیست")
		}
	}
	if in.CityID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM geo_cities WHERE id = $1 AND province_id = $2)`, *in.CityID, *in.ProvinceID).Scan(&ok); err != nil || !ok {
			return bad("CITY_NOT_IN_PROVINCE", "شهر انتخاب‌شده متعلق به استان انتخاب‌شده نیست")
		}
	}
	return nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Create — طرف حساب و تفصیلی‌اش در یک تراکنش (Store → Accounting از راه قرارداد)
func (s *Service) Create(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Party, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		id, err = s.createTx(ctx, tx, tenantID, userID, in)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// createTx is the single write path used by both the form and Excel import.
// The party and its accounting detail are therefore always committed together.
func (s *Service) createTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *Input) (uuid.UUID, error) {
	if err := checkGeo(ctx, tx, in); err != nil {
		return uuid.Nil, err
	}
	code := in.Code
	if code == "" {
		var err error
		if code, err = nextCode(ctx, tx, tenantID); err != nil {
			return uuid.Nil, err
		}
	}
	detailID, err := s.details.Provision(ctx, tx, tenantID, detailKind[in.Type], in.Name)
	if err != nil {
		return uuid.Nil, err
	}
	active := in.IsActive == nil || *in.IsActive
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
		INSERT INTO parties (tenant_id, code, name, party_type, legal_kind, national_id, economic_code, mobile, phone, email,
		       country_id, province_id, city_id, address, postal_code, send_activity_sms, send_activity_email,
		       accounting_detail_id, is_active, description, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $21) RETURNING id`,
		tenantID, code, in.Name, in.Type, in.LegalKind, nullable(in.NationalID), nullable(in.EconomicCode), nullable(in.Mobile),
		nullable(in.Phone), nullable(in.Email), in.CountryID, in.ProvinceID, in.CityID, nullable(in.Address), nullable(in.PostalCode),
		in.SendActivityBySMS, in.SendActivityByEmail, detailID, active, nullable(in.Description), userID).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	if err := s.syncOpening(ctx, tx, tenantID, userID, id, code, detailID, in); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// Update — تغییر نوع ← رده‌ی تفصیلی از قرارداد Accounting؛ نام تفصیلی همگام با نام طرف حساب
func (s *Service) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *Input) (*Party, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var detailID uuid.UUID
		var code, oldName string
		var active bool
		var oldType Type
		var oldStatus OpeningStatus
		var oldAmount decimal.Decimal
		err := tx.QueryRow(ctx, `SELECT accounting_detail_id, code, is_active, name, party_type, opening_status, opening_amount
		                           FROM parties WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).
			Scan(&detailID, &code, &active, &oldName, &oldType, &oldStatus, &oldAmount)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PARTY_NOT_FOUND", "طرف حساب یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if err := checkGeo(ctx, tx, in); err != nil {
			return err
		}
		if in.Code != "" {
			code = in.Code
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		openingChanged := oldStatus != in.OpeningStatus || !oldAmount.Equal(in.OpeningAmount) || oldName != in.Name || oldType != in.Type
		if oldType != in.Type && oldStatus != OpeningNone {
			// تغییر نوع: سند مانده‌ی قبلی موقتاً حذف تا تفصیلی بازطبقه‌بندی شود؛ پایین دوباره ثبت می‌شود
			if err := s.poster.Discard(ctx, tx, tenantID, sourceModule, sourceDocType, id.String()); err != nil {
				return err
			}
		}
		if err := s.details.Update(ctx, tx, tenantID, detailID, detailKind[in.Type], in.Name, active); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE parties SET code = $3, name = $4, party_type = $5, legal_kind = $6, national_id = $7, economic_code = $8, mobile = $9,
			       phone = $10, email = $11, country_id = $12, province_id = $13, city_id = $14, address = $15, postal_code = $16,
			       send_activity_sms = $17, send_activity_email = $18, is_active = $19, description = $20, updated_by = $21, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, code, in.Name, in.Type, in.LegalKind, nullable(in.NationalID), nullable(in.EconomicCode), nullable(in.Mobile),
			nullable(in.Phone), nullable(in.Email), in.CountryID, in.ProvinceID, in.CityID, nullable(in.Address), nullable(in.PostalCode),
			in.SendActivityBySMS, in.SendActivityByEmail, active, nullable(in.Description), userID)
		if err != nil || !openingChanged {
			return err
		}
		return s.syncOpening(ctx, tx, tenantID, userID, id, code, detailID, in)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return s.Get(ctx, tenantID, id)
}

// Delete — طرف حساب و تفصیلی‌اش؛ اگر تفصیلی گردش حسابداری یا سند فروش/خرید دارد ← رد (غیرفعال کنید)
func (s *Service) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var detailID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT accounting_detail_id FROM parties WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&detailID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PARTY_NOT_FOUND", "طرف حساب یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if err := s.poster.Discard(ctx, tx, tenantID, sourceModule, sourceDocType, id.String()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM parties WHERE id = $1`, id); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23503" {
				return apperror.New("PARTY_IN_USE", "این طرف حساب در اسناد استفاده شده و حذف نمی‌شود؛ آن را غیرفعال کنید", 409)
			}
			return err
		}
		return s.details.Remove(ctx, tx, tenantID, detailID)
	}))
}

// ── خواندن ──────────────────────────────────────────────────────────────

const cols = `p.id, p.code, p.name, p.party_type, p.legal_kind, COALESCE(p.national_id, ''), COALESCE(p.economic_code, ''),
	COALESCE(p.mobile, ''), COALESCE(p.phone, ''), COALESCE(p.email, ''), p.country_id, COALESCE(gc.name, ''), p.province_id,
	COALESCE(gp.name, ''), p.city_id, COALESCE(gt.name, ''), COALESCE(p.address, ''), COALESCE(p.postal_code, ''),
	p.send_activity_sms, p.send_activity_email, p.accounting_detail_id, t.code, p.is_active, COALESCE(p.description, ''), p.created_at,
	p.opening_status, p.opening_amount, p.opening_voucher_id`

const from = ` FROM parties p JOIN tafsili_accounts t ON t.id = p.accounting_detail_id
	LEFT JOIN geo_countries gc ON gc.id = p.country_id LEFT JOIN geo_provinces gp ON gp.id = p.province_id LEFT JOIN geo_cities gt ON gt.id = p.city_id`

func scan(row pgx.Row) (*Party, error) {
	p := &Party{}
	err := row.Scan(&p.ID, &p.Code, &p.Name, &p.Type, &p.LegalKind, &p.NationalID, &p.EconomicCode, &p.Mobile, &p.Phone, &p.Email,
		&p.CountryID, &p.CountryName, &p.ProvinceID, &p.ProvinceName, &p.CityID, &p.CityName, &p.Address, &p.PostalCode,
		&p.SendActivityBySMS, &p.SendActivityByEmail, &p.AccountingDetailID, &p.AccountingCode, &p.IsActive, &p.Description, &p.CreatedAt,
		&p.OpeningStatus, &p.OpeningAmount, &p.OpeningVoucherID)
	return p, err
}

func (s *Service) Get(ctx context.Context, tenantID, id uuid.UUID) (*Party, error) {
	p, err := scan(s.db.QueryRow(ctx, `SELECT `+cols+from+` WHERE p.id = $1 AND p.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("PARTY_NOT_FOUND", "طرف حساب یافت نشد", 404)
	}
	return p, wrap(err)
}

type Filter struct {
	Type   Type
	Search string // نام، کد، موبایل، تلفن، ایمیل، کد/شناسه ملی، کد اقتصادی
	Active *bool
	Limit  int
	Offset int
}

// List — صفحه‌بندی‌شده؛ یک کوئری (بدون N+1)
func (s *Service) List(ctx context.Context, tenantID uuid.UUID, f Filter) ([]*Party, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := ` WHERE p.tenant_id = $1`
	args := []any{tenantID}
	if f.Type != "" {
		if !f.Type.Valid() {
			return nil, 0, bad("PARTY_TYPE_INVALID", "نوع طرف حساب نامعتبر است")
		}
		args = append(args, f.Type)
		where += fmt.Sprintf(` AND p.party_type = $%d`, len(args))
	}
	if f.Active != nil {
		args = append(args, *f.Active)
		where += fmt.Sprintf(` AND p.is_active = $%d`, len(args))
	}
	if q := strings.TrimSpace(faDigits.Replace(f.Search)); q != "" {
		args = append(args, "%"+q+"%")
		n := len(args)
		where += fmt.Sprintf(` AND (p.name ILIKE $%[1]d OR p.code ILIKE $%[1]d OR p.mobile ILIKE $%[1]d OR p.phone ILIKE $%[1]d
		                          OR p.email ILIKE $%[1]d OR p.national_id ILIKE $%[1]d OR p.economic_code ILIKE $%[1]d)`, n)
	}
	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM parties p`+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.db.Query(ctx, `SELECT `+cols+from+where+fmt.Sprintf(` ORDER BY p.name, p.code LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Party{}
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// syncOpening — سند «مانده‌ی قبلی طرف حساب» را با وضعیت قبلی هم‌سو می‌کند، در همان
// تراکنش طرف حساب: بی‌حساب ← حذف سند (اگر هست)؛ بدهکار/بستانکار ← ثبت یا بازنویسی همان
// سند به تاریخ آغاز دوره مالی فعال (باز). سند قطعی‌شده دست نمی‌خورد (خطای موتور).
func (s *Service) syncOpening(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, code string, detailID uuid.UUID, in *Input) error {
	if in.OpeningStatus == OpeningNone {
		if err := s.poster.Discard(ctx, tx, tenantID, sourceModule, sourceDocType, id.String()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE parties SET opening_status = 'none', opening_amount = 0, opening_voucher_id = NULL WHERE id = $1`, id)
		return err
	}
	var start time.Time
	var status string
	err := tx.QueryRow(ctx, `SELECT start_date, status FROM fiscal_years WHERE id = $1 AND tenant_id = $2`, in.FiscalYearID, tenantID).Scan(&start, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return bad("FISCAL_YEAR_NOT_FOUND", "دوره مالی فعال یافت نشد")
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return bad("FISCAL_YEAR_CLOSED", "دوره مالی فعال بسته است؛ مانده‌ی قبلی ثبت نمی‌شود")
	}
	debit, credit := decimal.Zero, decimal.Zero
	if in.OpeningStatus == OpeningDebtor {
		debit = in.OpeningAmount
	} else {
		credit = in.OpeningAmount
	}
	res, err := s.poster.Post(ctx, tx, tenantID, userID, &pc.Request{
		DocumentTypeCode: openingDocType, DocumentDate: start,
		SourceModule: sourceModule, SourceDocumentType: sourceDocType, SourceDocumentID: id.String(), SourceDocumentNumber: code,
		ExtraDescription: in.Name,
		Amounts:          map[string]decimal.Decimal{fieldDebitAmount: debit, fieldCreditAmount: credit},
		Details:          map[string]uuid.UUID{fieldPartyDetail: detailID},
	})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE parties SET opening_status = $2, opening_amount = $3, opening_voucher_id = $4 WHERE id = $1`,
		id, in.OpeningStatus, in.OpeningAmount, res.VoucherID)
	return err
}

// nextCode — بیشترین کد عددی + ۱؛ قفل مشورتی هر شرکت تا دو ساخت هم‌زمان یک کد نگیرند
func nextCode(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (string, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('parties:' || $1::text))`, tenantID); err != nil {
		return "", err
	}
	var n int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(code::bigint) FILTER (WHERE code ~ '^[0-9]{1,18}$'), 0) + 1 FROM parties WHERE tenant_id = $1`, tenantID).Scan(&n)
	return fmt.Sprint(n), err
}

// NextCode — پیشنهاد کد برای فرم (قابل ویرایش)
func (s *Service) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var code string
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		code, err = nextCode(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return code, nil
}
