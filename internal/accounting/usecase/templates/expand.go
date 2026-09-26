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
	tafsilis     domain.TafsiliRepository
	fiscalYears  domain.FiscalYearRepository
	audit        domain.AuditLogRepository
}

func NewExpandUseCase(
	templates domain.TemplateRepository,
	journals domain.JournalRepository,
	accounts domain.AccountRepository,
	tafsilis domain.TafsiliRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *ExpandUseCase {
	return &ExpandUseCase{
		templates: templates, journals: journals, accounts: accounts,
		tafsilis: tafsilis,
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
			"این قالب غیرفعال است", 400)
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

		// تفصیلی‌های پیش‌فرض: هر کد میان تفصیلی‌های مجاز معینِ همین ردیف
		tafIDs := make([]uuid.UUID, 0, len(tline.TafsiliCodes))
		for _, code := range tline.TafsiliCodes {
			found, err := uc.tafsilis.ListAccessibleForMoen(ctx, tenantID, acc.ID, code, 5)
			if err != nil {
				return nil, err
			}
			var hit *domain.Tafsili
			for _, t := range found {
				if t.Code == code {
					hit = t
					break
				}
			}
			if hit == nil {
				return nil, apperror.New("TEMPLATE_TAFSILI_NOT_FOUND",
					"تفصیلی "+code+" روی سرفصل "+tline.AccountCode+" پیدا نشد یا مجاز نیست", 400)
			}
			tafIDs = append(tafIDs, hit.ID)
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
			TafsiliIDs:  tafIDs,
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
