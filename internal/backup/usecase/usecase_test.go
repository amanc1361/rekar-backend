package usecase

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/backup/domain"
)

type fakeBackupRepo struct {
	rows    map[uuid.UUID]*domain.Backup
	deleted []uuid.UUID
	older   []*domain.Backup
}

func (r *fakeBackupRepo) Create(context.Context, *domain.Backup) error { return nil }
func (r *fakeBackupRepo) GetByID(_ context.Context, id, tenantID uuid.UUID) (*domain.Backup, error) {
	b, ok := r.rows[id]
	if !ok || b.TenantID != tenantID {
		return nil, errors.New("not found")
	}
	return b, nil
}
func (r *fakeBackupRepo) UpdateStatus(context.Context, uuid.UUID, domain.Status, map[string]any) error {
	return nil
}
func (r *fakeBackupRepo) List(context.Context, uuid.UUID, int, int) ([]*domain.Backup, int64, error) {
	return nil, 0, nil
}
func (r *fakeBackupRepo) Delete(_ context.Context, id, _ uuid.UUID) error {
	r.deleted = append(r.deleted, id)
	delete(r.rows, id)
	return nil
}
func (r *fakeBackupRepo) ListOlderThanKeep(context.Context, uuid.UUID, int) ([]*domain.Backup, error) {
	return r.older, nil
}

type fakeStore struct {
	objects   map[string]string
	deleteErr error
}

func (s *fakeStore) Save(context.Context, string, string, string, io.Reader) (string, error) {
	return "", nil
}
func (s *fakeStore) Delete(_ context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.objects, key)
	return nil
}
func (s *fakeStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	v, ok := s.objects[key]
	if !ok {
		return nil, errors.New("no such key")
	}
	return io.NopCloser(strings.NewReader(v)), nil
}

func completedBackup(tenantID uuid.UUID, key string) *domain.Backup {
	return &domain.Backup{
		ID: uuid.New(), TenantID: tenantID, Status: domain.StatusCompleted,
		FilePath: key, FileSizeBytes: 4, CreatedAt: time.Now(),
	}
}

// حذف بکاپ باید شیء storage را هم حذف کند، نه فقط ردیف را.
func TestDeleteRemovesStorageObject(t *testing.T) {
	tenantID := uuid.New()
	b := completedBackup(tenantID, "rekar/backups/"+tenantID.String()+"/abc.zip")
	repo := &fakeBackupRepo{rows: map[uuid.UUID]*domain.Backup{b.ID: b}}
	store := &fakeStore{objects: map[string]string{b.FilePath: "data"}}
	uc := &BackupUseCase{backups: repo, storage: store}

	if err := uc.Delete(context.Background(), b.ID, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.objects[b.FilePath]; ok {
		t.Error("storage object still exists after delete")
	}
	if len(repo.deleted) != 1 {
		t.Errorf("row deletions = %d, want 1", len(repo.deleted))
	}
}

// اگر حذف شیء شکست خورد، ردیف می‌ماند تا حذف دوباره ممکن باشد.
func TestDeleteKeepsRowWhenStorageDeleteFails(t *testing.T) {
	tenantID := uuid.New()
	b := completedBackup(tenantID, "backups/"+tenantID.String()+"/abc.zip")
	repo := &fakeBackupRepo{rows: map[uuid.UUID]*domain.Backup{b.ID: b}}
	store := &fakeStore{objects: map[string]string{b.FilePath: "data"}, deleteErr: errors.New("s3 down")}
	uc := &BackupUseCase{backups: repo, storage: store}

	if err := uc.Delete(context.Background(), b.ID, tenantID); err == nil {
		t.Fatal("expected error")
	}
	if len(repo.deleted) != 0 {
		t.Error("row deleted despite storage delete failure")
	}
}

// دانلود از storage استریم می‌شود و شرکت دیگر به آن نمی‌رسد.
func TestOpenDownloadStreamsAndChecksTenant(t *testing.T) {
	tenantID := uuid.New()
	b := completedBackup(tenantID, "backups/"+tenantID.String()+"/abc.zip")
	repo := &fakeBackupRepo{rows: map[uuid.UUID]*domain.Backup{b.ID: b}}
	store := &fakeStore{objects: map[string]string{b.FilePath: "data"}}
	uc := &BackupUseCase{backups: repo, storage: store}

	rc, filename, size, err := uc.OpenDownload(context.Background(), b.ID, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	body, _ := io.ReadAll(rc)
	if string(body) != "data" || size != 4 || !strings.HasSuffix(filename, ".zip") {
		t.Errorf("body=%q size=%d filename=%q", body, size, filename)
	}
	if _, _, _, err := uc.OpenDownload(context.Background(), b.ID, uuid.New()); err == nil {
		t.Error("other tenant could open backup")
	}
}

// retention هم شیء storage بکاپ‌های قدیمی را حذف می‌کند.
func TestRetentionDeletesStorageObjects(t *testing.T) {
	tenantID := uuid.New()
	old := completedBackup(tenantID, "backups/"+tenantID.String()+"/old.zip")
	repo := &fakeBackupRepo{
		rows:  map[uuid.UUID]*domain.Backup{old.ID: old},
		older: []*domain.Backup{old},
	}
	store := &fakeStore{objects: map[string]string{old.FilePath: "data"}}
	sched := &ScheduleUseCase{backupU: &BackupUseCase{backups: repo, storage: store}}

	sched.applyRetention(context.Background(), tenantID, 5)
	if _, ok := store.objects[old.FilePath]; ok {
		t.Error("retention left storage object behind")
	}
	if len(repo.deleted) != 1 {
		t.Errorf("row deletions = %d, want 1", len(repo.deleted))
	}
}
