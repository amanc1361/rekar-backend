package usecase

// واگذاری کار و قطع دسترسی‌های جانبی عضوِ خارج‌شونده (حذف، غیرفعال‌سازی یا خروج داوطلبانه).
// ماژول شرکت فقط این قلاب را تعریف می‌کند؛ ماژول‌های دیگر (تیکت، صندوق فروشگاهی) پیاده‌سازی‌شان را در container ثبت
// می‌کنند تا شرکت به آن‌ها وابسته نشود. قلاب‌ها پیش از تغییر عضویت اجرا می‌شوند؛ خطا ← عملیات انجام نمی‌شود.

import (
	"context"

	"github.com/google/uuid"
)

type Offboarder interface {
	OffboardMember(ctx context.Context, tenantID, userID uuid.UUID) error
}

type offboarders []Offboarder

func (o offboarders) run(ctx context.Context, tenantID, userID uuid.UUID) error {
	for _, x := range o {
		if err := x.OffboardMember(ctx, tenantID, userID); err != nil {
			return err
		}
	}
	return nil
}
