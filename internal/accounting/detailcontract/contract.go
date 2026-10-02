// Package detailcontract — قرارداد عمومی Accounting برای تفصیلیِ موجودیت‌های
// ماژول‌های دیگر (مثلاً طرف حساب در Store).
//
// Accounting مستقل است و هیچ ماژولی را نمی‌شناسد؛ ماژول مصرف‌کننده فقط از این
// قرارداد استفاده می‌کند و هرگز جدول‌های حسابداری را مستقیم نمی‌نویسد. نوع‌ها،
// کدگذاری و قواعد تفصیلی مال Accounting است.
package detailcontract

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Kind — رده‌ی تفصیلی (شناسه‌ی نوع تفصیلی در Accounting). فقط این‌ها از بیرون
// قابل استفاده‌اند؛ نگاشت مرکزی، بدون عدد جادویی پراکنده.
type Kind int16

const (
	KindBuyerSeller Kind = 11 // خریدار/فروشنده
	KindMarketer    Kind = 12 // بازاریاب
	KindEmployee    Kind = 14 // کارکنان
)

func (k Kind) Valid() bool {
	return k == KindBuyerSeller || k == KindMarketer || k == KindEmployee
}

// Detail — تفصیلی ساخته‌شده یا به‌روزشده
type Detail struct {
	ID       uuid.UUID
	Code     string // کد را فقط Accounting می‌سازد
	Name     string
	Kind     Kind
	IsActive bool
}

// Service — در تراکنش فراخوان اجرا می‌شود تا ساخت موجودیت و تفصیلی‌اش اتمی باشد
// (هر دو ماژول یک دیتابیس دارند؛ بدون saga یا تراکنش توزیع‌شده).
type Service interface {
	// Create — تفصیلی تازه با کد بعدی همان رده
	Create(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind Kind, name string) (*Detail, error)
	// Update — نام، فعال بودن و رده؛ تغییر رده برای تفصیلیِ دارای سند رد می‌شود
	Update(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, kind Kind, name string, active bool) (*Detail, error)
	// Delete — فقط تفصیلیِ بدون سند حسابداری
	Delete(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) error
}
