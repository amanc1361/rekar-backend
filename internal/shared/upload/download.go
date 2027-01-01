package upload

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/saas-accounting/backend/pkg/storage"
)

// ServeDownload — استریم فایل خصوصی در پاسخ احرازشده.
//
// همیشه attachment است (نه inline): نوع محتوای ذخیره‌شده از سربرگ کلاینت
// آمده و قابل جعل است؛ نمایش inline روی دامنه‌ی خود اپ راه XSS می‌شد.
// فرانت‌اند برای پیش‌نمایش تصویر باید فایل را با هدر احراز بگیرد و blob
// بسازد. نام فایل هم از ورودی کاربر است، پس فقط نام پایه و بدون کوتیشن و
// CRLF در سربرگ می‌نشیند و نسخه‌ی UTF-8 آن جدا داده می‌شود.
func ServeDownload(w http.ResponseWriter, rc io.ReadCloser, fileName, contentType string, size int64) {
	defer rc.Close()
	name := safeDownloadName(fileName)
	w.Header().Set("Content-Type", safeDownloadContentType(contentType))
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiFallbackName(name), url.PathEscape(name)))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if size > 0 {
		w.Header().Set("Content-Length", fmt.Sprint(size))
	}
	_, _ = io.Copy(w, rc)
}

func safeDownloadName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		return "attachment"
	}
	return name
}

// asciiFallbackName — نسخه‌ی ASCII نام برای کلاینت‌های قدیمی؛ حروف غیر
// ASCII با _ جایگزین می‌شوند و نام اصلی در filename* می‌آید.
func asciiFallbackName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r >= 0x20 && r < 0x7f && r != '"' && r != '\\' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if strings.Trim(b.String(), "._") == "" {
		return "attachment"
	}
	return b.String()
}

// safeDownloadContentType — نوع ذخیره‌شده فقط اگر بی‌خطر باشد برمی‌گردد؛
// HTML/SVG و هر مقدار خراب به octet-stream تنزل می‌کند.
func safeDownloadContentType(ct string) string {
	ct = strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch ct {
	case "", "text/html", "application/xhtml+xml", "image/svg+xml", "text/javascript", "application/javascript":
		return "application/octet-stream"
	}
	for _, r := range ct {
		if r < 0x21 || r > 0x7e {
			return "application/octet-stream"
		}
	}
	if !strings.Contains(ct, "/") {
		return "application/octet-stream"
	}
	return ct
}

// KeyFromStoredURL — کلید storage را از URL عمومیِ ذخیره‌شده در ردیف‌های
// قدیمی درمی‌آورد (پیش از آنکه کلید جدا ذخیره شود). marker پوشه‌ی خصوصی
// است، مثل ticket-attachments؛ کلید برگشتی باید دقیقاً زیر همان پوشه و
// بدون .. باشد، وگرنه ok=false.
//
// اول پیشوند عمومیِ storage فعلی از URL کم می‌شود تا namespace باکت S3
// (مثل rekar/) حفظ شود؛ اگر نشد (پیکربندی عوض شده) از خود marker شروع
// می‌کنیم که روی ذخیره‌ی محلی دقیق است.
func KeyFromStoredURL(st storage.Storage, stored, marker string) (string, bool) {
	stored = strings.TrimSpace(stored)
	if stored == "" || marker == "" {
		return "", false
	}
	if u, err := url.PathUnescape(stored); err == nil {
		stored = u
	}
	key := ""
	if st != nil {
		if base := strings.TrimSuffix(st.URL("\x00probe"), "\x00probe"); base != "" && strings.HasPrefix(stored, base) {
			key = strings.TrimPrefix(stored, base)
		}
	}
	if key == "" {
		if i := strings.Index(stored, "/"+marker+"/"); i >= 0 {
			key = stored[i+1:]
		} else if strings.HasPrefix(stored, marker+"/") {
			key = stored
		} else {
			return "", false
		}
	}
	key = path.Clean("/" + key)
	key = strings.TrimPrefix(key, "/")
	parts := strings.Split(key, "/")
	for i, p := range parts {
		if p == marker {
			// marker/<tenant>/<parent>/<file> — کمتر از این یعنی مسیر ناقص
			if len(parts)-i < 4 {
				return "", false
			}
			return key, true
		}
	}
	return "", false
}

// KeyBelongsTo — آیا کلید دقیقاً زیر marker/<tenant>/<parent>/ است؟ لایه‌ی
// دوم مالکیت: حتی اگر ردیف دیتابیس دست‌کاری شده باشد، فایل شرکت یا
// موجودیت دیگر از این endpoint باز نمی‌شود.
func KeyBelongsTo(key, marker, tenantID, parentID string) bool {
	parts := strings.Split(path.Clean("/"+key), "/")
	for i, p := range parts {
		if p != marker {
			continue
		}
		return len(parts)-i >= 4 && parts[i+1] == tenantID && parts[i+2] == parentID
	}
	return false
}
