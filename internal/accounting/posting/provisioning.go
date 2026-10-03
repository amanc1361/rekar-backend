package posting

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ════════════════════════════════════════════════════════════════════
// DetailProvisioning — ساخت تفصیلی برای موجودیت‌هایی که ذاتاً تفصیلی دارند
//
// هنگام ساخت موجودیت (نه هنگام اولین سند) تفصیلی نوع‌دارش ساخته و شناسه‌اش
// در ستون accounting_detail_id خود موجودیت ذخیره می‌شود. همه‌چیز در تراکنش
// ماژول فراخوان: اگر ساخت تفصیلی شکست بخورد، موجودیت هم commit نمی‌شود.
//
// ماژول مصرف‌کننده (مثلاً طرف حساب در Store) فقط از این سرویس استفاده می‌کند و
// هرگز جدول‌های حسابداری را مستقیم نمی‌نویسد؛ نوع‌ها و کدگذاری مال Accounting است.
// ════════════════════════════════════════════════════════════════════

// EntityKind — نوع موجودیت و نوع تفصیلی متناظرش
type EntityKind int16

const (
	EntityBuyerSeller EntityKind = 11 // خریدار/فروشنده (طرف حساب)
	EntityMarketer    EntityKind = 12 // بازاریاب
	EntityEmployee    EntityKind = 14 // کارکنان
	EntityBankAccount EntityKind = 21 // حساب‌های بانکی
	EntityCashBox     EntityKind = 22 // صندوق
	EntityPettyCash   EntityKind = 23 // تنخواه گردان‌ها
)

type DetailProvisioning struct {
	tafsilis domain.TafsiliRepository
}

func NewDetailProvisioning(tafsilis domain.TafsiliRepository) *DetailProvisioning {
	return &DetailProvisioning{tafsilis: tafsilis}
}

// Provision — تفصیلی تازه با کد خودکار، داخل تراکنش فراخوان. شناسه‌ی
// برگشتی را ماژول در accounting_detail_id موجودیت ذخیره می‌کند.
func (p *DetailProvisioning) Provision(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind EntityKind, name string) (uuid.UUID, error) {
	if tx == nil {
		return uuid.Nil, apperror.New("TX_REQUIRED", "ساخت تفصیلی باید در تراکنش موجودیت انجام شود", 500)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, apperror.New("DETAIL_NAME_REQUIRED", "نام برای ساخت تفصیلی الزامی است", 400)
	}
	return p.tafsilis.CreateTx(ctx, tx, &domain.CreateTafsiliInput{TenantID: tenantID, TypeID: int16(kind), Name: name})
}

// Update — نام، فعال بودن و نوع تفصیلیِ یک موجودیت، در تراکنش فراخوان. تغییر نوع:
// کد تازه از بازه‌ی نوع تازه؛ تفصیلیِ دارای ردیف سند نوع عوض نمی‌کند (ردیف‌ها روی
// معین‌هایی‌اند که شاید نوع تازه را نپذیرند).
func (p *DetailProvisioning) Update(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID, kind EntityKind, name string, active bool) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return apperror.New("DETAIL_NAME_REQUIRED", "نام برای تفصیلی الزامی است", 400)
	}
	var cur int16
	var code string
	err := tx.QueryRow(ctx, `SELECT type_id, code FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, detailID, tenantID).Scan(&cur, &code)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("DETAIL_NOT_FOUND", "تفصیلی یافت نشد", 404)
	}
	if err != nil {
		return err
	}
	if cur != int16(kind) {
		if used, err := detailUsed(ctx, tx, detailID); err != nil {
			return err
		} else if used {
			return apperror.New("DETAIL_IN_USE", "این تفصیلی در اسناد حسابداری گردش دارد؛ نوع آن قابل تغییر نیست", 409)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tafsili:"+tenantID.String()+fmt.Sprint(int16(kind))); err != nil {
			return err
		}
		var next *string
		if err := tx.QueryRow(ctx, `SELECT next_tafsili_code($1, $2, NULL)`, tenantID, int16(kind)).Scan(&next); err != nil {
			return err
		}
		if next == nil {
			return apperror.New("TAFSILI_CODE_EXHAUSTED", "ظرفیت کد این نوع تفصیلی پر شده است", 409)
		}
		code = *next
	}
	_, err = tx.Exec(ctx, `UPDATE tafsili_accounts SET type_id = $3, code = $4, name = $5, is_active = $6, updated_at = NOW() WHERE id = $1 AND tenant_id = $2`,
		detailID, tenantID, int16(kind), code, name, active)
	return err
}

// Remove — حذف تفصیلیِ یک موجودیت؛ فقط اگر در هیچ ردیف سندی نیامده باشد
func (p *DetailProvisioning) Remove(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID) error {
	if used, err := detailUsed(ctx, tx, detailID); err != nil {
		return err
	} else if used {
		return apperror.New("DETAIL_IN_USE", "این تفصیلی در اسناد حسابداری گردش دارد و حذف نمی‌شود؛ آن را غیرفعال کنید", 409)
	}
	_, err := tx.Exec(ctx, `DELETE FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2`, detailID, tenantID)
	return err
}

func detailUsed(ctx context.Context, tx pgx.Tx, detailID uuid.UUID) (bool, error) {
	var used bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM journal_line_tafsilis WHERE tafsili_id = $1)`, detailID).Scan(&used)
	return used, err
}
