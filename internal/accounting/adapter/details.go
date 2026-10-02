package adapter

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/detailcontract"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// DetailService — پیاده‌سازی detailcontract.Service داخل Accounting. ساخت با
// همان مسیر فرم تفصیلی (TafsiliRepository.CreateTx: کد بعدی، قفل، یکتایی).
type DetailService struct {
	tafsilis domain.TafsiliRepository
}

func NewDetailService(tafsilis domain.TafsiliRepository) *DetailService {
	return &DetailService{tafsilis: tafsilis}
}

var _ detailcontract.Service = (*DetailService)(nil)

func (s *DetailService) Create(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind detailcontract.Kind, name string) (*detailcontract.Detail, error) {
	if !kind.Valid() {
		return nil, apperror.New("DETAIL_KIND_INVALID", "رده‌ی تفصیلی نامعتبر است", 400)
	}
	name = strings.TrimSpace(name)
	id, err := s.tafsilis.CreateTx(ctx, tx, &domain.CreateTafsiliInput{TenantID: tenantID, TypeID: int16(kind), Name: name})
	if err != nil {
		return nil, err
	}
	return load(ctx, tx, tenantID, id)
}

func (s *DetailService) Update(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, kind detailcontract.Kind, name string, active bool) (*detailcontract.Detail, error) {
	if !kind.Valid() {
		return nil, apperror.New("DETAIL_KIND_INVALID", "رده‌ی تفصیلی نامعتبر است", 400)
	}
	cur, err := load(ctx, tx, tenantID, id)
	if err != nil {
		return nil, err
	}
	code := cur.Code
	if cur.Kind != kind {
		// تغییر رده: تفصیلیِ دارای سند حسابداری رده عوض نمی‌کند (ردیف‌های سند روی
		// معین‌هایی‌اند که شاید رده‌ی تازه را نپذیرند)؛ کد تازه از بازه‌ی رده‌ی تازه
		if used, err := usedInJournal(ctx, tx, id); err != nil {
			return nil, err
		} else if used {
			return nil, apperror.New("DETAIL_IN_USE", "این طرف حساب در اسناد حسابداری گردش دارد؛ نوع آن قابل تغییر نیست", 409)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tafsili:"+tenantID.String()+fmt.Sprint(int16(kind))); err != nil {
			return nil, err
		}
		var next *string
		if err := tx.QueryRow(ctx, `SELECT next_tafsili_code($1, $2, NULL)`, tenantID, int16(kind)).Scan(&next); err != nil {
			return nil, err
		}
		if next == nil {
			return nil, apperror.New("TAFSILI_CODE_EXHAUSTED", "ظرفیت کد این نوع تفصیلی پر شده است", 409)
		}
		code = *next
	}
	if _, err := tx.Exec(ctx, `UPDATE tafsili_accounts SET type_id = $3, code = $4, name = $5, is_active = $6, updated_at = NOW()
	                          WHERE id = $1 AND tenant_id = $2`, id, tenantID, int16(kind), code, strings.TrimSpace(name), active); err != nil {
		return nil, err
	}
	return load(ctx, tx, tenantID, id)
}

func (s *DetailService) Delete(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) error {
	if used, err := usedInJournal(ctx, tx, id); err != nil {
		return err
	} else if used {
		return apperror.New("DETAIL_IN_USE", "این طرف حساب در اسناد حسابداری گردش دارد و حذف نمی‌شود؛ آن را غیرفعال کنید", 409)
	}
	_, err := tx.Exec(ctx, `DELETE FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	return err
}

func usedInJournal(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var used bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM journal_line_tafsilis WHERE tafsili_id = $1)`, id).Scan(&used)
	return used, err
}

func load(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (*detailcontract.Detail, error) {
	d := &detailcontract.Detail{ID: id}
	var t int16
	err := tx.QueryRow(ctx, `SELECT code, name, type_id, is_active FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2`, id, tenantID).
		Scan(&d.Code, &d.Name, &t, &d.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("DETAIL_NOT_FOUND", "تفصیلی یافت نشد", 404)
	}
	d.Kind = detailcontract.Kind(t)
	return d, err
}
