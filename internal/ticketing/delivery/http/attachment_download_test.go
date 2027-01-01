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

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
	"github.com/saas-accounting/backend/internal/ticketing/usecase"
)

// ── fakeها ──────────────────────────────────────────────────────────

type fakeTicketRepo struct {
	domain.TicketRepository
	ticket *domain.Ticket
}

func (f fakeTicketRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.Ticket, error) {
	if f.ticket == nil || f.ticket.TenantID != tenantID || f.ticket.ID != id {
		return nil, apperror.New("NOT_FOUND", "یافت نشد", 404)
	}
	return f.ticket, nil
}

type fakeParticipantRepo struct{ domain.ParticipantRepository }

func (fakeParticipantRepo) UserIDs(context.Context, uuid.UUID, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

type fakeAttachmentRepo struct {
	att     *domain.Attachment
	deleted bool
}

func (f *fakeAttachmentRepo) Add(context.Context, *domain.Attachment) error { return nil }
func (f *fakeAttachmentRepo) ListByTicket(_ context.Context, tenantID, ticketID uuid.UUID) ([]domain.Attachment, error) {
	if f.att != nil && f.att.TenantID == tenantID && f.att.TicketID == ticketID {
		return []domain.Attachment{*f.att}, nil
	}
	return nil, nil
}
func (f *fakeAttachmentRepo) GetByID(_ context.Context, tenantID, id uuid.UUID) (*domain.Attachment, error) {
	if f.att == nil || f.att.TenantID != tenantID || f.att.ID != id {
		return nil, apperror.New("NOT_FOUND", "یافت نشد", 404)
	}
	return f.att, nil
}
func (f *fakeAttachmentRepo) Delete(_ context.Context, tenantID, id uuid.UUID) error {
	if f.att == nil || f.att.TenantID != tenantID || f.att.ID != id {
		return apperror.New("NOT_FOUND", "یافت نشد", 404)
	}
	f.deleted = true
	return nil
}

type fakeStorage struct {
	files     map[string]string
	deleted   []string
	deleteErr error
}

func (f *fakeStorage) Save(context.Context, string, string, string, io.Reader) (string, error) {
	return "", nil
}
func (f *fakeStorage) Delete(_ context.Context, key string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, key)
	delete(f.files, key)
	return nil
}
func (f *fakeStorage) Open(_ context.Context, key string) (io.ReadCloser, error) {
	body, ok := f.files[key]
	if !ok {
		return nil, errors.New("no such key")
	}
	return io.NopCloser(strings.NewReader(body)), nil
}
func (f *fakeStorage) URL(key string) string { return "/static/uploads/" + key }

// ── ساخت روتر تست ───────────────────────────────────────────────────

type ticketFixture struct {
	router   http.Handler
	tenantID uuid.UUID
	ticketID uuid.UUID
	attID    uuid.UUID
	owner    uuid.UUID // درخواست‌دهنده‌ی تیکت
	attRepo  *fakeAttachmentRepo
	storage  *fakeStorage
	key      string
}

func newTicketFixture(t *testing.T) *ticketFixture {
	t.Helper()
	f := &ticketFixture{
		tenantID: uuid.New(), ticketID: uuid.New(), attID: uuid.New(), owner: uuid.New(),
	}
	f.key = fmt.Sprintf("ticket-attachments/%s/%s/abc.pdf", f.tenantID, f.ticketID)
	f.storage = &fakeStorage{files: map[string]string{f.key: "PDF-BYTES"}}
	f.attRepo = &fakeAttachmentRepo{att: &domain.Attachment{
		ID: f.attID, TenantID: f.tenantID, TicketID: f.ticketID,
		FileURL: "/static/uploads/" + f.key, StorageKey: f.key,
		FileName: "سند.pdf", ContentType: "application/pdf", SizeBytes: 9,
	}}
	uc := usecase.NewTicketUseCase(
		fakeTicketRepo{ticket: &domain.Ticket{
			ID: f.ticketID, TenantID: f.tenantID, RequesterID: f.owner, Scope: domain.ScopeInternal,
		}},
		nil, fakeParticipantRepo{}, nil, nil, nil, nil,
	)
	uc.SetAttachments(f.attRepo)
	h := NewHandler(uc, nil)
	h.SetStorage(f.storage)

	// احراز/تنانت آزمایشی: هویت و مجوز از هدر تست می‌آید
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if uid, err := uuid.Parse(r.Header.Get("X-Test-User")); err == nil {
				ctx = contextkey.WithUserID(ctx, uid)
			}
			if tid, err := uuid.Parse(r.Header.Get("X-Test-Tenant")); err == nil {
				ctx = contextkey.WithTenantID(ctx, tid)
			}
			ctx = contextkey.WithActiveModules(ctx, []string{"TICKET"})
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

func (f *ticketFixture) do(method, path string, user, tenant uuid.UUID, perms string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("X-Test-User", user.String())
	req.Header.Set("X-Test-Tenant", tenant.String())
	req.Header.Set("X-Test-Perms", perms)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *ticketFixture) downloadPath() string {
	return fmt.Sprintf("/support/tickets/%s/attachments/%s/download", f.ticketID, f.attID)
}

func TestTicketAttachmentDownload(t *testing.T) {
	f := newTicketFixture(t)

	// صاحب تیکت با مجوز خواندن: استریم + هدرهای خصوصی
	rec := f.do("GET", f.downloadPath(), f.owner, f.tenantID, "ticketing:ticket:read")
	if rec.Code != 200 || rec.Body.String() != "PDF-BYTES" {
		t.Fatalf("دانلود = %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control = %q", got)
	}

	// بدون مجوز خواندن: ۴۰۳ روت
	rec = f.do("GET", f.downloadPath(), f.owner, f.tenantID, "ticketing:ticket:create")
	if rec.Code != 403 {
		t.Errorf("بدون مجوز = %d، انتظار 403", rec.Code)
	}

	// کاربر بی‌ربط همان شرکت: دسترسی دیدن تیکت ندارد
	rec = f.do("GET", f.downloadPath(), uuid.New(), f.tenantID, "ticketing:ticket:read")
	if rec.Code != 403 {
		t.Errorf("کاربر بی‌ربط = %d، انتظار 403", rec.Code)
	}

	// شرکت دیگر: پیوست پیدا نمی‌شود
	rec = f.do("GET", f.downloadPath(), f.owner, uuid.New(), "ticketing:ticket:read")
	if rec.Code == 200 {
		t.Error("شرکت دیگر نباید فایل بگیرد")
	}

	// تیکت دیگر در مسیر: ۴۰۴
	other := fmt.Sprintf("/support/tickets/%s/attachments/%s/download", uuid.New(), f.attID)
	rec = f.do("GET", other, f.owner, f.tenantID, "ticketing:ticket:read")
	if rec.Code != 404 {
		t.Errorf("تیکت دیگر = %d، انتظار 404", rec.Code)
	}
}

func TestTicketAttachmentDownloadLegacyRow(t *testing.T) {
	f := newTicketFixture(t)
	// ردیف قدیمی: storage_key ندارد و کلید از file_url درمی‌آید
	f.attRepo.att.StorageKey = ""
	rec := f.do("GET", f.downloadPath(), f.owner, f.tenantID, "ticketing:ticket:read")
	if rec.Code != 200 || rec.Body.String() != "PDF-BYTES" {
		t.Fatalf("ردیف قدیمی = %d %q", rec.Code, rec.Body.String())
	}
}

func TestTicketAttachmentListReturnsDownloadURL(t *testing.T) {
	f := newTicketFixture(t)
	rec := f.do("GET", fmt.Sprintf("/support/tickets/%s/attachments", f.ticketID),
		f.owner, f.tenantID, "ticketing:ticket:read")
	if rec.Code != 200 {
		t.Fatalf("فهرست = %d", rec.Code)
	}
	want := fmt.Sprintf("/api/v1/support/tickets/%s/attachments/%s/download", f.ticketID, f.attID)
	if !strings.Contains(rec.Body.String(), `"download_url":"`+want+`"`) ||
		!strings.Contains(rec.Body.String(), `"file_url":"`+want+`"`) {
		t.Errorf("download_url/file_url درست نیست: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "/static/uploads/") {
		t.Errorf("URL عمومی نباید برگردد: %s", rec.Body.String())
	}
}

func TestTicketAttachmentDeleteRemovesStorageObject(t *testing.T) {
	f := newTicketFixture(t)
	rec := f.do("DELETE", fmt.Sprintf("/support/attachments/%s", f.attID),
		f.owner, f.tenantID, "ticketing:ticket:reply")
	if rec.Code != 204 {
		t.Fatalf("حذف = %d %s", rec.Code, rec.Body.String())
	}
	if !f.attRepo.deleted {
		t.Error("ردیف حذف نشد")
	}
	if len(f.storage.deleted) != 1 || f.storage.deleted[0] != f.key {
		t.Errorf("شیء storage حذف نشد: %v", f.storage.deleted)
	}
}

func TestTicketAttachmentDeleteKeepsRowWhenStorageFails(t *testing.T) {
	f := newTicketFixture(t)
	f.storage.deleteErr = errors.New("s3 down")
	rec := f.do("DELETE", fmt.Sprintf("/support/attachments/%s", f.attID),
		f.owner, f.tenantID, "ticketing:ticket:reply")
	if rec.Code != 500 {
		t.Fatalf("حذف ناموفق storage = %d، انتظار 500", rec.Code)
	}
	if f.attRepo.deleted {
		t.Error("ردیف نباید وقتی فایل حذف نشده پاک شود")
	}
}
