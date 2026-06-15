// EnsureSubUseCase — تضمین وجود تفصیلی شناور برای تأمین‌کننده.
// قرینه‌ی internal/sales/usecase/customers/ensure_sub.go برای سمت خرید.
package suppliers

import (
	"context"

	"github.com/google/uuid"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	purchdomain "github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type EnsureSubUseCase struct {
	suppliers    purchdomain.SupplierRepository
	dimTypes     accdomain.DimensionTypeRepository
	floatingSubs accdomain.FloatingSubRepository
}

func NewEnsureSubUseCase(
	suppliers purchdomain.SupplierRepository,
	dimTypes accdomain.DimensionTypeRepository,
	floatingSubs accdomain.FloatingSubRepository,
) *EnsureSubUseCase {
	return &EnsureSubUseCase{suppliers: suppliers, dimTypes: dimTypes, floatingSubs: floatingSubs}
}

func (uc *EnsureSubUseCase) Execute(
	ctx context.Context, tenantID, supplierID uuid.UUID,
) (*accdomain.FloatingSub, error) {
	supplier, err := uc.suppliers.GetByID(ctx, supplierID, tenantID)
	if err != nil {
		return nil, err
	}

	dt, err := uc.dimTypes.GetByCode(ctx, tenantID, "supplier")
	if err != nil {
		return nil, apperror.New("DIMENSION_TYPE_MISSING",
			"نوع تفصیلی «تأمین‌کننده» تعریف نشده است", 400)
	}

	if supplier.FloatingSubID != nil {
		return uc.floatingSubs.GetByID(ctx, tenantID, *supplier.FloatingSubID)
	}

	code, err := uc.floatingSubs.NextSubCode(ctx, tenantID, dt.ID)
	if err != nil {
		return nil, err
	}
	sub, err := uc.floatingSubs.Create(ctx, &accdomain.CreateFloatingSubInput{
		TenantID:        tenantID,
		DimensionTypeID: dt.ID,
		Code:            code,
		Name:            supplier.Name,
		Description:     "تفصیلی خودکار تأمین‌کننده " + supplier.Code,
		Metadata: map[string]any{
			"supplier_id":   supplier.ID.String(),
			"supplier_code": supplier.Code,
		},
	})
	if err != nil {
		return nil, err
	}
	if err := uc.suppliers.SetFloatingSubID(ctx, tenantID, supplier.ID, sub.ID); err != nil {
		return nil, err
	}
	return sub, nil
}
