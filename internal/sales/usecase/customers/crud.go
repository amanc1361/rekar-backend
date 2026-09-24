package customers

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type CRUDUseCase struct {
	customers domain.CustomerRepository
}

func NewCRUDUseCase(c domain.CustomerRepository) *CRUDUseCase {
	return &CRUDUseCase{customers: c}
}

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateCustomerInput) (*domain.Customer, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام مشتری الزامی است", 400)
	}
	// کد خالی = کد خودکار. فرم کد پیشنهادی را از قبل پر می‌کند، ولی اگر
	// کاربر پاکش کند یا از API مستقیم ثبت شود، سرور خودش کد می‌سازد.
	if in.Code == "" {
		code, err := uc.customers.NextCode(ctx, in.TenantID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		in.Code = code
	}
	if in.CustomerType == "" {
		in.CustomerType = domain.CustomerTypePerson
	}
	return uc.customers.Create(ctx, in)
}

// NextCode — کد پیشنهادی برای فرم «مشتری جدید»
func (uc *CRUDUseCase) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	return uc.customers.NextCode(ctx, tenantID)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateCustomerInput) (*domain.Customer, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام الزامی است", 400)
	}
	return uc.customers.Update(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	hasDocs, err := uc.customers.HasDocuments(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasDocs {
		return apperror.New("HAS_DOCUMENTS",
			"این مشتری دارای فاکتور فروش است — به‌جای حذف، غیرفعالش کنید", 400)
	}
	return uc.customers.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Customer, error) {
	return uc.customers.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListCustomerOptions) ([]*domain.Customer, int64, error) {
	return uc.customers.List(ctx, tenantID, opts)
}

func (uc *CRUDUseCase) Search(ctx context.Context, tenantID uuid.UUID, query string) ([]*domain.Customer, error) {
	if strings.TrimSpace(query) == "" {
		return []*domain.Customer{}, nil
	}
	return uc.customers.Search(ctx, tenantID, query, 20)
}

// UpdateLocation — Phase 4.3: GPS coordinates ثابت مشتری
func (uc *CRUDUseCase) UpdateLocation(
	ctx context.Context, tenantID, id uuid.UUID, lat, lng *decimal.Decimal,
) error {
	return uc.customers.UpdateLocation(ctx, tenantID, id, lat, lng)
}
