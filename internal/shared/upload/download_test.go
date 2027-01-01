package upload

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeStorage struct{ publicURL string }

func (f fakeStorage) Save(context.Context, string, string, string, io.Reader) (string, error) {
	return "", nil
}
func (f fakeStorage) Delete(context.Context, string) error { return nil }
func (f fakeStorage) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (f fakeStorage) URL(key string) string {
	if key == "" {
		return ""
	}
	return f.publicURL + "/" + strings.TrimLeft(key, "/")
}

func TestServeDownloadHeadersAndSafeName(t *testing.T) {
	rec := httptest.NewRecorder()
	ServeDownload(rec, io.NopCloser(strings.NewReader("hello")),
		"../../گزارش \"نهایی\"\r\n.pdf", "application/pdf", 5)

	if rec.Body.String() != "hello" {
		t.Fatalf("body = %q", rec.Body.String())
	}
	h := rec.Header()
	if got := h.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("nosniff = %q", got)
	}
	if got := h.Get("Content-Length"); got != "5" {
		t.Errorf("Content-Length = %q", got)
	}
	cd := h.Get("Content-Disposition")
	if !strings.HasPrefix(cd, "attachment;") || strings.ContainsAny(cd, "\r\n") {
		t.Errorf("Content-Disposition ناامن: %q", cd)
	}
	if strings.Contains(cd, "..") || strings.Contains(cd, `filename="گزارش`) {
		t.Errorf("نام فایل پاک‌سازی نشده: %q", cd)
	}
	if !strings.Contains(cd, "filename*=UTF-8''") {
		t.Errorf("filename* ندارد: %q", cd)
	}
}

func TestServeDownloadDowngradesDangerousContentType(t *testing.T) {
	for _, ct := range []string{"text/html", "image/svg+xml", "text/html; charset=utf-8", "", "خراب"} {
		rec := httptest.NewRecorder()
		ServeDownload(rec, io.NopCloser(strings.NewReader("x")), "a.bin", ct, 1)
		if got := rec.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("ct=%q -> %q", ct, got)
		}
	}
	rec := httptest.NewRecorder()
	ServeDownload(rec, io.NopCloser(strings.NewReader("x")), "a.png", "image/png", 1)
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Errorf("image/png -> %q", got)
	}
}

func TestKeyFromStoredURL(t *testing.T) {
	local := fakeStorage{publicURL: "/static/uploads"}
	s3 := fakeStorage{publicURL: "https://cdn.example.com"}
	cases := []struct {
		name   string
		st     fakeStorage
		stored string
		want   string
		ok     bool
	}{
		{"محلی", local, "/static/uploads/ticket-attachments/t1/tk1/abc.pdf",
			"ticket-attachments/t1/tk1/abc.pdf", true},
		{"S3 با namespace", s3, "https://cdn.example.com/rekar/ticket-attachments/t1/tk1/abc.pdf",
			"rekar/ticket-attachments/t1/tk1/abc.pdf", true},
		{"پیکربندی عوض شده", local, "https://old.example.com/files/ticket-attachments/t1/tk1/abc.pdf",
			"ticket-attachments/t1/tk1/abc.pdf", true},
		{"خود کلید", local, "ticket-attachments/t1/tk1/abc.pdf",
			"ticket-attachments/t1/tk1/abc.pdf", true},
		{"پوشه‌ی دیگر", local, "/static/uploads/products/t1/x.png", "", false},
		{"مسیر ناقص", local, "/static/uploads/ticket-attachments/t1", "", false},
		{"خالی", local, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := KeyFromStoredURL(c.st, c.stored, "ticket-attachments")
			if ok != c.ok || got != c.want {
				t.Errorf("= %q,%v انتظار %q,%v", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestKeyBelongsTo(t *testing.T) {
	if !KeyBelongsTo("rekar/ticket-attachments/t1/tk1/a.pdf", "ticket-attachments", "t1", "tk1") {
		t.Error("کلید درست رد شد")
	}
	for _, key := range []string{
		"ticket-attachments/t2/tk1/a.pdf",        // شرکت دیگر
		"ticket-attachments/t1/tk2/a.pdf",        // تیکت دیگر
		"ticket-attachments/t1/tk1",              // بدون فایل
		"../ticket-attachments/t1/tk1/../../etc", // .. در مسیر
		"products/t1/tk1/a.pdf",
	} {
		if KeyBelongsTo(key, "ticket-attachments", "t1", "tk1") {
			t.Errorf("کلید %q نباید قبول شود", key)
		}
	}
}
