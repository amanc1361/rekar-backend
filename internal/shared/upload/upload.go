// Package upload — اعتبارسنجی مشترک فایل‌های پیوست (پیوست سند حسابداری، فاکتور خرید، …):
// فهرست مجاز پسوند، نوع محتوای ذخیره‌شده (از پسوند، نه سربرگ قابل‌جعل کلاینت) و بررسی
// محتوا (فایل اجرایی تغییرنام‌داده به .pdf رد می‌شود). ذخیره‌سازی با pkg/storage است.
package upload

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type kind struct {
	contentType string
	sniff       []string
}

// Types — پسوند مجاز → نوع محتوا و پیشوند مورد انتظار در بررسی محتوا
var Types = map[string]kind{
	".pdf":  {"application/pdf", []string{"application/pdf"}},
	".jpg":  {"image/jpeg", []string{"image/jpeg"}},
	".jpeg": {"image/jpeg", []string{"image/jpeg"}},
	".png":  {"image/png", []string{"image/png"}},
	".webp": {"image/webp", []string{"image/webp"}},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", []string{"application/zip"}},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", []string{"application/zip"}},
	".xls":  {"application/vnd.ms-excel", []string{"application/octet-stream"}},
	".doc":  {"application/msword", []string{"application/octet-stream"}},
}

// Validate — پسوند مجاز و محتوای سازگار؛ نوع محتوای ذخیره‌شونده را برمی‌گرداند
func Validate(filename string, data []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	k, ok := Types[ext]
	if !ok {
		return "", apperror.New("INVALID_FILE_TYPE", "نوع فایل مجاز نیست (PDF، تصویر، Excel یا Word)", 400)
	}
	if len(data) == 0 {
		return "", apperror.New("NO_FILE", "فایل خالی یا ناخواناست", 400)
	}
	sniffed := http.DetectContentType(data)
	for _, p := range k.sniff {
		if strings.HasPrefix(sniffed, p) {
			return k.contentType, nil
		}
	}
	return "", apperror.New("INVALID_FILE_CONTENT", "محتوای فایل با نوع آن ("+ext+") نمی‌خواند", 400)
}
