// EnsureSubUseCase — تضمین وجود تفصیلی شناور برای مشتری.
//
// کاربرد: در سند دستی، وقتی روی معینی با تفصیلی الزامی «مشتری» سند زده
// می‌شود، ممکن است مشتری انتخابی هنوز تفصیلی نداشته باشد (تفصیلی مشتری
// به‌صورت create-on-demand هنگام اولین فاکتور ساخته می‌شود — ر.ک.
// internal/sales/usecase/posting/engine.go customerDimension).
// این usecase همان منطق را به‌صورت endpoint مستقل در اختیار UI می‌گذارد.
package customers

import (
	"context"

	"github.com/google/uuid"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	salesdomain "github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type EnsureSubUseCase struct {
	customers    salesdomain.CustomerRepository
	dimTypes     accdomain.DimensionTypeRepository
	floatingSubs accdomain.FloatingSubRepository
}

func NewEnsureSubUseCase(
	customers salesdomain.CustomerRepository,
	dimTypes accdomain.DimensionTypeRepository,
	floatingSubs accdomain.FloatingSubRepository,
) *EnsureSubUseCase {
	return &EnsureSubUseCase{customers: customers, dimTypes: dimTypes, floatingSubs: floatingSubs}
}

// Execute — تفصیلی مشتری را برمی‌گرداند؛ اگر ندارد، می‌سازد و لینک می‌کند.
func (uc *EnsureSubUseCase) Execute(
	ctx context.Context, tenantID, customerID uuid.UUID,
) (*accdomain.FloatingSub, error) {
	customer, err := uc.customers.GetByID(ctx, tenantID, customerID)
	if err != nil {
		return nil, err
	}

	dt, err := uc.dimTypes.GetByCode(ctx, tenantID, "customer")
	if err != nil {
		return nil, apperror.New("DIMENSION_TYPE_MISSING",
			"نوع تفصیلی «مشتری» تعریف نشده است — از بخش تفصیلی‌ها انواع سیستمی را بسازید", 400)
	}

	if customer.FloatingSubID != nil {
		return uc.floatingSubs.GetByID(ctx, tenantID, *customer.FloatingSubID)
	}

	code, err := uc.floatingSubs.NextSubCode(ctx, tenantID, dt.ID)
	if err != nil {
		return nil, err
	}
	sub, err := uc.floatingSubs.Create(ctx, &accdomain.CreateFloatingSubInput{
		TenantID:        tenantID,
		DimensionTypeID: dt.ID,
		Code:            code,
		Name:            customer.Name,
		Description:     "تفصیلی خودکار مشتری " + customer.Code,
		Metadata: map[string]any{
			"customer_id":   customer.ID.String(),
			"customer_code": customer.Code,
		},
	})
	if err != nil {
		return nil, err
	}
	if err := uc.customers.SetFloatingSubID(ctx, tenantID, customer.ID, sub.ID); err != nil {
		return nil, err
	}
	return sub, nil
}
