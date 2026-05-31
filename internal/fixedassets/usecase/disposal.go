package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/fixedassets/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type DisposalUseCase struct {
	disposals domain.DisposalRepository
	assets    domain.AssetRepository
	posting   *posting.PostingEngine
}

func NewDisposalUseCase(
	disposals domain.DisposalRepository,
	assets domain.AssetRepository,
	postingEngine *posting.PostingEngine,
) *DisposalUseCase {
	return &DisposalUseCase{
		disposals: disposals, assets: assets, posting: postingEngine,
	}
}

// Create — ثبت واگذاری دارایی + ثبت خودکار سند حسابداری
//
// مراحل:
//   ۱) دارایی را load می‌کنیم
//   ۲) چک می‌کنیم که قبلاً واگذار نشده باشد
//   ۳) snapshot از cost/accDep/bookValue می‌گیریم
//   ۴) gainLoss را محاسبه می‌کنیم: sale - book
//   ۵) رکورد disposal را می‌سازیم
//   ۶) status دارایی را تغییر می‌دهیم (disposed برای sale/transfer، written_off برای scrap/write_off)
//   ۷) سند حسابداری صادر می‌کنیم
func (uc *DisposalUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateDisposalInput, userID uuid.UUID) (*domain.Disposal, error) {
	if in.AssetID == uuid.Nil {
		return nil, apperror.New("INVALID_ASSET", "انتخاب دارایی الزامی است", 400)
	}
	if in.DisposalType == "" {
		return nil, apperror.New("INVALID_TYPE", "نوع واگذاری الزامی است", 400)
	}
	if in.DisposalDate.IsZero() {
		return nil, apperror.New("INVALID_DATE", "تاریخ واگذاری الزامی است", 400)
	}
	if in.SaleAmount.IsNegative() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ نمی‌تواند منفی باشد", 400)
	}

	asset, err := uc.assets.GetByID(ctx, tenantID, in.AssetID)
	if err != nil {
		return nil, err
	}
	if asset.Status == domain.AssetDisposed || asset.Status == domain.AssetWrittenOff {
		return nil, apperror.New("ASSET_ALREADY_DISPOSED",
			"این دارایی قبلاً واگذار/معدوم شده است", 409)
	}
	if in.DisposalDate.Before(asset.PurchaseDate) {
		return nil, apperror.New("INVALID_DATE",
			"تاریخ واگذاری نمی‌تواند قبل از تاریخ خرید باشد", 400)
	}

	// snapshot + محاسبه gainLoss
	cost := asset.AcquisitionCost
	accDep := asset.AccumulatedDepreciation
	bookValue := cost.Sub(accDep)
	gainLoss := in.SaleAmount.Sub(bookValue)

	// شماره خودکار
	disposalNo, err := uc.disposals.NextDisposalNo(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	d := &domain.Disposal{
		TenantID:                tenantID,
		AssetID:                 in.AssetID,
		DisposalNo:              disposalNo,
		DisposalType:            in.DisposalType,
		DisposalDate:            in.DisposalDate,
		AcquisitionCostSnapshot: cost,
		AccumulatedDepSnapshot:  accDep,
		BookValueSnapshot:       bookValue,
		SaleAmount:              in.SaleAmount,
		GainLoss:                gainLoss,
		BuyerName:               strings.TrimSpace(in.BuyerName),
		Reason:                  strings.TrimSpace(in.Reason),

		// snapshot از category accounts (برای posting)
		AssetNo:                 asset.AssetNo,
		AssetName:               asset.Name,
		CategoryName:            asset.CategoryName,
		CategoryCostAccountCode: asset.CategoryCostAccountCode,
		CategoryAccDepAccCode:   asset.CategoryAccDepAccCode,
	}

	if err := uc.disposals.Create(ctx, d); err != nil {
		return nil, err
	}

	// تغییر وضعیت دارایی
	newStatus := domain.AssetDisposed
	if in.DisposalType == domain.DisposalScrap || in.DisposalType == domain.DisposalWriteOff {
		newStatus = domain.AssetWrittenOff
	}
	disposalAmt := in.SaleAmount
	if disposalAmt.IsZero() {
		disposalAmt = decimal.Zero
	}
	if err := uc.assets.MarkDisposed(ctx, tenantID, in.AssetID, newStatus,
		in.DisposalDate.Format("2006-01-02"), disposalAmt.String()); err != nil {
		return nil, err
	}

	// صدور سند
	if uc.posting != nil {
		jeID, err := uc.posting.PostDisposal(ctx, d, userID)
		if err != nil {
			// در صورت خطا: دارایی واگذار شده ولی سند نخورده
			// در محیط production می‌توان transaction گذاشت — اینجا warning می‌دهیم
			return nil, err
		}
		if jeID != nil {
			_ = uc.disposals.SetJournalEntry(ctx, tenantID, d.ID, jeID)
			d.JournalEntryID = jeID
		}
	}

	return uc.disposals.GetByID(ctx, tenantID, d.ID)
}

func (uc *DisposalUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Disposal, error) {
	return uc.disposals.GetByID(ctx, tenantID, id)
}

func (uc *DisposalUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.DisposalListFilter) ([]*domain.Disposal, int64, error) {
	return uc.disposals.List(ctx, tenantID, filter)
}

func (uc *DisposalUseCase) ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*domain.Disposal, error) {
	return uc.disposals.ListByAsset(ctx, tenantID, assetID)
}
