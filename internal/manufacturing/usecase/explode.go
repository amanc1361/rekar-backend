package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// maxBOMDepth — سقف عمق برای جلوگیری از حلقه‌ی بی‌نهایت و BOMهای بیش از حد تو در تو
const maxBOMDepth = 10

// ExplodeUseCase — باز کردن (explode) چندسطحی BOM
type ExplodeUseCase struct {
	boms domain.BOMRepository
}

func NewExplodeUseCase(boms domain.BOMRepository) *ExplodeUseCase {
	return &ExplodeUseCase{boms: boms}
}

// Explode — یک BOM را به‌صورت بازگشتی باز می‌کند: هر جزئی که خودش
// محصول نیمه‌ساخته با BOM فعال است، به اجزای سازنده‌اش شکسته می‌شود.
// خروجی: درخت چندسطحی + فهرست تجمیعی مواد خام (برگ‌ها).
func (uc *ExplodeUseCase) Explode(
	ctx context.Context, tenantID, bomID uuid.UUID, quantity decimal.Decimal,
) (*domain.ExplodedBOM, error) {
	root, err := uc.boms.GetByID(ctx, tenantID, bomID)
	if err != nil {
		return nil, err
	}
	if quantity.IsZero() || quantity.IsNegative() {
		quantity = decimal.NewFromInt(1)
	}

	// ضریب مقیاس = مقدار درخواستی / مقدار خروجی فرمول
	outputQty := root.OutputQuantity
	if outputQty.IsZero() || outputQty.IsNegative() {
		outputQty = decimal.NewFromInt(1)
	}
	scale := quantity.Div(outputQty)

	flat := map[uuid.UUID]*domain.FlatRequirement{}
	visited := map[uuid.UUID]bool{root.ProductID: true} // مسیر جاری برای تشخیص حلقه
	maxDepth := 0

	tree, err := uc.expandItems(ctx, tenantID, root.Items, scale, 1, visited, flat, &maxDepth)
	if err != nil {
		return nil, err
	}

	// تبدیل map مواد خام به اسلایس مرتب
	raws := make([]*domain.FlatRequirement, 0, len(flat))
	for _, r := range flat {
		raws = append(raws, r)
	}

	return &domain.ExplodedBOM{
		BOMID:          root.ID,
		ProductID:      root.ProductID,
		ProductName:    root.ProductName,
		OutputQuantity: quantity,
		MaxDepth:       maxDepth,
		Tree:           tree,
		RawMaterials:   raws,
	}, nil
}

// expandItems — اجزای یک سطح را پردازش می‌کند و در صورت نیمه‌ساخته بودن،
// به‌صورت بازگشتی پایین می‌رود.
func (uc *ExplodeUseCase) expandItems(
	ctx context.Context,
	tenantID uuid.UUID,
	items []*domain.BOMItem,
	scale decimal.Decimal,
	level int,
	visited map[uuid.UUID]bool,
	flat map[uuid.UUID]*domain.FlatRequirement,
	maxDepth *int,
) ([]*domain.ExplodedNode, error) {
	if level > maxBOMDepth {
		return nil, apperror.New("BOM_TOO_DEEP",
			"عمق فرمول ساخت از حد مجاز بیشتر است — احتمال وجود حلقه در فرمول‌ها", 400)
	}
	if level > *maxDepth {
		*maxDepth = level
	}

	out := make([]*domain.ExplodedNode, 0, len(items))
	for _, it := range items {
		// مقدار موردنیاز با احتساب ضایعات و ضریب مقیاس بالادست
		wastageFactor := decimal.NewFromInt(1).Add(it.WastagePercent.Div(decimal.NewFromInt(100)))
		needed := it.Quantity.Mul(scale).Mul(wastageFactor)

		node := &domain.ExplodedNode{
			ProductID:      it.ComponentProductID,
			ProductCode:    it.ComponentCode,
			ProductName:    it.ComponentName,
			ProductType:    it.ComponentType,
			Quantity:       needed.Round(4),
			Unit:           it.Unit,
			WastagePercent: it.WastagePercent,
			Level:          level,
		}

		// آیا این جزء خودش محصول ساخته‌شدنی با BOM فعال است؟
		var subBOM *domain.BillOfMaterials
		if !visited[it.ComponentProductID] {
			def, err := uc.boms.GetDefaultForProduct(ctx, tenantID, it.ComponentProductID)
			if err != nil {
				return nil, err
			}
			if def != nil {
				// GetDefaultForProduct فقط سرآیند را می‌خواند؛ نسخه‌ی کامل با اقلام را بگیر
				full, err := uc.boms.GetByID(ctx, tenantID, def.ID)
				if err != nil {
					return nil, err
				}
				subBOM = full
			}
		}

		if subBOM != nil && len(subBOM.Items) > 0 {
			// نیمه‌ساخته: به‌صورت بازگشتی باز کن
			node.IsManufactured = true
			node.BOMID = &subBOM.ID

			subOutput := subBOM.OutputQuantity
			if subOutput.IsZero() || subOutput.IsNegative() {
				subOutput = decimal.NewFromInt(1)
			}
			childScale := needed.Div(subOutput)

			// علامت‌گذاری مسیر برای جلوگیری از حلقه
			visited[it.ComponentProductID] = true
			children, err := uc.expandItems(ctx, tenantID, subBOM.Items, childScale, level+1, visited, flat, maxDepth)
			if err != nil {
				return nil, err
			}
			delete(visited, it.ComponentProductID) // آزادسازی پس از بازگشت (DFS)
			node.Children = children
		} else {
			// برگ (ماده‌ی خام): به فهرست تجمیعی اضافه کن
			// فهرست تجمیعی به واحد اصلی کالا (هم‌سنج با موجودی انبار؛ ردیف‌های با واحدهای متفاوت درست جمع می‌شوند)
			factor := it.Factor
			if !factor.IsPositive() {
				factor = decimal.NewFromInt(1)
			}
			needed := needed.Mul(factor)
			baseUnit := it.BaseUnit
			if baseUnit == "" {
				baseUnit = it.Unit
			}
			if existing, ok := flat[it.ComponentProductID]; ok {
				existing.TotalQuantity = existing.TotalQuantity.Add(needed).Round(4)
			} else {
				flat[it.ComponentProductID] = &domain.FlatRequirement{
					ProductID:     it.ComponentProductID,
					ProductCode:   it.ComponentCode,
					ProductName:   it.ComponentName,
					ProductType:   it.ComponentType,
					TotalQuantity: needed.Round(4),
					Unit:          baseUnit,
				}
			}
		}

		out = append(out, node)
	}
	return out, nil
}
