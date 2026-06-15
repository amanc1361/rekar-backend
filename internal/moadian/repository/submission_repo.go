package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/moadian/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SubmissionRepo struct {
	db *pgxpool.Pool
}

func NewSubmissionRepo(db *pgxpool.Pool) *SubmissionRepo {
	return &SubmissionRepo{db: db}
}

func (r *SubmissionRepo) Create(ctx context.Context, s *domain.Submission) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	// payload های اولیه ممکن است nil باشند (قبل از ارسال پر می‌شوند) —
	// به‌جای NULL، آبجکت خالی ذخیره می‌کنیم تا قید NOT NULL نشکند.
	reqPayload := s.RequestPayload
	if len(reqPayload) == 0 {
		reqPayload = []byte("{}")
	}
	respPayload := s.ResponsePayload
	if len(respPayload) == 0 {
		respPayload = []byte("{}")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO moadian_submissions (
			id, tenant_id, sales_document_id, ino, irtaxid, reference_number,
			status, invoice_type, invoice_subtype,
			request_payload, response_payload, error_code, error_message,
			submitted_at, confirmed_at, created_by
		) VALUES ($1, $2, $3, $4, NULLIF($5,''), NULLIF($6,''), $7, $8, $9,
		          $10, $11, NULLIF($12,''), NULLIF($13,''), $14, $15, $16)`,
		s.ID, s.TenantID, s.SalesDocumentID, s.INO, s.IRTAXID, s.ReferenceNumber,
		s.Status, s.InvoiceType, s.InvoiceSubtype,
		reqPayload, respPayload, s.ErrorCode, s.ErrorMessage,
		s.SubmittedAt, s.ConfirmedAt, s.CreatedBy,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ثبت ارسال مؤدیان")
	}
	return nil
}

func (r *SubmissionRepo) GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.Submission, error) {
	return r.queryOne(ctx, "WHERE id = $1 AND tenant_id = $2", id, tenantID)
}

func (r *SubmissionRepo) GetBySalesDocument(ctx context.Context, salesDocID, tenantID uuid.UUID) (*domain.Submission, error) {
	return r.queryOne(ctx, "WHERE sales_document_id = $1 AND tenant_id = $2", salesDocID, tenantID)
}

func (r *SubmissionRepo) queryOne(ctx context.Context, where string, args ...any) (*domain.Submission, error) {
	s := &domain.Submission{}
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, sales_document_id, ino,
		       COALESCE(irtaxid,''), COALESCE(reference_number,''),
		       status, invoice_type, invoice_subtype,
		       COALESCE(request_payload, '{}'::jsonb), COALESCE(response_payload, '{}'::jsonb),
		       COALESCE(error_code,''), COALESCE(error_message,''),
		       submitted_at, confirmed_at, created_by, created_at, updated_at
		FROM moadian_submissions `+where, args...).Scan(
		&s.ID, &s.TenantID, &s.SalesDocumentID, &s.INO,
		&s.IRTAXID, &s.ReferenceNumber,
		&s.Status, &s.InvoiceType, &s.InvoiceSubtype,
		&s.RequestPayload, &s.ResponsePayload,
		&s.ErrorCode, &s.ErrorMessage,
		&s.SubmittedAt, &s.ConfirmedAt, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrNotFound
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن ارسال مؤدیان")
	}
	return s, nil
}

func (r *SubmissionRepo) List(
	ctx context.Context, tenantID uuid.UUID,
	status *domain.SubmissionStatus, page, perPage int,
) ([]*domain.Submission, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 50
	}
	offset := (page - 1) * perPage

	where := []string{"tenant_id = $1"}
	args := []any{tenantID}
	if status != nil {
		args = append(args, *status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	whereSQL := "WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM moadian_submissions "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در شمارش")
	}

	args = append(args, perPage, offset)
	limitOff := fmt.Sprintf("LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, sales_document_id, ino,
		       COALESCE(irtaxid,''), COALESCE(reference_number,''),
		       status, invoice_type, invoice_subtype,
		       COALESCE(error_code,''), COALESCE(error_message,''),
		       submitted_at, confirmed_at, created_at, updated_at
		FROM moadian_submissions `+whereSQL+`
		ORDER BY created_at DESC
		`+limitOff, args...)
	if err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن")
	}
	defer rows.Close()

	var list []*domain.Submission
	for rows.Next() {
		s := &domain.Submission{}
		if err := rows.Scan(
			&s.ID, &s.TenantID, &s.SalesDocumentID, &s.INO,
			&s.IRTAXID, &s.ReferenceNumber,
			&s.Status, &s.InvoiceType, &s.InvoiceSubtype,
			&s.ErrorCode, &s.ErrorMessage,
			&s.SubmittedAt, &s.ConfirmedAt, &s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در scan")
		}
		list = append(list, s)
	}
	return list, total, nil
}

func (r *SubmissionRepo) UpdateStatus(
	ctx context.Context, id uuid.UUID,
	status domain.SubmissionStatus, fields map[string]any,
) error {
	parts := []string{"status = $2", "updated_at = NOW()"}
	args := []any{id, status}
	i := 3
	for k, v := range fields {
		parts = append(parts, fmt.Sprintf("%s = $%d", k, i))
		args = append(args, v)
		i++
	}
	q := fmt.Sprintf("UPDATE moadian_submissions SET %s WHERE id = $1", strings.Join(parts, ", "))
	_, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در به‌روزرسانی")
	}
	return nil
}

// NextSerial — شماره‌ی ترتیبی بعدی صورتحساب برای مؤدی.
// مبنا: تعداد کل submission های قبلی + 1. (برای محیط production بهتر است
// از یک sequence اختصاصی استفاده شود تا با حذف رکوردها دچار تکرار نشود،
// ولی برای شروع همین کافی است چون submission ها حذف نمی‌شوند.)
func (r *SubmissionRepo) NextSerial(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx,
		`SELECT COALESCE(COUNT(*), 0) + 1 FROM moadian_submissions WHERE tenant_id = $1`,
		tenantID,
	).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}
