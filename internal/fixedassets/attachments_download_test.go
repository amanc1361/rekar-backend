package fixedassets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

type fakeFAAttachmentStore struct {
	att       *Attachment
	tenantID  uuid.UUID
	deleted   bool
	deleteErr error
}

func (f *fakeFAAttachmentStore) match(tenantID, assetID, id uuid.UUID) bool {
	return f.att != nil && f.tenantID == tenantID && f.att.AssetID == assetID && f.att.ID == id
}
func (f *fakeFAAttachmentStore) list(_ context.Context, tenantID, assetID uuid.UUID) ([]*Attachment, error) {
	if f.att != nil && f.tenantID == tenantID && f.att.AssetID == assetID {
		return []*Attachment{f.att}, nil
	}
	return []*Attachment{}, nil
}
func (f *fakeFAAttachmentStore) get(_ context.Context, tenantID, assetID, id uuid.UUID) (*Attachment, error) {
	if !f.match(tenantID, assetID, id) {
		return nil, notFound("پیوست")
	}
	return f.att, nil
}
func (f *fakeFAAttachmentStore) insert(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, *Attachment) error {
	return nil
}
func (f *fakeFAAttachmentStore) deleteRow(_ context.Context, tenantID, assetID, id uuid.UUID) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if !f.match(tenantID, assetID, id) {
		return notFound("پیوست")
	}
	f.deleted = true
	return nil
}

type fakeFAStorage struct {
	files     map[string]string
	deleted   []string
	deleteErr error
}

func (f *fakeFAStorage) Save(context.Context, string, string, string, io.Reader) (string, error) {
	return "", nil
}
func (f *fakeFAStorage) Delete(_ context.Context, key string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, key)
	delete(f.files, key)
	return nil
}
func (f *fakeFAStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	body, ok := f.files[key]
	if !ok {
		return nil, errors.New("no such key")
	}
	return io.NopCloser(strings.NewReader(body)), nil
}
func (f *fakeFAStorage) URL(key string) string { return "/static/uploads/" + key }

type faFixture struct {
	router   http.Handler
	tenantID uuid.UUID
	assetID  uuid.UUID
	attID    uuid.UUID
	store    *fakeFAAttachmentStore
	storage  *fakeFAStorage
	key      string
}

func newFAFixture() *faFixture {
	f := &faFixture{tenantID: uuid.New(), assetID: uuid.New(), attID: uuid.New()}
	f.key = fmt.Sprintf("fixed-assets/%s/%s/invoice.pdf", f.tenantID, f.assetID)
	f.storage = &fakeFAStorage{files: map[string]string{f.key: "PDF-BYTES"}}
	att := &Attachment{
		ID: f.attID, AssetID: f.assetID, Kind: "invoice", FileName: "فاکتور.pdf",
		ContentType: "application/pdf", SizeBytes: 9, fileKey: f.key,
	}
	att.fillDownloadURL()
	f.store = &fakeFAAttachmentStore{att: att, tenantID: f.tenantID}
	h := NewHandler(&Service{atts: f.store})
	h.SetStorage(f.storage)
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if tid, err := uuid.Parse(r.Header.Get("X-Test-Tenant")); err == nil {
				ctx = contextkey.WithTenantID(ctx, tid)
			}
			ctx = contextkey.WithActiveModules(ctx, []string{"FA"})
			if perms := r.Header.Get("X-Test-Perms"); perms != "" {
				ctx = contextkey.WithPermissions(ctx, strings.Split(perms, ","))
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	r := chi.NewRouter()
	h.RegisterRoutes(r, mw, mw)
	f.router = r
	return f
}

func (f *faFixture) do(method, path string, tenant uuid.UUID, perms string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("X-Test-Tenant", tenant.String())
	req.Header.Set("X-Test-Perms", perms)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *faFixture) downloadPath() string {
	return fmt.Sprintf("/fixed-assets/assets/%s/attachments/%s/download", f.assetID, f.attID)
}

func TestFixedAssetAttachmentDownload(t *testing.T) {
	f := newFAFixture()

	rec := f.do("GET", f.downloadPath(), f.tenantID, "fa:asset:read")
	if rec.Code != 200 || rec.Body.String() != "PDF-BYTES" {
		t.Fatalf("دانلود = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	// بدون مجوز خواندن دارایی
	rec = f.do("GET", f.downloadPath(), f.tenantID, "fa:asset:create")
	if rec.Code != 403 {
		t.Errorf("بدون مجوز = %d، انتظار 403", rec.Code)
	}

	// شرکت دیگر
	rec = f.do("GET", f.downloadPath(), uuid.New(), "fa:asset:read")
	if rec.Code == 200 {
		t.Error("شرکت دیگر نباید فایل بگیرد")
	}

	// دارایی دیگر
	other := fmt.Sprintf("/fixed-assets/assets/%s/attachments/%s/download", uuid.New(), f.attID)
	rec = f.do("GET", other, f.tenantID, "fa:asset:read")
	if rec.Code == 200 {
		t.Error("پیوست دارایی دیگر نباید از این مسیر باز شود")
	}
}

func TestFixedAssetAttachmentListReturnsDownloadURL(t *testing.T) {
	f := newFAFixture()
	rec := f.do("GET", fmt.Sprintf("/fixed-assets/assets/%s/attachments", f.assetID), f.tenantID, "fa:asset:read")
	if rec.Code != 200 {
		t.Fatalf("فهرست = %d %s", rec.Code, rec.Body.String())
	}
	want := fmt.Sprintf("/api/v1/fixed-assets/assets/%s/attachments/%s/download", f.assetID, f.attID)
	if !strings.Contains(rec.Body.String(), `"download_url":"`+want+`"`) ||
		!strings.Contains(rec.Body.String(), `"url":"`+want+`"`) {
		t.Errorf("download_url/url درست نیست: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "/static/uploads/") {
		t.Errorf("URL عمومی نباید برگردد: %s", rec.Body.String())
	}
}

func TestFixedAssetAttachmentDeleteRemovesStorageObjectFirst(t *testing.T) {
	f := newFAFixture()
	path := fmt.Sprintf("/fixed-assets/assets/%s/attachments/%s", f.assetID, f.attID)
	rec := f.do("DELETE", path, f.tenantID, "fa:asset:update")
	if rec.Code != 204 {
		t.Fatalf("حذف = %d %s", rec.Code, rec.Body.String())
	}
	if !f.store.deleted || len(f.storage.deleted) != 1 || f.storage.deleted[0] != f.key {
		t.Errorf("ردیف/شیء حذف نشد: row=%v objects=%v", f.store.deleted, f.storage.deleted)
	}

	// شکست حذف فایل: ردیف می‌ماند
	f2 := newFAFixture()
	f2.storage.deleteErr = errors.New("s3 down")
	rec = f2.do("DELETE", fmt.Sprintf("/fixed-assets/assets/%s/attachments/%s", f2.assetID, f2.attID),
		f2.tenantID, "fa:asset:update")
	if rec.Code != 500 || f2.store.deleted {
		t.Errorf("شکست storage = %d rowDeleted=%v، انتظار 500 و ردیف سالم", rec.Code, f2.store.deleted)
	}
}
