package http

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

	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

type fakeSalesAttachmentRepo struct {
	att     *domain.SalesLineAttachment
	docID   uuid.UUID
	deleted bool
}

func (f *fakeSalesAttachmentRepo) ListByDocument(_ context.Context, tenantID, docID uuid.UUID) ([]*domain.SalesLineAttachment, error) {
	if f.att.TenantID == tenantID && f.docID == docID {
		return []*domain.SalesLineAttachment{f.att}, nil
	}
	return nil, nil
}
func (f *fakeSalesAttachmentRepo) GetByDocument(_ context.Context, tenantID, docID, id uuid.UUID) (*domain.SalesLineAttachment, error) {
	if f.att.TenantID != tenantID || f.docID != docID || f.att.ID != id {
		return nil, apperror.ErrNotFound
	}
	return f.att, nil
}
func (f *fakeSalesAttachmentRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.SalesLineAttachment, error) {
	if f.att.TenantID != tenantID || f.att.ID != id {
		return nil, apperror.ErrNotFound
	}
	return f.att, nil
}
func (f *fakeSalesAttachmentRepo) Create(_ context.Context, a *domain.SalesLineAttachment) (*domain.SalesLineAttachment, error) {
	return a, nil
}
func (f *fakeSalesAttachmentRepo) Delete(_ context.Context, tenantID, id uuid.UUID) (*domain.SalesLineAttachment, error) {
	if f.att.TenantID != tenantID || f.att.ID != id {
		return nil, apperror.ErrNotFound
	}
	f.deleted = true
	return f.att, nil
}

type fakeSalesStorage struct {
	files     map[string]string
	deleted   []string
	deleteErr error
}

func (f *fakeSalesStorage) Save(context.Context, string, string, string, io.Reader) (string, error) {
	return "", nil
}
func (f *fakeSalesStorage) Delete(_ context.Context, key string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, key)
	delete(f.files, key)
	return nil
}
func (f *fakeSalesStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	body, ok := f.files[key]
	if !ok {
		return nil, errors.New("no such key")
	}
	return io.NopCloser(strings.NewReader(body)), nil
}
func (f *fakeSalesStorage) URL(key string) string { return "/static/uploads/" + key }

type salesFixture struct {
	router   http.Handler
	tenantID uuid.UUID
	docID    uuid.UUID
	attID    uuid.UUID
	repo     *fakeSalesAttachmentRepo
	storage  *fakeSalesStorage
	key      string
}

func newSalesFixture() *salesFixture {
	f := &salesFixture{tenantID: uuid.New(), docID: uuid.New(), attID: uuid.New()}
	f.key = fmt.Sprintf("sales-attachments/%s/%s/design.png", f.tenantID, f.docID)
	f.storage = &fakeSalesStorage{files: map[string]string{f.key: "PNG-BYTES"}}
	f.repo = &fakeSalesAttachmentRepo{docID: f.docID, att: &domain.SalesLineAttachment{
		ID: f.attID, TenantID: f.tenantID, LineID: uuid.New(),
		FileName: "طرح.png", FileURL: "/static/uploads/" + f.key, StorageKey: f.key,
		ContentType: "image/png", SizeBytes: 9,
	}}
	h := &Handler{}
	h.SetAttachments(f.storage, f.repo)
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if tid, err := uuid.Parse(r.Header.Get("X-Test-Tenant")); err == nil {
				ctx = contextkey.WithTenantID(ctx, tid)
			}
			ctx = contextkey.WithActiveModules(ctx, []string{"SAL"})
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

func (f *salesFixture) do(method, path string, tenant uuid.UUID, perms string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("X-Test-Tenant", tenant.String())
	req.Header.Set("X-Test-Perms", perms)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *salesFixture) downloadPath() string {
	return fmt.Sprintf("/sales/documents/%s/attachments/%s/download", f.docID, f.attID)
}

func TestSalesAttachmentDownload(t *testing.T) {
	f := newSalesFixture()

	rec := f.do("GET", f.downloadPath(), f.tenantID, "sales:invoice:read")
	if rec.Code != 200 || rec.Body.String() != "PNG-BYTES" {
		t.Fatalf("دانلود = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	// بدون مجوز خواندن فاکتور
	rec = f.do("GET", f.downloadPath(), f.tenantID, "sales:invoice:create")
	if rec.Code != 403 {
		t.Errorf("بدون مجوز = %d، انتظار 403", rec.Code)
	}

	// شرکت دیگر
	rec = f.do("GET", f.downloadPath(), uuid.New(), "sales:invoice:read")
	if rec.Code == 200 {
		t.Error("شرکت دیگر نباید فایل بگیرد")
	}

	// سند دیگر
	other := fmt.Sprintf("/sales/documents/%s/attachments/%s/download", uuid.New(), f.attID)
	rec = f.do("GET", other, f.tenantID, "sales:invoice:read")
	if rec.Code == 200 {
		t.Error("پیوست سند دیگر نباید از این مسیر باز شود")
	}
}

func TestSalesAttachmentListReturnsDownloadURL(t *testing.T) {
	f := newSalesFixture()
	rec := f.do("GET", fmt.Sprintf("/sales/documents/%s/attachments", f.docID), f.tenantID, "sales:invoice:read")
	if rec.Code != 200 {
		t.Fatalf("فهرست = %d", rec.Code)
	}
	want := fmt.Sprintf("/api/v1/sales/documents/%s/attachments/%s/download", f.docID, f.attID)
	if !strings.Contains(rec.Body.String(), `"download_url":"`+want+`"`) ||
		!strings.Contains(rec.Body.String(), `"file_url":"`+want+`"`) {
		t.Errorf("download_url/file_url درست نیست: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "/static/uploads/") {
		t.Errorf("URL عمومی نباید برگردد: %s", rec.Body.String())
	}
}

func TestSalesAttachmentDeleteClosedAsLegacyWrite(t *testing.T) {
	// فاز ۱: حذف پیوست فروش قدیمی نوشتنیِ سیستم قدیمی است و با 410 بسته شده؛
	// نه ردیف حذف می‌شود نه شیء storage. دانلود تاریخی باز می‌ماند.
	f := newSalesFixture()
	rec := f.do("DELETE", fmt.Sprintf("/sales/attachments/%s", f.attID), f.tenantID, "sales:invoice:update")
	if rec.Code != 410 {
		t.Fatalf("حذف پیوست قدیمی = %d %s، انتظار 410", rec.Code, rec.Body.String())
	}
	if f.repo.deleted || len(f.storage.deleted) != 0 {
		t.Errorf("چیزی نباید حذف شود: row=%v objects=%v", f.repo.deleted, f.storage.deleted)
	}
}
