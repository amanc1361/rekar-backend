package invoicing

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type fileFixture struct {
	data         []byte
	saves, opens int
}

func (f *fileFixture) Save(_ context.Context, _, _, _ string, r io.Reader) (string, error) {
	f.saves++
	f.data, _ = io.ReadAll(r)
	return "private/key.pdf", nil
}
func (f *fileFixture) Delete(context.Context, string) error { return nil }
func (f *fileFixture) Open(context.Context, string) (io.ReadCloser, error) {
	f.opens++
	return io.NopCloser(bytes.NewReader(f.data)), nil
}
func (f *fileFixture) URL(string) string { return "" }

type attachmentFixture struct {
	tenant, id uuid.UUID
	name       string
	writes     int
}

func (s *attachmentFixture) AttachmentKey(_ context.Context, tenant, id uuid.UUID) (string, string, string, error) {
	if tenant != s.tenant || id != s.id {
		return "", "", "", apperror.ErrNotFound
	}
	return "private/key.pdf", s.name, "text/html", nil
}
func (s *attachmentFixture) SetAttachment(_ context.Context, _, _ uuid.UUID, _, _, _ string, _ int) (string, error) {
	s.writes++
	return "", nil
}
func uploadRequest(t *testing.T, name string, data []byte, count int) *http.Request {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for i := 0; i < count; i++ {
		f, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(data)
	}
	w.Close()
	r := httptest.NewRequest("POST", "/", &b)
	r.Header.Set("Content-Type", w.FormDataContentType())
	return r
}
func TestAttachmentUploadLimitsAndTenantIsolation(t *testing.T) {
	tn, id := uuid.New(), uuid.New()
	for _, tc := range []struct {
		name          string
		data          []byte
		count, status int
	}{
		{"invoice.pdf", pdfFixture(), 1, 200}, {"invoice.pdf", pdfAtSize(400 << 10), 1, 200}, {"invoice.pdf", bytes.Repeat([]byte("X"), MaxAttachmentBytes+1), 1, 413},
		{"invoice.pdf", pdfFixture(), 2, 400}, {"invoice.exe", []byte("MZpayload"), 1, 400}, {"invoice.pdf", nil, 1, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := &fileFixture{}
			st := &attachmentFixture{tenant: tn, id: id}
			w := httptest.NewRecorder()
			UploadAttachment(w, uploadRequest(t, tc.name, tc.data, tc.count), files, st, tn, id, "sale-invoices")
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if tc.status != 200 && (files.saves != 0 || st.writes != 0) {
				t.Fatal("rejected file persisted")
			}
		})
	}
	files := &fileFixture{}
	st := &attachmentFixture{tenant: tn, id: id}
	w := httptest.NewRecorder()
	UploadAttachment(w, uploadRequest(t, "invoice.pdf", pdfFixture(), 1), files, st, uuid.New(), id, "sale-invoices")
	if w.Code != 404 || files.saves != 0 {
		t.Fatal("cross tenant upload allowed")
	}
}
func TestAttachmentDownloadPrivateHeadersAndIsolation(t *testing.T) {
	tn, id := uuid.New(), uuid.New()
	st := &attachmentFixture{tenant: tn, id: id, name: "فاکتور.pdf"}
	files := &fileFixture{data: pdfFixture()}
	w := httptest.NewRecorder()
	DownloadAttachment(w, httptest.NewRequest("GET", "/", nil), files, st, tn, id)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !bytes.Equal(w.Body.Bytes(), pdfFixture()) {
		t.Fatalf("bad response: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "private, no-store" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal("missing private headers")
	}
	w = httptest.NewRecorder()
	DownloadAttachment(w, httptest.NewRequest("GET", "/", nil), files, st, uuid.New(), id)
	if w.Code != 404 || files.opens != 1 {
		t.Fatal("cross tenant read allowed")
	}
	files.data = bytes.Repeat([]byte("x"), MaxAttachmentBytes+1)
	w = httptest.NewRecorder()
	DownloadAttachment(w, httptest.NewRequest("GET", "/", nil), files, st, tn, id)
	if w.Code != 413 {
		t.Fatal("oversize stored file served")
	}
}

func pdfAtSize(size int) []byte {
	data := bytes.Repeat([]byte(" "), size)
	copy(data, pdfFixture())
	copy(data[len(data)-6:], []byte("%%EOF\n"))
	return data
}
