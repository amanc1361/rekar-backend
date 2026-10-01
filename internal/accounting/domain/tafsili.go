package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── سرفصل تفصیلی ──────────────────────────────────────────────────
//
// سطح چهارم کدینگ (گروه ← کل ← معین ← تفصیلی). دو گونه دارد:
//
//   - وابسته به معین (TypeID = 0): فقط زیر یک معین مشخص قابل استفاده است.
//   - نوع‌دار (TypeID ≠ 0): به هیچ معینی بسته نیست؛ هر معینی که آن نوع را
//     در انواع مجازش داشته باشد به آن دسترسی دارد. مثلاً «خریداران متفرقه»
//     (نوع ۱۱) زیر همه‌ی معین‌های اشخاص قابل انتخاب است.
//
// این قاعده در دیتابیس هم با CHECK اجباری است (migration 098).

// TafsiliTypeDependent — نوع «وابسته به معین»
const TafsiliTypeDependent int16 = 0

// TafsiliType — نوع تفصیلی. سراسری است و فقط مدیر پلتفرم تغییرش می‌دهد.
type TafsiliType struct {
	ID        int16
	Name      string
	SortOrder int16
}

// Tafsili — یک سرفصل تفصیلی
type Tafsili struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	TypeID   int16
	TypeName string
	// فقط برای تفصیلی وابسته (TypeID = 0)
	MoenID   *uuid.UUID
	MoenCode string
	MoenName string
	Code     string // هفت رقم
	Name     string
	// Rsv — کنترلی و پنهان: ساخته‌ی برنامه یا ماژول‌ها. ویرایش و حذفش
	// نیازمند تأیید صریح است.
	Rsv       bool
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FullTafsiliCode — کد کامل تفصیلی در بافت یک معین: «کد معین-کد تفصیلی»
func FullTafsiliCode(moenCode, tafsiliCode string) string {
	if moenCode == "" {
		return tafsiliCode
	}
	return moenCode + "-" + tafsiliCode
}

// LineTafsili — تفصیلی ثبت‌شده روی یک ردیف سند
type LineTafsili struct {
	TafsiliID uuid.UUID
	TypeID    int16
	Code      string
	Name      string
}

type TafsiliFilter struct {
	TypeID     *int16
	MoenID     *uuid.UUID // فقط تفصیلی‌های وابسته به این معین
	Search     string     // روی کد و نام
	ActiveOnly bool
	Limit      int
}

type CreateTafsiliInput struct {
	TenantID uuid.UUID
	TypeID   int16
	MoenID   *uuid.UUID // الزامی اگر TypeID = 0، و باید خالی باشد در غیر این صورت
	Code     string     // خالی = کد بعدی خودکار
	Name     string
	Rsv      bool
}

type TafsiliRepository interface {
	// SetMoenTypesTx — انواع تفصیلی مجاز معین در تراکنش فراخوان
	SetMoenTypesTx(ctx context.Context, tx pgx.Tx, tenantID, moenID uuid.UUID, types []int16) error
	ListTypes(ctx context.Context) ([]*TafsiliType, error)
	List(ctx context.Context, tenantID uuid.UUID, f TafsiliFilter) ([]*Tafsili, error)
	// ListAccessibleForMoen — تفصیلی‌هایی که روی این معین قابل ثبت‌اند:
	// وابسته‌های خودش + نوع‌دارهایی که نوعشان در انواع مجاز معین است.
	ListAccessibleForMoen(ctx context.Context, tenantID, moenID uuid.UUID, search string, limit int) ([]*Tafsili, error)
	// AccessibleTypes — از میان ids، کدام‌ها روی این معین مجازند و نوع هر کدام (یک کوئری)
	AccessibleTypes(ctx context.Context, tenantID, moenID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int16, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Tafsili, error)
	Create(ctx context.Context, in *CreateTafsiliInput) (*Tafsili, error)
	// CreateTx — ساخت داخل تراکنش فراخوان؛ commit با فراخوان است
	CreateTx(ctx context.Context, tx pgx.Tx, in *CreateTafsiliInput) (uuid.UUID, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, name string, isActive bool) (*Tafsili, error)
	// Delete — اگر در سندی استفاده شده باشد رد می‌شود
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	// MoenTypes / SetMoenTypes — انواع تفصیلی مجاز یک معین
	MoenTypes(ctx context.Context, tenantID, moenID uuid.UUID) ([]int16, error)
	SetMoenTypes(ctx context.Context, tenantID, moenID uuid.UUID, types []int16) error
}

// ErrTafsiliTypeNotFound — نوع تفصیلی ناموجود
var ErrTafsiliTypeNotFound = apperror.New("TAFSILI_TYPE_NOT_FOUND", "نوع تفصیلی پیدا نشد", 404)
