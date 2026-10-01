// Package stockcount — انبارگردانی (شمارش فیزیکی و تولید سند تعدیل).
package stockcount

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// repo — زیرمجموعه‌ی متدهای مورد نیاز از stockCountRepo
type repo interface {
	Create(ctx context.Context, in *domain.CreateStockCountInput) (*domain.StockCount, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.StockCount, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockCount, error)
	SetCountedQuantity(ctx context.Context, tenantID, countID, productID uuid.UUID, qty decimal.Decimal, note string) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.StockCountStatus) error
	LinkTransactions(ctx context.Context, tenantID, id uuid.UUID, surplus, shortage *uuid.UUID) error
	MarkCompleted(ctx context.Context, tenantID, id uuid.UUID) error
}



// transactionService — رسید و حواله (قطعی‌سازی اتمی با سند حسابداری)
type transactionService interface {
	CreateDraft(ctx context.Context, tenantID, userID uuid.UUID, in *domain.SaveTransactionInput) (uuid.UUID, error)
	Finalize(ctx context.Context, tenantID, userID, id uuid.UUID) (*transactions.FinalizeResult, error)
}

type UseCase struct {
	repo   repo
	tx     transactionService
	typeID func(ctx context.Context, code string) (uuid.UUID, error)
}

func NewUseCase(r repo, tx transactionService, typeID func(ctx context.Context, code string) (uuid.UUID, error)) *UseCase {
	return &UseCase{repo: r, tx: tx, typeID: typeID}
}

func (uc *UseCase) Start(ctx context.Context, in *domain.CreateStockCountInput) (*domain.StockCount, error) {
	return uc.repo.Create(ctx, in)
}

func (uc *UseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.StockCount, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *UseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockCount, error) {
	return uc.repo.List(ctx, tenantID)
}

// RecordCount — ثبت موجودی شمارش‌شده برای چند کالا
func (uc *UseCase) RecordCount(ctx context.Context, tenantID, countID uuid.UUID, lines []domain.CountLineInput) error {
	c, err := uc.repo.GetByID(ctx, tenantID, countID)
	if err != nil {
		return err
	}
	if c.Status != domain.CountCounting {
		return apperror.New("INVALID_STATUS", "فقط انبارگردانی در حال شمارش قابل ویرایش است", 409)
	}
	for _, l := range lines {
		if err := uc.repo.SetCountedQuantity(ctx, tenantID, countID, l.VariantID, l.CountedQuantity, l.Note); err != nil {
			return err
		}
	}
	return nil
}

func (uc *UseCase) Cancel(ctx context.Context, tenantID, id uuid.UUID) error {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.Status == domain.CountCompleted {
		return apperror.New("ALREADY_COMPLETED", "انبارگردانی نهایی‌شده قابل لغو نیست", 409)
	}
	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.CountCancelled)
}

// Finalize — انبارگردانی را نهایی می‌کند:
//  ۱. مغایرت هر کالا محاسبه می‌شود (شمارش − سیستم)
//  ۲. کالاهای با مغایرت مثبت → سند تعدیل ورودی (adjustment_in)
//  ۳. کالاهای با مغایرت منفی → سند تعدیل خروجی (adjustment_out)
//  ۴. اسناد ساخته و تأیید (post) می‌شوند تا موجودی اصلاح شود.
func (uc *UseCase) Finalize(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) (*domain.StockCount, error) {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CountCounting {
		return nil, apperror.New("INVALID_STATUS", "این انبارگردانی قابل نهایی‌سازی نیست", 409)
	}

	// مغایرت مثبت ← رسید «فزونی انبار» به بهای میانگین؛ منفی ← حواله‌ی «کسری انبار»
	var surplus, shortage []domain.TransactionLineInput
	for _, l := range c.Lines {
		v := l.Variance()
		if v.IsZero() || l.CountedQuantity == nil {
			continue
		}
		line := domain.TransactionLineInput{VariantID: l.VariantID, UnitCost: l.UnitCost, Description: "انبارگردانی " + c.CountNumber}
		if v.IsPositive() {
			line.Quantity = v
			surplus = append(surplus, line)
		} else {
			line.Quantity = v.Abs()
			shortage = append(shortage, line)
		}
	}
	// پیش‌نویس‌ها یک بار ساخته و به انبارگردانی وصل می‌شوند؛ قطعی‌سازی هر کدام
	// اتمی و idempotent است، پس تلاش دوباره پس از خطا امن است
	for _, x := range []struct {
		code  string
		lines []domain.TransactionLineInput
		id    **uuid.UUID
	}{{"INV_R_SURPLUS", surplus, &c.SurplusTransactionID}, {"INV_I_SHORTAGE", shortage, &c.ShortageTransactionID}} {
		if len(x.lines) == 0 {
			continue
		}
		if *x.id == nil {
			typeID, err := uc.typeID(ctx, x.code)
			if err != nil {
				return nil, err
			}
			txID, err := uc.tx.CreateDraft(ctx, tenantID, userID, &domain.SaveTransactionInput{TypeID: typeID, WarehouseID: c.WarehouseID,
				DocumentDate: time.Now(), Description: "انبارگردانی " + c.CountNumber, Lines: x.lines})
			if err != nil {
				return nil, err
			}
			*x.id = &txID
			if err := uc.repo.LinkTransactions(ctx, tenantID, id, c.SurplusTransactionID, c.ShortageTransactionID); err != nil {
				return nil, err
			}
		}
		if _, err := uc.tx.Finalize(ctx, tenantID, userID, **x.id); err != nil {
			return nil, err
		}
	}
	if err := uc.repo.MarkCompleted(ctx, tenantID, id); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}
