package usecase

import (
	"context"
	"encoding/json"
	"io"
	"fmt"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/backup/domain"
	"github.com/saas-accounting/backend/internal/backup/service"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// BackupUseCase — دستی + تهیه + ارسال
type BackupUseCase struct {
	backups  domain.BackupRepository
	sched    domain.ScheduleRepository
	exporter *service.Exporter
	restorer *service.Restorer
	smtp     SMTPConfig
	storage  fileStore // اختیاری — برای آپلود backup به S3/storage
}

// fileStore — زیرمجموعه‌ای از storage.Storage که نیاز داریم (Save/URL/Delete/Open)
type fileStore interface {
	Save(ctx context.Context, prefix, filename, contentType string, reader io.Reader) (string, error)
	URL(key string) string
	Delete(ctx context.Context, key string) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
}

// SetStorage — تزریق اختیاری storage برای آپلود backup ها به S3
func (uc *BackupUseCase) SetStorage(s fileStore) {
	uc.storage = s
}

type SMTPConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	From     string
}

func NewBackupUseCase(
	b domain.BackupRepository,
	s domain.ScheduleRepository,
	exporter *service.Exporter,
	restorer *service.Restorer,
	smtp SMTPConfig,
) *BackupUseCase {
	return &BackupUseCase{
		backups: b, sched: s,
		exporter: exporter, restorer: restorer,
		smtp: smtp,
	}
}

// Create — شروع backup (async دیتابیس، sync عملیات)
func (uc *BackupUseCase) Create(
	ctx context.Context, tenantID uuid.UUID, format domain.Format,
	userID uuid.UUID, scheduled bool, emailTo string,
) (*domain.Backup, error) {
	// نه بیشتر از یک backup در حال اجرا
	now := time.Now()
	retentionDays := 30
	exp := now.AddDate(0, 0, retentionDays)

	b := &domain.Backup{
		TenantID:    tenantID,
		Format:      format,
		Status:      domain.StatusRunning,
		IsScheduled: scheduled,
		CreatedBy:   &userID,
		StartedAt:   &now,
		ExpiresAt:   &exp,
	}
	if err := uc.backups.Create(ctx, b); err != nil {
		return nil, err
	}

	// اجرای backup
	var result *service.Result
	var exportErr error
	switch format {
	case domain.FormatJSON:
		result, exportErr = uc.exporter.ExportJSON(ctx, tenantID)
	case domain.FormatSQL:
		result, exportErr = uc.exporter.ExportSQL(ctx, tenantID)
	default:
		result, exportErr = uc.exporter.ExportJSON(ctx, tenantID)
	}

	if exportErr != nil {
		done := time.Now()
		_ = uc.backups.UpdateStatus(ctx, b.ID, domain.StatusFailed, map[string]any{
			"error_message": exportErr.Error(),
			"completed_at":  done,
		})
		return nil, apperror.New("BACKUP_FAILED", "خطا در تهیه backup: "+exportErr.Error(), 500)
	}

	countsJSON, _ := json.Marshal(result.TableCounts)
	done := time.Now()

	// آپلود فایل backup به storage (S3) در صورت پیکربندی.
	// مسیر محلی را با کلید storage جایگزین می‌کنیم تا backup روی S3 بماند.
	storedPath := result.FilePath
	if uc.storage != nil {
		if key, upErr := uc.uploadBackup(ctx, tenantID, result.FilePath); upErr == nil {
			storedPath = key
			// فایل محلی موقت را حذف می‌کنیم (دیگر روی S3 است)
			_ = os.Remove(result.FilePath)
		}
		// اگر آپلود ناموفق بود، مسیر محلی حفظ می‌شود (non-fatal)
	}

	fields := map[string]any{
		"file_path":       storedPath,
		"file_size_bytes": result.FileSizeBytes,
		"sha256":          result.SHA256,
		"table_counts":    countsJSON,
		"completed_at":    done,
	}

	// اگر email خواسته شد
	if emailTo != "" {
		if err := uc.sendEmail(emailTo, result.FilePath, tenantID); err == nil {
			fields["email_sent_to"] = emailTo
			fields["email_sent_at"] = done
		}
	}

	if err := uc.backups.UpdateStatus(ctx, b.ID, domain.StatusCompleted, fields); err != nil {
		return nil, err
	}

	return uc.backups.GetByID(ctx, b.ID, tenantID)
}

func (uc *BackupUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.Backup, error) {
	return uc.backups.GetByID(ctx, id, tenantID)
}

func (uc *BackupUseCase) List(
	ctx context.Context, tenantID uuid.UUID, page, perPage int,
) ([]*domain.Backup, int64, error) {
	return uc.backups.List(ctx, tenantID, page, perPage)
}

func (uc *BackupUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	b, err := uc.backups.GetByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	// حذف فایل
	_ = service.DeleteFile(b.FilePath)
	return uc.backups.Delete(ctx, id, tenantID)
}

// GetFilePath — برای دانلود، مسیر فایل را برمی‌گرداند
func (uc *BackupUseCase) GetFilePath(ctx context.Context, id, tenantID uuid.UUID) (string, string, error) {
	b, err := uc.backups.GetByID(ctx, id, tenantID)
	if err != nil {
		return "", "", err
	}
	if b.Status != domain.StatusCompleted || b.FilePath == "" {
		return "", "", apperror.New("NOT_READY", "فایل backup هنوز آماده نیست", 400)
	}
	filename := fmt.Sprintf("backup_%s_%s.zip",
		tenantID.String()[:8], b.CreatedAt.Format("20060102_150405"))
	// اگر فایل روی S3 است، file_path یک کلید storage است (نه مسیر محلی).
	// در این حالت os.Stat معنی ندارد و دانلود باید از URL انجام شود.
	if uc.storage != nil && !filepath.IsAbs(b.FilePath) {
		return b.FilePath, filename, nil
	}
	if _, err := os.Stat(b.FilePath); os.IsNotExist(err) {
		return "", "", apperror.New("FILE_GONE", "فایل backup روی سرور یافت نشد", 404)
	}
	return b.FilePath, filename, nil
}

// GetDownloadURL — اگر backup روی S3 است، URL عمومی را برمی‌گرداند (برای redirect).
// در غیر این صورت رشته‌ی خالی برمی‌گرداند (یعنی فایل محلی است و باید serve شود).
func (uc *BackupUseCase) GetDownloadURL(ctx context.Context, id, tenantID uuid.UUID) (string, error) {
	b, err := uc.backups.GetByID(ctx, id, tenantID)
	if err != nil {
		return "", err
	}
	if b.Status != domain.StatusCompleted || b.FilePath == "" {
		return "", apperror.New("NOT_READY", "فایل backup هنوز آماده نیست", 400)
	}
	// کلید storage (مسیر نسبی) و storage پیکربندی‌شده → URL عمومی
	if uc.storage != nil && !filepath.IsAbs(b.FilePath) {
		return uc.storage.URL(b.FilePath), nil
	}
	return "", nil // فایل محلی
}

// SendEmail — ارسال مجدد ایمیل برای backup موجود
func (uc *BackupUseCase) SendEmail(
	ctx context.Context, id, tenantID uuid.UUID, emailTo string,
) error {
	b, err := uc.backups.GetByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	if b.Status != domain.StatusCompleted {
		return apperror.New("NOT_READY", "backup کامل نشده", 400)
	}
	if err := uc.sendEmail(emailTo, b.FilePath, tenantID); err != nil {
		return apperror.New("EMAIL_FAILED", "خطا در ارسال: "+err.Error(), 502)
	}
	now := time.Now()
	return uc.backups.UpdateStatus(ctx, id, domain.StatusCompleted, map[string]any{
		"email_sent_to": emailTo,
		"email_sent_at": now,
	})
}

// Restore — ایجاد tenant جدید از backup
func (uc *BackupUseCase) Restore(
	ctx context.Context, id, tenantID uuid.UUID,
	newTenantName string, ownerUserID uuid.UUID,
) (*service.RestoreResult, error) {
	b, err := uc.backups.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if b.Status != domain.StatusCompleted {
		return nil, apperror.New("NOT_READY", "backup کامل نشده", 400)
	}
	if b.Format != domain.FormatJSON {
		return nil, apperror.New("FORMAT_UNSUPPORTED", "فقط backup های JSON قابل بازیابی هستند", 400)
	}
	if newTenantName == "" {
		return nil, apperror.New("NAME_REQUIRED", "نام شرکت جدید الزامی است", 400)
	}

	// اگر فایل روی S3 است (کلید نسبی)، ابتدا به فایل موقت محلی دانلود می‌کنیم
	localPath := b.FilePath
	if uc.storage != nil && !filepath.IsAbs(b.FilePath) {
		tmpPath, dlErr := uc.downloadToTemp(ctx, b.FilePath)
		if dlErr != nil {
			return nil, apperror.New("DOWNLOAD_FAILED", "خطا در دریافت فایل backup از storage: "+dlErr.Error(), 500)
		}
		defer os.Remove(tmpPath)
		localPath = tmpPath
	}

	return uc.restorer.RestoreFromJSON(ctx, localPath, newTenantName, ownerUserID)
}

func (uc *BackupUseCase) sendEmail(to, filePath string, tenantID uuid.UUID) error {
	return uc.sendEmailRaw(to, filePath, tenantID.String())
}

func (uc *BackupUseCase) sendEmailRaw(to, filePath, tenantID string) error {
	if uc.smtp.Host == "" {
		return fmt.Errorf("تنظیمات SMTP پیکربندی نشده")
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("خواندن فایل backup: %w", err)
	}

	subject := fmt.Sprintf("پشتیبان رکار | شرکت %s | %s",
		tenantID[:8], time.Now().Format("2006-01-02"))

	// MIME multipart برای attachment
	boundary := "BACKUP_BOUNDARY_" + time.Now().Format("20060102150405")
	filename := "backup.zip"
	mime := buildMIMEEmail(to, uc.smtp.From, subject, boundary, filename, data)

	auth := smtp.PlainAuth("", uc.smtp.User, uc.smtp.Password, uc.smtp.Host)
	return smtp.SendMail(
		uc.smtp.Host+":"+uc.smtp.Port,
		auth, uc.smtp.From,
		[]string{to}, []byte(mime),
	)
}

func buildMIMEEmail(to, from, subject, boundary, filename string, attachment []byte) string {
	import64 := func(b []byte) string {
		const base64chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
		var sb strings.Builder
		for i := 0; i < len(b); i += 3 {
			var chunk [3]byte
			n := copy(chunk[:], b[i:])
			v := int(chunk[0])<<16 | int(chunk[1])<<8 | int(chunk[2])
			sb.WriteByte(base64chars[v>>18&0x3F])
			sb.WriteByte(base64chars[v>>12&0x3F])
			if n > 1 {
				sb.WriteByte(base64chars[v>>6&0x3F])
			} else {
				sb.WriteByte('=')
			}
			if n > 2 {
				sb.WriteByte(base64chars[v&0x3F])
			} else {
				sb.WriteByte('=')
			}
			if (i/3+1)%19 == 0 {
				sb.WriteString("\r\n")
			}
		}
		return sb.String()
	}

	return fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\n"+
			"MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n"+
			"--%s\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+
			"پشتیبان داده‌های رکار در پیوست ارسال شد.\r\n\r\n"+
			"--%s\r\nContent-Type: application/zip; name=%s\r\n"+
			"Content-Disposition: attachment; filename=%s\r\n"+
			"Content-Transfer-Encoding: base64\r\n\r\n%s\r\n--%s--",
		from, to, subject, boundary,
		boundary,
		boundary, filename, filename, import64(attachment), boundary,
	)
}

// ─── Schedule UseCase ─────────────────────────────────────────────

type ScheduleUseCase struct {
	sched   domain.ScheduleRepository
	backupU *BackupUseCase
}

func NewScheduleUseCase(s domain.ScheduleRepository, b *BackupUseCase) *ScheduleUseCase {
	return &ScheduleUseCase{sched: s, backupU: b}
}

func (uc *ScheduleUseCase) Get(ctx context.Context, tenantID uuid.UUID) (*domain.Schedule, error) {
	return uc.sched.Get(ctx, tenantID)
}

func (uc *ScheduleUseCase) Save(ctx context.Context, s *domain.Schedule) error {
	if s.RetentionCount < 1 {
		s.RetentionCount = 5
	}
	if s.RunHour < 0 || s.RunHour > 23 {
		s.RunHour = 3
	}
	s.NextRunAt = nextRun(s.Frequency, s.RunHour)
	return uc.sched.Save(ctx, s)
}

// RunDue — اجرای timetick برای scheduled backups (باید از cronjob صدا زده شود)
func (uc *ScheduleUseCase) RunDue(ctx context.Context) error {
	schedules, err := uc.sched.DueSchedules(ctx)
	if err != nil {
		return err
	}
	for _, s := range schedules {
		sysUser := uuid.Nil
		_, backupErr := uc.backupU.Create(ctx, s.TenantID, s.Format, sysUser, true, s.EmailTo)
		// apply retention
		if backupErr == nil && s.RetentionCount > 0 {
			uc.applyRetention(ctx, s.TenantID, s.RetentionCount)
		}
		// به‌روزرسانی next_run
		s.NextRunAt = nextRun(s.Frequency, s.RunHour)
		now := time.Now()
		s.LastRunAt = &now
		_ = uc.sched.Save(ctx, s)
	}
	return nil
}

func (uc *ScheduleUseCase) applyRetention(ctx context.Context, tenantID uuid.UUID, keep int) {
	old, err := uc.backupU.backups.ListOlderThanKeep(ctx, tenantID, keep)
	if err != nil {
		return
	}
	for _, b := range old {
		_ = service.DeleteFile(b.FilePath)
		_ = uc.backupU.backups.Delete(ctx, b.ID, tenantID)
	}
}

// nextRun — محاسبه زمان اجرای بعدی
func nextRun(freq domain.Frequency, hour int) *time.Time {
	now := time.Now().UTC()
	// فردا در ساعت مشخص
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	switch freq {
	case domain.FreqDaily:
		next = next.AddDate(0, 0, 1)
	case domain.FreqWeekly:
		next = next.AddDate(0, 0, 7)
	case domain.FreqMonthly:
		next = next.AddDate(0, 1, 0)
	default:
		next = next.AddDate(0, 0, 7)
	}
	return &next
}

// uploadBackup — فایل backup محلی را به storage (S3) آپلود می‌کند و کلید را برمی‌گرداند.
func (uc *BackupUseCase) uploadBackup(ctx context.Context, tenantID uuid.UUID, localPath string) (string, error) {
	f, err := os.Open(localPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	filename := filepath.Base(localPath)
	contentType := "application/octet-stream"
	if strings.HasSuffix(filename, ".json") {
		contentType = "application/json"
	} else if strings.HasSuffix(filename, ".sql") {
		contentType = "application/sql"
	}

	prefix := "backups/" + tenantID.String()
	key, err := uc.storage.Save(ctx, prefix, filename, contentType, f)
	if err != nil {
		return "", err
	}
	return key, nil
}

// downloadToTemp — فایل را از storage (S3) به یک فایل موقت محلی دانلود می‌کند.
func (uc *BackupUseCase) downloadToTemp(ctx context.Context, key string) (string, error) {
	rc, err := uc.storage.Open(ctx, key)
	if err != nil {
		return "", err
	}
	defer rc.Close()

	tmp, err := os.CreateTemp("", "rekar-restore-*"+filepath.Ext(key))
	if err != nil {
		return "", err
	}
	defer tmp.Close()

	if _, err := io.Copy(tmp, rc); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}
