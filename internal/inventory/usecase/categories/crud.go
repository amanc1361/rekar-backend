package categories

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CRUDUseCase struct {
	categories domain.CategoryRepository
}

func NewCRUDUseCase(categories domain.CategoryRepository) *CRUDUseCase {
	return &CRUDUseCase{categories: categories}
}

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateCategoryInput) (*domain.ProductCategory, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام دسته الزامی است", 400)
	}
	code, err := normalizeCategoryCode(in.Code)
	if err != nil {
		return nil, err
	}
	in.Code = code
	return uc.categories.Create(ctx, in)
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, code, name, description string) (*domain.ProductCategory, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام دسته الزامی است", 400)
	}
	code, err := normalizeCategoryCode(code)
	if err != nil {
		return nil, err
	}
	return uc.categories.Update(ctx, tenantID, id, code, name, description)
}

// کد گروه پیشوند کد کالاهاست؛ فقط رقم/حرف لاتین/خط تیره تا در جستجوی
// الگوی کد (LIKE) کاراکتر ویژه نداشته باشد.
var categoryCodeRe = regexp.MustCompile(`^[0-9A-Za-z-]{1,20}$`)

func normalizeCategoryCode(code string) (string, error) {
	code = strings.TrimSpace(toASCIIDigits(code))
	if code == "" {
		return "", nil
	}
	if !categoryCodeRe.MatchString(code) {
		return "", apperror.New("INVALID_CATEGORY_CODE",
			"کد گروه فقط می‌تواند شامل رقم، حروف لاتین و خط تیره باشد (حداکثر ۲۰ کاراکتر)", 400)
	}
	return code, nil
}

// toASCIIDigits — ارقام فارسی/عربی → لاتین
func toASCIIDigits(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		}
		return r
	}, s)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	hasChildren, err := uc.categories.HasChildren(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasChildren {
		return apperror.New("HAS_CHILDREN", "این دسته دارای زیردسته است — قابل حذف نیست", 400)
	}
	hasProducts, err := uc.categories.HasProducts(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasProducts {
		return apperror.New("HAS_PRODUCTS", "این دسته دارای محصول است — قابل حذف نیست", 400)
	}
	return uc.categories.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductCategory, error) {
	return uc.categories.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.ProductCategory, error) {
	return uc.categories.List(ctx, tenantID)
}
