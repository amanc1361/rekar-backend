package posting

import (
	"context"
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
// در این مرحله ماژول‌ها هنوز از این سرویس استفاده نمی‌کنند؛ هنگام اتصال هر
// ماژول، ساخت مشتری/حساب بانکی/… این را در تراکنش خودش صدا می‌زند.
// ════════════════════════════════════════════════════════════════════

// EntityKind — نوع موجودیت و نوع تفصیلی متناظرش
type EntityKind int16

const (
	EntityCustomer    EntityKind = 11 // خریدار/فروشنده
	EntitySupplier    EntityKind = 11 // خریدار/فروشنده
	EntityEmployee    EntityKind = 14 // کارکنان
	EntityBankAccount EntityKind = 21 // حساب‌های بانکی
	EntityCashBox     EntityKind = 22 // صندوق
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
