package templates

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ExpandUseCase پر کردن یک قالب با مقادیر متغیرها و ساخت JournalEntry draft
type ExpandUseCase struct {
	templates    domain.TemplateRepository
	journals     domain.JournalRepository
	accounts     domain.AccountRepository
	dimTypes     domain.DimensionTypeRepository
	floatingSubs domain.FloatingSubRepository
	fiscalYears  domain.FiscalYearRepository
	audit        domain.AuditLogRepository
}

func NewExpandUseCase(
	templates domain.TemplateRepository,
	journals domain.JournalRepository,
	accounts domain.AccountRepository,
	dimTypes domain.DimensionTypeRepository,
	floatingSubs domain.FloatingSubRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *ExpandUseCase {
	return &ExpandUseCase{
		templates: templates, journals: journals, accounts: accounts,
		dimTypes: dimTypes, floatingSubs: floatingSubs,
		fiscalYears: fiscalYears, audit: audit,
	}
}

// Execute
func (uc *ExpandUseCase) Execute(
	ctx context.Context,
	tenantID uuid.UUID,
	in *domain.ExpandTemplateInput,
	userID uuid.UUID,
) (*domain.JournalEntry, error) {
	tmpl, err := uc.templates.GetByID(ctx, tenantID, in.TemplateID)
	if err != nil {
		return nil, err
	}
	if !tmpl.IsActive {
		return nil, apperror.New("TEMPLATE_INACTIVE",
			"this template is not active", 400)
	}

	// چک: همه‌ی required variables داده شده‌اند
	for _, v := range tmpl.Variables {
		if v.Required && in.VariableValues[v.Key] == "" {
			return nil, apperror.New("MISSING_VARIABLE",
				"missing required variable: "+v.Label+" ("+v.Key+")", 400)
		}
	}

	// expand هر ردیف
	createLines := make([]domain.CreateLineInput, 0, len(tmpl.TemplateData))
	for idx, tline := range tmpl.TemplateData {
		// resolve account by code
		acc, err := uc.accounts.GetByCode(ctx, tenantID, tline.AccountCode)
		if err != nil {
			return nil, apperror.New("TEMPLATE_ACCOUNT_NOT_FOUND",
				"line "+intToStr(idx+1)+": account code not found: "+tline.AccountCode, 400)
		}

		// expand amount
		amountStr := substituteVariables(tline.AmountExpr, in.VariableValues)
		amount, err := decimal.NewFromString(amountStr)
		if err != nil {
			return nil, apperror.New("INVALID_AMOUNT",
				"line "+intToStr(idx+1)+": invalid amount expression after substitution: "+amountStr, 400)
		}

		// expand description
		desc := substituteVariables(tline.DescriptionExpr, in.VariableValues)

		// expand dimensions — resolve sub by code if specified
		dims := make([]domain.LineDimensionInput, 0, len(tline.DimensionDefaults))
		for _, td := range tline.DimensionDefaults {
			dt, err := uc.dimTypes.GetByCode(ctx, tenantID, td.DimensionTypeCode)
			if err != nil {
				return nil, apperror.New("TEMPLATE_DIM_NOT_FOUND",
					"dimension type not found: "+td.DimensionTypeCode, 400)
			}
			if td.FloatingSubCode == "" {
				// قابل تنظیم در زمان expand نیست — این dimension اضافه نمی‌شود
				continue
			}
			// resolve floating sub
			subs, _, err := uc.floatingSubs.List(ctx, tenantID, dt.ID, 1, 1, td.FloatingSubCode)
			if err != nil || len(subs) == 0 {
				return nil, apperror.New("TEMPLATE_SUB_NOT_FOUND",
					"floating sub not found: "+td.FloatingSubCode, 400)
			}
			dims = append(dims, domain.LineDimensionInput{
				DimensionTypeID: dt.ID,
				FloatingSubID:   subs[0].ID,
			})
		}

		var debit, credit decimal.Decimal
		if tline.Side == "debit" {
			debit = amount
		} else {
			credit = amount
		}

		createLines = append(createLines, domain.CreateLineInput{
			AccountID:   acc.ID,
			Description: desc,
			Debit:       debit,
			Credit:      credit,
			Dimensions:  dims,
		})
	}

	description := in.Description
	if description == "" {
		description = tmpl.Name + " — " + in.EntryDate.Format("2006-01-02")
	}

	createInput := &domain.CreateJournalInput{
		TenantID:     tenantID,
		FiscalYearID: in.FiscalYearID,
		EntryDate:    in.EntryDate,
		Description:  description,
		Source:       domain.SourceAuto,
		Lines:        createLines,
	}

	created, err := uc.journals.Create(ctx, createInput, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "journal_entry",
		EntityID:   created.ID,
		Action:     "expand_template",
		UserID:     userID,
		Note:       "From template: " + tmpl.Name,
	})

	return created, nil
}

// substituteVariables جایگذاری {key} با مقدار
func substituteVariables(expr string, values map[string]string) string {
	result := expr
	for key, val := range values {
		result = strings.ReplaceAll(result, "{"+key+"}", val)
	}
	return result
}
