package middleware

import (
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// LegacyWriteClosed — ورودی نوشتنی سیستم قدیمی (فروش/قیمت‌گذاری/بازاریاب
// قدیمی) بسته است: ساخت، ویرایش و حذف جدید رد می‌شود، ولی خواندن داده‌ی
// تاریخی از GETهای همان مسیرها سر جایش می‌ماند و هیچ داده‌ای حذف نمی‌شود.
// دلیل بستن به‌جای گیت ماژول: ماژول SAL همان ماژول زنده‌ی فروشگاه است و
// گیت آن جلوی مشتری فروشگاه را نمی‌گیرد؛ لیست قیمت و کوپن قدیمی هم روی
// جدول مشترک زنده‌اند و حذف/ویرایششان قیمت و کوپن فروش زنده را خراب می‌کند.
func LegacyWriteClosed(w http.ResponseWriter, r *http.Request) {
	response.Error(w, apperror.New(
		"LEGACY_CLOSED",
		"این بخش قدیمی است و ثبت، ویرایش یا حذف جدید در آن بسته شده است؛ داده‌های قبلی فقط قابل مشاهده‌اند",
		http.StatusGone,
	))
}
