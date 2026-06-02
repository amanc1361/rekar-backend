// Package pricelist — مدیریت لیست‌های قیمت
package pricelist

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/pricing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	repo domain.Repository
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

// ── Price Lists ─────────────────────────────────────────────────

func (uc *UseCase) Create(
	ctx context.Context, in *domain.CreatePriceListInput,
) (*domain.PriceList, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("MISSING_NAME", "نام لیست قیمت الزامی است", 400)
	}
	if in.DefaultPricingMethod == "" {
		in.DefaultPricingMethod = domain.MethodAbsolute
	}
	if in.ValidFrom != nil && in.ValidTo != nil && in.ValidTo.Before(*in.ValidFrom) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ پایان نمی‌تواند قبل از شروع باشد", 400)
	}
	return uc.repo.CreatePriceList(ctx, in)
}

func (uc *UseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.PriceList, error) {
	return uc.repo.GetPriceList(ctx, tenantID, id)
}

func (uc *UseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdatePriceListInput,
) (*domain.PriceList, error) {
	if strings.TrimSpace(in.Name) == "" {
		return nil, apperror.New("MISSING_NAME", "نام لیست قیمت الزامی است", 400)
	}
	if in.DefaultPricingMethod == "" {
		in.DefaultPricingMethod = domain.MethodAbsolute
	}
	if in.ValidFrom != nil && in.ValidTo != nil && in.ValidTo.Before(*in.ValidFrom) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ پایان نمی‌تواند قبل از شروع باشد", 400)
	}
	return uc.repo.UpdatePriceList(ctx, tenantID, id, in)
}

func (uc *UseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeletePriceList(ctx, tenantID, id)
}

func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.PriceListFilters,
) ([]*domain.PriceList, error) {
	return uc.repo.ListPriceLists(ctx, tenantID, filters)
}

func (uc *UseCase) GetDefault(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.PriceList, error) {
	return uc.repo.GetDefaultPriceList(ctx, tenantID)
}

// ── Items ───────────────────────────────────────────────────────

func (uc *UseCase) UpsertItem(
	ctx context.Context, in *domain.UpsertPriceListItemInput,
) (*domain.PriceListItem, error) {
	// validate
	switch in.PricingMethod {
	case domain.MethodAbsolute:
		if in.AbsolutePrice == nil || in.AbsolutePrice.IsNegative() {
			return nil, apperror.New("INVALID_PRICE",
				"قیمت مطلق باید مثبت باشد", 400)
		}
	case domain.MethodFormula:
		if in.FormulaMultiplier == nil && in.FormulaOffset == nil {
			return nil, apperror.New("INVALID_FORMULA",
				"حداقل یکی از ضریب یا offset باید مقدار داشته باشد", 400)
		}
	default:
		return nil, apperror.New("INVALID_METHOD", "روش قیمت‌گذاری نامعتبر", 400)
	}
	if in.MinQuantity.IsNegative() {
		return nil, apperror.New("INVALID_QUANTITY", "حداقل مقدار نمی‌تواند منفی باشد", 400)
	}
	return uc.repo.UpsertItem(ctx, in)
}

func (uc *UseCase) DeleteItem(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.DeleteItem(ctx, tenantID, id)
}

func (uc *UseCase) ListItems(
	ctx context.Context, tenantID, priceListID uuid.UUID, search string,
) ([]*domain.PriceListItem, error) {
	return uc.repo.ListItems(ctx, tenantID, priceListID, search)
}

func (uc *UseCase) BulkUpsert(
	ctx context.Context, items []*domain.UpsertPriceListItemInput,
) (int, error) {
	return uc.repo.BulkUpsertItems(ctx, items)
}

// ResolvePrice — محاسبه قیمت با اعمال price list. basePrice از caller می‌آید.
func (uc *UseCase) ResolvePrice(
	ctx context.Context, tenantID, priceListID, productID uuid.UUID,
	basePrice, quantity decimal.Decimal,
) (*domain.ResolvedPrice, error) {
	if quantity.IsZero() || quantity.IsNegative() {
		quantity = decimal.NewFromInt(1)
	}
	return uc.repo.ResolvePrice(ctx, tenantID, priceListID, productID, basePrice, quantity)
}

// SetCustomerPriceList
func (uc *UseCase) SetCustomerPriceList(
	ctx context.Context, tenantID, customerID uuid.UUID, priceListID *uuid.UUID,
) error {
	return uc.repo.SetCustomerPriceList(ctx, tenantID, customerID, priceListID)
}
