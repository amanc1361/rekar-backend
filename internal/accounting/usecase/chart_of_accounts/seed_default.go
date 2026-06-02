package chart_of_accounts

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

//go:embed default_accounts.json
var defaultAccountsJSON []byte

type seedAccount struct {
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Parent       string   `json:"parent"`
	Type         string   `json:"type"`
	Nature       string   `json:"nature"`
	Postable     bool     `json:"postable"`
	RequiredDims []string `json:"required_dims"`
	Path         string   `json:"path"`
	Level        int      `json:"level"`
}

// SeedDefaultUseCase ایجاد سرفصل‌های پیش‌فرض و dimension types برای شرکت جدید
type SeedDefaultUseCase struct {
	accounts       domain.AccountRepository
	dimensionTypes domain.DimensionTypeRepository
}

func NewSeedDefaultUseCase(
	accounts domain.AccountRepository,
	dimensionTypes domain.DimensionTypeRepository,
) *SeedDefaultUseCase {
	return &SeedDefaultUseCase{accounts: accounts, dimensionTypes: dimensionTypes}
}

// InitDimensionTypesOnly فقط dimension types پیش‌فرض را می‌سازد.
// این هنگام ساخت tenant به‌صورت خودکار صدا زده می‌شود.
// سرفصل‌ها در این مرحله seed نمی‌شوند — کاربر باید با دکمه «بارگذاری سرفصل‌های پیش‌فرض» این کار را انجام دهد.
func (uc *SeedDefaultUseCase) InitDimensionTypesOnly(ctx context.Context, tenantID uuid.UUID) error {
	if err := uc.dimensionTypes.BulkCreateSystem(ctx, tenantID); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("seed dimension types: %w", err))
	}
	return nil
}

// Execute در یک transaction:
//  1. ایجاد dimension types پیش‌فرض (idempotent)
//  2. ایجاد ۲۱۲ سرفصل به ترتیب (parent قبل از child)
//
// این از طریق دکمه «بارگذاری سرفصل‌های پیش‌فرض» دستی صدا زده می‌شود.
func (uc *SeedDefaultUseCase) Execute(ctx context.Context, tenantID uuid.UUID) error {
	// مرحله ۱
	if err := uc.dimensionTypes.BulkCreateSystem(ctx, tenantID); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("seed dimension types: %w", err))
	}

	// مرحله ۲: parse
	var seeds []seedAccount
	if err := json.Unmarshal(defaultAccountsJSON, &seeds); err != nil {
		return apperror.ErrInternal.Wrap(fmt.Errorf("parse default accounts: %w", err))
	}

	// چون JSON ترتیب topological دارد (parent قبل از child)،
	// می‌توانیم به ترتیب insert کنیم و در طول insert از code به id map کنیم
	codeToID := make(map[string]uuid.UUID, len(seeds))

	for _, s := range seeds {
		var parentID *uuid.UUID
		if s.Parent != "" {
			pid, ok := codeToID[s.Parent]
			if !ok {
				// شاید parent از قبل وجود داشته (در حالت idempotent از قبلاً seed شده)
				existing, err := uc.accounts.GetByCode(ctx, tenantID, s.Parent)
				if err == nil && existing != nil {
					codeToID[s.Parent] = existing.ID
					pid = existing.ID
				} else {
					return apperror.ErrInternal.Wrap(
						fmt.Errorf("parent code %s not found while seeding %s", s.Parent, s.Code))
				}
			}
			parentID = &pid
		}

		// اگر سرفصل با این کد از قبل وجود دارد، رد شو (idempotent)
		if existing, err := uc.accounts.GetByCode(ctx, tenantID, s.Code); err == nil && existing != nil {
			codeToID[s.Code] = existing.ID
			continue
		}

		input := &domain.CreateAccountInput{
			TenantID:           tenantID,
			ParentID:           parentID,
			Code:               s.Code,
			Name:               s.Name,
			AccountType:        domain.AccountType(s.Type),
			Nature:             domain.AccountNature(s.Nature),
			IsPostable:         s.Postable,
			IsSystem:           false,
			RequiredDimensions: s.RequiredDims,
			AllowedDimensions:  []string{},
			CurrencyCode:       "IRR",
		}
		if input.RequiredDimensions == nil {
			input.RequiredDimensions = []string{}
		}

		created, err := uc.accounts.Create(ctx, input)
		if err != nil {
			return apperror.ErrInternal.Wrap(
				fmt.Errorf("create account %s: %w", s.Code, err))
		}
		codeToID[s.Code] = created.ID
	}

	return nil
}
