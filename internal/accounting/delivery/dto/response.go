package dto

import (
	"github.com/shopspring/decimal"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
)

// ── Account ──────────────────────────────────────────────────────

type AccountResponse struct {
	ID                 uuid.UUID  `json:"id"`
	ParentID           *uuid.UUID `json:"parent_id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	Description        string     `json:"description"`
	AccountType        string     `json:"account_type"`
	Nature             string     `json:"nature"`
	Level              int        `json:"level"`
	Path               string     `json:"path"`
	IsPostable         bool       `json:"is_postable"`
	IsSystem           bool       `json:"is_system"`
	IsActive           bool       `json:"is_active"`
	RequiredDimensions []string   `json:"required_dimensions"`
	AllowedDimensions  []string   `json:"allowed_dimensions"`
	CurrencyCode       string     `json:"currency_code"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	Atr                *int16     `json:"atr"` // فقط کل
	Rsv                bool       `json:"rsv"` // ساخته‌ی برنامه — فرانت پیش از ویرایش/حذف هشدار می‌دهد
}

func ToAccountResponse(a *domain.LedgerAccount) *AccountResponse {
	return &AccountResponse{
		Atr: a.Atr, Rsv: a.Rsv,
		ID: a.ID, ParentID: a.ParentID, Code: a.Code, Name: a.Name,
		Description: a.Description, AccountType: string(a.AccountType),
		Nature: string(a.Nature), Level: a.Level, Path: a.Path,
		IsPostable: a.IsPostable, IsSystem: a.IsSystem, IsActive: a.IsActive,
		RequiredDimensions: a.RequiredDimensions,
		AllowedDimensions:  a.AllowedDimensions,
		CurrencyCode:       a.CurrencyCode,
		CreatedAt:          a.CreatedAt,
		UpdatedAt:          a.UpdatedAt,
	}
}

func ToAccountListResponse(accs []*domain.LedgerAccount) []*AccountResponse {
	out := make([]*AccountResponse, 0, len(accs))
	for _, a := range accs {
		out = append(out, ToAccountResponse(a))
	}
	return out
}

// AccountTreeNode درختی
type AccountTreeNode struct {
	*AccountResponse
	Children []*AccountTreeNode `json:"children"`
}

func ToTreeResponse(roots []*chart_of_accounts.AccountNode) []*AccountTreeNode {
	out := make([]*AccountTreeNode, 0, len(roots))
	for _, n := range roots {
		out = append(out, treeNode(n))
	}
	return out
}

func treeNode(n *chart_of_accounts.AccountNode) *AccountTreeNode {
	node := &AccountTreeNode{
		AccountResponse: ToAccountResponse(n.LedgerAccount),
		Children:        []*AccountTreeNode{},
	}
	for _, c := range n.Children {
		node.Children = append(node.Children, treeNode(c))
	}
	return node
}

// ── Floating Sub ─────────────────────────────────────────────────

type FloatingSubResponse struct {
	ID              uuid.UUID      `json:"id"`
	DimensionTypeID uuid.UUID      `json:"dimension_type_id"`
	Code            string         `json:"code"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	IsActive        bool           `json:"is_active"`
	Metadata        map[string]any `json:"metadata"`
	CreatedAt       time.Time      `json:"created_at"`
}

func ToFloatingSubResponse(s *domain.FloatingSub) *FloatingSubResponse {
	return &FloatingSubResponse{
		ID: s.ID, DimensionTypeID: s.DimensionTypeID,
		Code: s.Code, Name: s.Name, Description: s.Description,
		IsActive: s.IsActive, Metadata: s.Metadata, CreatedAt: s.CreatedAt,
	}
}

// ── Dimension Type ──────────────────────────────────────────────

type DimensionTypeResponse struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	IsSystem  bool      `json:"is_system"`
	SortOrder int       `json:"sort_order"`
}

func ToDimensionTypeResponse(d *domain.DimensionType) *DimensionTypeResponse {
	return &DimensionTypeResponse{
		ID: d.ID, Code: d.Code, Name: d.Name,
		IsSystem: d.IsSystem, SortOrder: d.SortOrder,
	}
}

// ── Journal Entry ───────────────────────────────────────────────

type JournalEntryResponse struct {
	ID              uuid.UUID              `json:"id"`
	FiscalYearID    uuid.UUID              `json:"fiscal_year_id"`
	DocumentNumber  int                    `json:"document_number"`
	JournalNumber   *int                   `json:"journal_number"`
	ReferenceNumber string                 `json:"reference_number"`
	EntryDate       string                 `json:"entry_date"` // ISO date
	Description     string                 `json:"description"`
	Status          string                 `json:"status"`
	Source          string                 `json:"source"`
	SourceRef       *uuid.UUID             `json:"source_ref"`
	TotalDebit      string                 `json:"total_debit"`
	TotalCredit     string                 `json:"total_credit"`
	IsBalanced      bool                   `json:"is_balanced"`
	Locked          bool                   `json:"locked"`
	Lines           []*JournalLineResponse `json:"lines"`
	CreatedAt       time.Time              `json:"created_at"`
	CreatedBy       uuid.UUID              `json:"created_by"`
	PostedAt        *time.Time             `json:"posted_at"`
	PostedBy        *uuid.UUID             `json:"posted_by"`
	VoidedAt        *time.Time             `json:"voided_at"`
	VoidReason      string                 `json:"void_reason"`
	// سند خودکار (ساخته‌ی موتور ثبت از مدرک مبدأ مثل رسید و حواله)
	IsAutomatic          bool   `json:"is_automatic"`
	SourceModule         string `json:"source_module,omitempty"`
	SourceDocumentID     string `json:"source_document_id,omitempty"`
	SourceDocumentNumber string `json:"source_document_number,omitempty"`
	SourceTitle          string `json:"source_title,omitempty"`
	// PostingSource — فقط برای سند خودکار موتور؛ سند در فرم دستی قفل است
	PostingSource *PostingSourceResponse `json:"posting_source,omitempty"`
}

// PostingSourceResponse — مدرک مبدأ سند خودکار
type PostingSourceResponse struct {
	DocumentTypeTitle string `json:"document_type_title"`
	Module            string `json:"module"`
	DocumentType      string `json:"document_type"`
	DocumentID        string `json:"document_id"`
	DocumentNumber    string `json:"document_number"`
	Revision          int64  `json:"revision,omitempty"`
}

type JournalLineResponse struct {
	ID           uuid.UUID              `json:"id"`
	LineNo       int                    `json:"line_no"`
	AccountID    uuid.UUID              `json:"account_id"`
	Description  string                 `json:"description"`
	Debit        string                 `json:"debit"`
	Credit       string                 `json:"credit"`
	CurrencyCode string                 `json:"currency_code"`
	FCAmount     string                 `json:"fc_amount"`
	ExchangeRate string                 `json:"exchange_rate"`
	Tafsilis     []*LineTafsiliResponse `json:"tafsilis"`
}

// LineTafsiliResponse — تفصیلی یک ردیف؛ کد کامل در فرانت از «کد معین-کد تفصیلی» ساخته می‌شود
type LineTafsiliResponse struct {
	ID     uuid.UUID `json:"id"`
	TypeID int16     `json:"type_id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
}

func ToJournalResponse(e *domain.JournalEntry) *JournalEntryResponse {
	resp := &JournalEntryResponse{
		ID: e.ID, FiscalYearID: e.FiscalYearID,
		DocumentNumber: e.DocumentNumber, JournalNumber: e.JournalNumber,
		ReferenceNumber: e.ReferenceNumber,
		EntryDate:       e.EntryDate.Format("2006-01-02"),
		Description:     e.Description,
		Status:          string(e.Status), Source: string(e.Source),
		SourceRef:   e.SourceRef,
		TotalDebit:  e.TotalDebit.String(),
		TotalCredit: e.TotalCredit.String(),
		IsBalanced:  e.IsBalanced(),
		Locked:      e.Locked,
		Lines:       []*JournalLineResponse{},
		CreatedAt:   e.CreatedAt, CreatedBy: e.CreatedBy,
		PostedAt: e.PostedAt, PostedBy: e.PostedBy,
		VoidedAt: e.VoidedAt, VoidReason: e.VoidReason,
		IsAutomatic: e.IsEngineGenerated(), SourceModule: e.SourceModule, SourceDocumentID: e.SourceDocumentID,
		SourceDocumentNumber: e.SourceDocumentNumber, SourceTitle: e.PostingDocumentTypeTitle,
	}
	if e.IsEngineGenerated() {
		resp.PostingSource = &PostingSourceResponse{
			DocumentTypeTitle: e.PostingDocumentTypeTitle, Module: e.SourceModule, DocumentType: e.SourceDocumentType,
			DocumentID: e.SourceDocumentID, DocumentNumber: e.SourceDocumentNumber, Revision: e.SourceRevision,
		}
	}
	for _, l := range e.Lines {
		ll := &JournalLineResponse{
			ID: l.ID, LineNo: l.LineNo, AccountID: l.AccountID,
			Description:  l.Description,
			Debit:        l.Debit.String(),
			Credit:       l.Credit.String(),
			CurrencyCode: l.CurrencyCode,
			FCAmount:     l.FCAmount.String(),
			ExchangeRate: l.ExchangeRate.String(),
			Tafsilis:     []*LineTafsiliResponse{},
		}
		for _, t := range l.Tafsilis {
			ll.Tafsilis = append(ll.Tafsilis, &LineTafsiliResponse{
				ID: t.TafsiliID, TypeID: t.TypeID, Code: t.Code, Name: t.Name,
			})
		}
		resp.Lines = append(resp.Lines, ll)
	}
	return resp
}

// ── Fiscal Year ──────────────────────────────────────────────────

type FiscalYearResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Status    string    `json:"status"`

	// ── حفظ‌شده از مخزن ──
	Description *string `json:"description"`
}

func ToFiscalYearResponse(fy *domain.FiscalYear) *FiscalYearResponse {
	return &FiscalYearResponse{
		ID: fy.ID, Name: fy.Name,
		StartDate: fy.StartDate.Format("2006-01-02"),
		EndDate:   fy.EndDate.Format("2006-01-02"),
		Status:    string(fy.Status),
	}
}

// ── Phase 2 Responses ────────────────────────────────────────────

type EntryTemplateResponse struct {
	ID           uuid.UUID                 `json:"id"`
	Name         string                    `json:"name"`
	Description  string                    `json:"description"`
	IsActive     bool                      `json:"is_active"`
	TemplateData []domain.TemplateLine     `json:"template_data"`
	Variables    []domain.TemplateVariable `json:"variables"`
	CreatedAt    time.Time                 `json:"created_at"`
}

func ToTemplateResponse(t *domain.EntryTemplate) *EntryTemplateResponse {
	return &EntryTemplateResponse{
		ID: t.ID, Name: t.Name, Description: t.Description,
		IsActive: t.IsActive, TemplateData: t.TemplateData,
		Variables: t.Variables, CreatedAt: t.CreatedAt,
	}
}

type RecurringEntryResponse struct {
	ID             uuid.UUID         `json:"id"`
	TemplateID     uuid.UUID         `json:"template_id"`
	Name           string            `json:"name"`
	Frequency      string            `json:"frequency"`
	DayOfMonth     *int              `json:"day_of_month"`
	DayOfWeek      *int              `json:"day_of_week"`
	StartDate      string            `json:"start_date"`
	EndDate        *string           `json:"end_date"`
	LastRunDate    *string           `json:"last_run_date"`
	NextRunDate    *string           `json:"next_run_date"`
	IsActive       bool              `json:"is_active"`
	VariableValues map[string]string `json:"variable_values"`
}

func ToRecurringResponse(r *domain.RecurringEntry) *RecurringEntryResponse {
	resp := &RecurringEntryResponse{
		ID: r.ID, TemplateID: r.TemplateID, Name: r.Name,
		Frequency:      string(r.Frequency),
		DayOfMonth:     r.DayOfMonth,
		DayOfWeek:      r.DayOfWeek,
		StartDate:      r.StartDate.Format("2006-01-02"),
		IsActive:       r.IsActive,
		VariableValues: r.VariableValues,
	}
	if r.EndDate != nil {
		s := r.EndDate.Format("2006-01-02")
		resp.EndDate = &s
	}
	if r.LastRunDate != nil {
		s := r.LastRunDate.Format("2006-01-02")
		resp.LastRunDate = &s
	}
	if r.NextRunDate != nil {
		s := r.NextRunDate.Format("2006-01-02")
		resp.NextRunDate = &s
	}
	return resp
}

type AggregateResponse struct {
	AggregateEntry *JournalEntryResponse `json:"aggregate_entry"`
	SourceCount    int                   `json:"source_count"`
	TotalAmount    string                `json:"total_amount"`
}

type RunDueResponse struct {
	Results    []RunDueResultDTO `json:"results"`
	TotalRun   int               `json:"total_run"`
	Successful int               `json:"successful"`
	Failed     int               `json:"failed"`
}

type RunDueResultDTO struct {
	RecurringID string  `json:"recurring_id"`
	Name        string  `json:"name"`
	JournalID   *string `json:"journal_id,omitempty"`
	Success     bool    `json:"success"`
	Error       string  `json:"error,omitempty"`
}

// ════════════════════════════════════════════════════════════
// Phase 3 — Report Responses
// ════════════════════════════════════════════════════════════

// ── Trial Balance ────────────────────────────────────────────────

type TrialBalanceRowDTO struct {
	AccountID     uuid.UUID `json:"account_id"`
	AccountCode   string    `json:"account_code"`
	AccountName   string    `json:"account_name"`
	AccountType   string    `json:"account_type"`
	OpeningDebit  string    `json:"opening_debit"`
	OpeningCredit string    `json:"opening_credit"`
	PeriodDebit   string    `json:"period_debit"`
	PeriodCredit  string    `json:"period_credit"`
	ClosingDebit  string    `json:"closing_debit"`
	ClosingCredit string    `json:"closing_credit"`
	// مانده‌های خالص (هر مانده فقط در یک طرف)
	OpeningBalanceDebit  string `json:"opening_balance_debit"`
	OpeningBalanceCredit string `json:"opening_balance_credit"`
	ClosingBalanceDebit  string `json:"closing_balance_debit"`
	ClosingBalanceCredit string `json:"closing_balance_credit"`
	// سطح حساب (۰ طبقه … ۳ معین) برای تورفتگی و تفکیک در نمایش
	AccountLevel int `json:"account_level"`
}

type TrialBalanceResponse struct {
	Rows                      []*TrialBalanceRowDTO `json:"rows"`
	TotalOpeningDebit         string                `json:"total_opening_debit"`
	TotalOpeningCredit        string                `json:"total_opening_credit"`
	TotalPeriodDebit          string                `json:"total_period_debit"`
	TotalPeriodCredit         string                `json:"total_period_credit"`
	TotalClosingDebit         string                `json:"total_closing_debit"`
	TotalClosingCredit        string                `json:"total_closing_credit"`
	TotalOpeningBalanceDebit  string                `json:"total_opening_balance_debit"`
	TotalOpeningBalanceCredit string                `json:"total_opening_balance_credit"`
	TotalClosingBalanceDebit  string                `json:"total_closing_balance_debit"`
	TotalClosingBalanceCredit string                `json:"total_closing_balance_credit"`
	IsBalanced                bool                  `json:"is_balanced"`
}

func ToTrialBalanceResponse(r *domain.TrialBalanceReport) *TrialBalanceResponse {
	rows := make([]*TrialBalanceRowDTO, 0, len(r.Rows))
	for _, row := range r.Rows {
		rows = append(rows, &TrialBalanceRowDTO{
			AccountID: row.AccountID, AccountCode: row.AccountCode,
			AccountName: row.AccountName, AccountType: string(row.AccountType),
			OpeningDebit: row.OpeningDebit.String(), OpeningCredit: row.OpeningCredit.String(),
			PeriodDebit: row.PeriodDebit.String(), PeriodCredit: row.PeriodCredit.String(),
			ClosingDebit: row.ClosingDebit.String(), ClosingCredit: row.ClosingCredit.String(),
			OpeningBalanceDebit: row.OpeningBalanceDebit.String(), OpeningBalanceCredit: row.OpeningBalanceCredit.String(),
			ClosingBalanceDebit: row.ClosingBalanceDebit.String(), ClosingBalanceCredit: row.ClosingBalanceCredit.String(),
			AccountLevel: row.AccountLevel,
		})
	}
	return &TrialBalanceResponse{
		Rows:                      rows,
		TotalOpeningDebit:         r.TotalOpeningDebit.String(),
		TotalOpeningCredit:        r.TotalOpeningCredit.String(),
		TotalPeriodDebit:          r.TotalPeriodDebit.String(),
		TotalPeriodCredit:         r.TotalPeriodCredit.String(),
		TotalClosingDebit:         r.TotalClosingDebit.String(),
		TotalClosingCredit:        r.TotalClosingCredit.String(),
		TotalOpeningBalanceDebit:  r.TotalOpeningBalanceDebit.String(),
		TotalOpeningBalanceCredit: r.TotalOpeningBalanceCredit.String(),
		TotalClosingBalanceDebit:  r.TotalClosingBalanceDebit.String(),
		TotalClosingBalanceCredit: r.TotalClosingBalanceCredit.String(),
		IsBalanced:                r.IsBalanced,
	}
}

// ── General Ledger ───────────────────────────────────────────────

type GLRowDTO struct {
	EntryID          uuid.UUID `json:"entry_id"`
	DocumentNumber   int       `json:"document_number"`
	JournalNumber    *int      `json:"journal_number"`
	EntryDate        string    `json:"entry_date"`
	EntryDescription string    `json:"entry_description"`
	LineDescription  string    `json:"line_description"`
	Debit            string    `json:"debit"`
	Credit           string    `json:"credit"`
	RunningBalance   string    `json:"running_balance"`
}

type GLResponse struct {
	AccountID      uuid.UUID   `json:"account_id"`
	AccountCode    string      `json:"account_code"`
	AccountName    string      `json:"account_name"`
	OpeningBalance string      `json:"opening_balance"`
	Rows           []*GLRowDTO `json:"rows"`
	TotalDebit     string      `json:"total_debit"`
	TotalCredit    string      `json:"total_credit"`
	ClosingBalance string      `json:"closing_balance"`
}

func ToGLResponse(r *domain.GeneralLedgerReport) *GLResponse {
	rows := make([]*GLRowDTO, 0, len(r.Rows))
	for _, row := range r.Rows {
		rows = append(rows, &GLRowDTO{
			EntryID: row.EntryID, DocumentNumber: row.DocumentNumber,
			JournalNumber:    row.JournalNumber,
			EntryDate:        row.EntryDate.Format("2006-01-02"),
			EntryDescription: row.EntryDescription,
			LineDescription:  row.LineDescription,
			Debit:            row.Debit.String(), Credit: row.Credit.String(),
			RunningBalance: row.RunningBalance.String(),
		})
	}
	return &GLResponse{
		AccountID: r.AccountID, AccountCode: r.AccountCode, AccountName: r.AccountName,
		OpeningBalance: r.OpeningBalance.String(),
		Rows:           rows,
		TotalDebit:     r.TotalDebit.String(),
		TotalCredit:    r.TotalCredit.String(),
		ClosingBalance: r.ClosingBalance.String(),
	}
}

// ── Journal Ledger ───────────────────────────────────────────────

type JLLineDTO struct {
	LineNo          int    `json:"line_no"`
	AccountCode     string `json:"account_code"`
	AccountName     string `json:"account_name"`
	Description     string `json:"description"`
	Debit           string `json:"debit"`
	Credit          string `json:"credit"`
	DimensionsLabel string `json:"dimensions_label"`
}

type JLRowDTO struct {
	EntryID        uuid.UUID    `json:"entry_id"`
	DocumentNumber int          `json:"document_number"`
	JournalNumber  *int         `json:"journal_number"`
	EntryDate      string       `json:"entry_date"`
	Description    string       `json:"description"`
	Status         string       `json:"status"`
	TotalDebit     string       `json:"total_debit"`
	TotalCredit    string       `json:"total_credit"`
	Lines          []*JLLineDTO `json:"lines"`
}

func ToJournalLedgerRows(rows []*domain.JournalLedgerRow) []*JLRowDTO {
	out := make([]*JLRowDTO, 0, len(rows))
	for _, r := range rows {
		lines := make([]*JLLineDTO, 0, len(r.Lines))
		for _, l := range r.Lines {
			lines = append(lines, &JLLineDTO{
				LineNo: l.LineNo, AccountCode: l.AccountCode, AccountName: l.AccountName,
				Description: l.Description,
				Debit:       l.Debit.String(), Credit: l.Credit.String(),
				DimensionsLabel: l.DimensionsLabel,
			})
		}
		out = append(out, &JLRowDTO{
			EntryID: r.EntryID, DocumentNumber: r.DocumentNumber,
			JournalNumber: r.JournalNumber,
			EntryDate:     r.EntryDate.Format("2006-01-02"),
			Description:   r.Description, Status: string(r.Status),
			TotalDebit: r.TotalDebit.String(), TotalCredit: r.TotalCredit.String(),
			Lines: lines,
		})
	}
	return out
}

// ── Subsidiary Ledger ────────────────────────────────────────────

type SLRowDTO struct {
	EntryID          uuid.UUID `json:"entry_id"`
	DocumentNumber   int       `json:"document_number"`
	JournalNumber    *int      `json:"journal_number"`
	EntryDate        string    `json:"entry_date"`
	EntryDescription string    `json:"entry_description"`
	LineDescription  string    `json:"line_description"`
	Debit            string    `json:"debit"`
	Credit           string    `json:"credit"`
	RunningBalance   string    `json:"running_balance"`
}

type SLGroupDTO struct {
	GroupKey       string      `json:"group_key"`
	GroupLabel     string      `json:"group_label"`
	OpeningBalance string      `json:"opening_balance"`
	Rows           []*SLRowDTO `json:"rows"`
	TotalDebit     string      `json:"total_debit"`
	TotalCredit    string      `json:"total_credit"`
	ClosingBalance string      `json:"closing_balance"`
}

type SLResponse struct {
	AccountID   uuid.UUID     `json:"account_id"`
	AccountCode string        `json:"account_code"`
	AccountName string        `json:"account_name"`
	GroupBy     string        `json:"group_by"`
	Groups      []*SLGroupDTO `json:"groups"`
}

func ToSLResponse(r *domain.SubsidiaryLedgerReport) *SLResponse {
	groups := make([]*SLGroupDTO, 0, len(r.Groups))
	for _, g := range r.Groups {
		rows := make([]*SLRowDTO, 0, len(g.Rows))
		for _, row := range g.Rows {
			rows = append(rows, &SLRowDTO{
				EntryID: row.EntryID, DocumentNumber: row.DocumentNumber,
				JournalNumber:    row.JournalNumber,
				EntryDate:        row.EntryDate.Format("2006-01-02"),
				EntryDescription: row.EntryDescription,
				LineDescription:  row.LineDescription,
				Debit:            row.Debit.String(), Credit: row.Credit.String(),
				RunningBalance: row.RunningBalance.String(),
			})
		}
		groups = append(groups, &SLGroupDTO{
			GroupKey: g.GroupKey, GroupLabel: g.GroupLabel,
			OpeningBalance: g.OpeningBalance.String(),
			Rows:           rows,
			TotalDebit:     g.TotalDebit.String(),
			TotalCredit:    g.TotalCredit.String(),
			ClosingBalance: g.ClosingBalance.String(),
		})
	}
	return &SLResponse{
		AccountID: r.AccountID, AccountCode: r.AccountCode,
		AccountName: r.AccountName, GroupBy: r.GroupBy,
		Groups: groups,
	}
}

// ── Balance Sheet ────────────────────────────────────────────────

type BSItemDTO struct {
	AccountCode string       `json:"account_code"`
	AccountName string       `json:"account_name"`
	Level       int          `json:"level"`
	Balance     string       `json:"balance"`
	Children    []*BSItemDTO `json:"children"`
	// مقایسه‌ای (null اگر مقایسه فعال نباشد)
	CompareBalance  *string `json:"compare_balance,omitempty"`
	Variance        *string `json:"variance,omitempty"`
	VariancePercent *string `json:"variance_percent,omitempty"`
}

type BalanceSheetResponse struct {
	AsOfDate          string       `json:"as_of_date"`
	Assets            []*BSItemDTO `json:"assets"`
	Liabilities       []*BSItemDTO `json:"liabilities"`
	Equity            []*BSItemDTO `json:"equity"`
	TotalAssets       string       `json:"total_assets"`
	TotalLiabilities  string       `json:"total_liabilities"`
	TotalEquity       string       `json:"total_equity"`
	NetIncomeOfPeriod string       `json:"net_income_of_period"`
	IsBalanced        bool         `json:"is_balanced"`
	// مقایسه‌ای
	CompareDate             *string `json:"compare_date,omitempty"`
	CompareLabel            string  `json:"compare_label,omitempty"`
	CompareTotalAssets      *string `json:"compare_total_assets,omitempty"`
	CompareTotalLiabilities *string `json:"compare_total_liabilities,omitempty"`
	CompareTotalEquity      *string `json:"compare_total_equity,omitempty"`
	CompareNetIncome        *string `json:"compare_net_income,omitempty"`
}

func decPtr(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	v := d.String()
	return &v
}

func ToBalanceSheetResponse(r *domain.BalanceSheetReport) *BalanceSheetResponse {
	out := &BalanceSheetResponse{
		AsOfDate:                r.AsOfDate.Format("2006-01-02"),
		Assets:                  convertBSItems(r.Assets),
		Liabilities:             convertBSItems(r.Liabilities),
		Equity:                  convertBSItems(r.Equity),
		TotalAssets:             r.TotalAssets.String(),
		TotalLiabilities:        r.TotalLiabilities.String(),
		TotalEquity:             r.TotalEquity.String(),
		NetIncomeOfPeriod:       r.NetIncomeOfPeriod.String(),
		IsBalanced:              r.IsBalanced,
		CompareLabel:            r.CompareLabel,
		CompareTotalAssets:      decPtr(r.CompareTotalAssets),
		CompareTotalLiabilities: decPtr(r.CompareTotalLiabilities),
		CompareTotalEquity:      decPtr(r.CompareTotalEquity),
		CompareNetIncome:        decPtr(r.CompareNetIncome),
	}
	if r.CompareDate != nil {
		d := r.CompareDate.Format("2006-01-02")
		out.CompareDate = &d
	}
	return out
}

func convertBSItems(items []*domain.BalanceSheetItem) []*BSItemDTO {
	result := make([]*BSItemDTO, 0, len(items))
	for _, item := range items {
		result = append(result, &BSItemDTO{
			AccountCode: item.AccountCode, AccountName: item.AccountName,
			Level: item.Level, Balance: item.Balance.String(),
			Children:        convertBSItems(item.Children),
			CompareBalance:  decPtr(item.CompareBalance),
			Variance:        decPtr(item.Variance),
			VariancePercent: decPtr(item.VariancePercent),
		})
	}
	return result
}

// ── Profit & Loss ────────────────────────────────────────────────

type PnLItemDTO struct {
	AccountCode string        `json:"account_code"`
	AccountName string        `json:"account_name"`
	Level       int           `json:"level"`
	Amount      string        `json:"amount"`
	Children    []*PnLItemDTO `json:"children"`
	// مقایسه‌ای
	CompareAmount   string `json:"compare_amount,omitempty"`
	Variance        string `json:"variance,omitempty"`
	VariancePercent string `json:"variance_percent,omitempty"`
}

type PnLResponse struct {
	FromDate     string        `json:"from_date"`
	ToDate       string        `json:"to_date"`
	Revenues     []*PnLItemDTO `json:"revenues"`
	Expenses     []*PnLItemDTO `json:"expenses"`
	TotalRevenue string        `json:"total_revenue"`
	TotalExpense string        `json:"total_expense"`
	NetIncome    string        `json:"net_income"`
	// مقایسه‌ای
	IsComparative       bool   `json:"is_comparative"`
	CompareFromDate     string `json:"compare_from_date,omitempty"`
	CompareToDate       string `json:"compare_to_date,omitempty"`
	CompareTotalRevenue string `json:"compare_total_revenue,omitempty"`
	CompareTotalExpense string `json:"compare_total_expense,omitempty"`
	CompareNetIncome    string `json:"compare_net_income,omitempty"`
}

func ToPnLResponse(r *domain.PnLReport) *PnLResponse {
	resp := &PnLResponse{
		FromDate:      r.FromDate.Format("2006-01-02"),
		ToDate:        r.ToDate.Format("2006-01-02"),
		Revenues:      convertPnLItems(r.Revenues),
		Expenses:      convertPnLItems(r.Expenses),
		TotalRevenue:  r.TotalRevenue.String(),
		TotalExpense:  r.TotalExpense.String(),
		NetIncome:     r.NetIncome.String(),
		IsComparative: r.IsComparative,
	}
	if r.IsComparative {
		resp.CompareFromDate = r.CompareFromDate.Format("2006-01-02")
		resp.CompareToDate = r.CompareToDate.Format("2006-01-02")
		resp.CompareTotalRevenue = r.CompareTotalRevenue.String()
		resp.CompareTotalExpense = r.CompareTotalExpense.String()
		resp.CompareNetIncome = r.CompareNetIncome.String()
	}
	return resp
}

func convertPnLItems(items []*domain.PnLItem) []*PnLItemDTO {
	result := make([]*PnLItemDTO, 0, len(items))
	for _, item := range items {
		dto := &PnLItemDTO{
			AccountCode: item.AccountCode, AccountName: item.AccountName,
			Level: item.Level, Amount: item.Amount.String(),
			Children: convertPnLItems(item.Children),
		}
		// فیلدهای مقایسه‌ای فقط وقتی پر می‌شوند که مقایسه فعال باشد
		if !item.CompareAmount.IsZero() || !item.Variance.IsZero() {
			dto.CompareAmount = item.CompareAmount.String()
			dto.Variance = item.Variance.String()
			dto.VariancePercent = item.VariancePercent.String()
		}
		result = append(result, dto)
	}
	return result
}

// ── Account Browse ───────────────────────────────────────────────

type AccountBrowseNodeDTO struct {
	AccountID     uuid.UUID               `json:"account_id"`
	AccountCode   string                  `json:"account_code"`
	AccountName   string                  `json:"account_name"`
	AccountType   string                  `json:"account_type"`
	Level         int                     `json:"level"`
	ParentID      *uuid.UUID              `json:"parent_id"`
	OpeningDebit  string                  `json:"opening_debit"`
	OpeningCredit string                  `json:"opening_credit"`
	PeriodDebit   string                  `json:"period_debit"`
	PeriodCredit  string                  `json:"period_credit"`
	ClosingDebit  string                  `json:"closing_debit"`
	ClosingCredit string                  `json:"closing_credit"`
	NetBalance    string                  `json:"net_balance"`
	Children      []*AccountBrowseNodeDTO `json:"children"`
}

// ── Cash Flow Statement ──────────────────────────────────────────

type CashFlowLineDTO struct {
	Label       string `json:"label"`
	Amount      string `json:"amount"`
	IsSubtotal  bool   `json:"is_subtotal"`
	IsNegative  bool   `json:"is_negative"`
	AccountCode string `json:"account_code,omitempty"`
}

type CashFlowSectionDTO struct {
	Category string             `json:"category"`
	Title    string             `json:"title"`
	Lines    []*CashFlowLineDTO `json:"lines"`
	Subtotal string             `json:"subtotal"`
}

type CashFlowResponse struct {
	Method              string              `json:"method"`
	FromDate            string              `json:"from_date"`
	ToDate              string              `json:"to_date"`
	Operating           *CashFlowSectionDTO `json:"operating"`
	Investing           *CashFlowSectionDTO `json:"investing"`
	Financing           *CashFlowSectionDTO `json:"financing"`
	NetCashChange       string              `json:"net_cash_change"`
	CashAtBeginning     string              `json:"cash_at_beginning"`
	CashAtEnd           string              `json:"cash_at_end"`
	CalculatedNetChange string              `json:"calculated_net_change"`
	IsBalanced          bool                `json:"is_balanced"`
	Difference          string              `json:"difference"`
}

func ToCashFlowResponse(r *domain.CashFlowReport) *CashFlowResponse {
	return &CashFlowResponse{
		Method:              string(r.Method),
		FromDate:            r.FromDate.Format("2006-01-02"),
		ToDate:              r.ToDate.Format("2006-01-02"),
		Operating:           convertCFSection(r.Operating),
		Investing:           convertCFSection(r.Investing),
		Financing:           convertCFSection(r.Financing),
		NetCashChange:       r.NetCashChange.String(),
		CashAtBeginning:     r.CashAtBeginning.String(),
		CashAtEnd:           r.CashAtEnd.String(),
		CalculatedNetChange: r.CalculatedNetChange.String(),
		IsBalanced:          r.IsBalanced,
		Difference:          r.Difference.String(),
	}
}

func convertCFSection(s *domain.CashFlowSection) *CashFlowSectionDTO {
	if s == nil {
		return nil
	}
	out := &CashFlowSectionDTO{
		Category: string(s.Category),
		Title:    s.Title,
		Subtotal: s.Subtotal.String(),
		Lines:    make([]*CashFlowLineDTO, 0, len(s.Lines)),
	}
	for _, l := range s.Lines {
		out.Lines = append(out.Lines, &CashFlowLineDTO{
			Label:       l.Label,
			Amount:      l.Amount.String(),
			IsSubtotal:  l.IsSubtotal,
			IsNegative:  l.IsNegative,
			AccountCode: l.AccountCode,
		})
	}
	return out
}

// ── تراز تفصیلی شناور ───────────────────────────────────────────

type FloatingTBRowDTO struct {
	FloatingSubID        uuid.UUID `json:"floating_sub_id"`
	FloatingSubCode      string    `json:"floating_sub_code"`
	FloatingSubName      string    `json:"floating_sub_name"`
	PeriodDebit          string    `json:"period_debit"`
	PeriodCredit         string    `json:"period_credit"`
	OpeningBalanceDebit  string    `json:"opening_balance_debit"`
	OpeningBalanceCredit string    `json:"opening_balance_credit"`
	ClosingBalanceDebit  string    `json:"closing_balance_debit"`
	ClosingBalanceCredit string    `json:"closing_balance_credit"`
}

type FloatingTBResponse struct {
	TafsiliType               *int16              `json:"tafsili_type"`
	TafsiliTypeName           string              `json:"tafsili_type_name"`
	AccountID                 *uuid.UUID          `json:"account_id"`
	AccountCode               string              `json:"account_code"`
	AccountName               string              `json:"account_name"`
	Rows                      []*FloatingTBRowDTO `json:"rows"`
	TotalPeriodDebit          string              `json:"total_period_debit"`
	TotalPeriodCredit         string              `json:"total_period_credit"`
	TotalOpeningBalanceDebit  string              `json:"total_opening_balance_debit"`
	TotalOpeningBalanceCredit string              `json:"total_opening_balance_credit"`
	TotalClosingBalanceDebit  string              `json:"total_closing_balance_debit"`
	TotalClosingBalanceCredit string              `json:"total_closing_balance_credit"`
}

func ToFloatingTBResponse(r *domain.FloatingTrialBalanceReport) *FloatingTBResponse {
	rows := make([]*FloatingTBRowDTO, 0, len(r.Rows))
	for _, x := range r.Rows {
		rows = append(rows, &FloatingTBRowDTO{
			FloatingSubID: x.FloatingSubID, FloatingSubCode: x.FloatingSubCode, FloatingSubName: x.FloatingSubName,
			PeriodDebit: x.PeriodDebit.String(), PeriodCredit: x.PeriodCredit.String(),
			OpeningBalanceDebit: x.OpeningBalanceDebit.String(), OpeningBalanceCredit: x.OpeningBalanceCredit.String(),
			ClosingBalanceDebit: x.ClosingBalanceDebit.String(), ClosingBalanceCredit: x.ClosingBalanceCredit.String(),
		})
	}
	return &FloatingTBResponse{
		TafsiliType: r.TafsiliType, TafsiliTypeName: r.TafsiliTypeName,
		AccountID: r.AccountID, AccountCode: r.AccountCode, AccountName: r.AccountName,
		Rows:                      rows,
		TotalPeriodDebit:          r.TotalPeriodDebit.String(),
		TotalPeriodCredit:         r.TotalPeriodCredit.String(),
		TotalOpeningBalanceDebit:  r.TotalOpeningBalanceDebit.String(),
		TotalOpeningBalanceCredit: r.TotalOpeningBalanceCredit.String(),
		TotalClosingBalanceDebit:  r.TotalClosingBalanceDebit.String(),
		TotalClosingBalanceCredit: r.TotalClosingBalanceCredit.String(),
	}
}

// ── سن مطالبات / بدهی‌ها ─────────────────────────────────────────

type AgingRowDTO struct {
	FloatingSubID   uuid.UUID `json:"floating_sub_id"`
	FloatingSubCode string    `json:"floating_sub_code"`
	FloatingSubName string    `json:"floating_sub_name"`
	Balance         string    `json:"balance"`
	Buckets         []string  `json:"buckets"`
	OldestDays      int       `json:"oldest_days"`
}

type AgingResponse struct {
	AsOfDate      string         `json:"as_of_date"`
	Direction     string         `json:"direction"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountCode   string         `json:"account_code"`
	AccountName   string         `json:"account_name"`
	DimensionType string         `json:"dimension_type"`
	BucketLabels  []string       `json:"bucket_labels"`
	Rows          []*AgingRowDTO `json:"rows"`
	Total         string         `json:"total"`
	BucketTotals  []string       `json:"bucket_totals"`
}

func ToAgingResponse(r *domain.AgingReport) *AgingResponse {
	rows := make([]*AgingRowDTO, 0, len(r.Rows))
	for _, x := range r.Rows {
		b := make([]string, len(x.Buckets))
		for i, v := range x.Buckets {
			b[i] = v.String()
		}
		rows = append(rows, &AgingRowDTO{
			FloatingSubID: x.FloatingSubID, FloatingSubCode: x.FloatingSubCode, FloatingSubName: x.FloatingSubName,
			Balance: x.Balance.String(), Buckets: b, OldestDays: x.OldestDays,
		})
	}
	bt := make([]string, len(r.BucketTotals))
	for i, v := range r.BucketTotals {
		bt[i] = v.String()
	}
	return &AgingResponse{
		AsOfDate: r.AsOfDate.Format("2006-01-02"), Direction: r.Direction,
		AccountID: r.AccountID, AccountCode: r.AccountCode, AccountName: r.AccountName,
		DimensionType: r.DimensionType, BucketLabels: r.BucketLabels,
		Rows: rows, Total: r.Total.String(), BucketTotals: bt,
	}
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

func ToFSLResponse(r *domain.FloatingSubLedgerReport) *FSLResponse {
	rows := make([]*FSLRowDTO, 0, len(r.Rows))
	for _, row := range r.Rows {
		rows = append(rows, &FSLRowDTO{
			EntryID: row.EntryID, DocumentNumber: row.DocumentNumber,
			JournalNumber:    row.JournalNumber,
			EntryDate:        row.EntryDate.Format("2006-01-02"),
			EntryDescription: row.EntryDescription,
			LineDescription:  row.LineDescription,
			AccountCode:      row.AccountCode, AccountName: row.AccountName,
			Debit: row.Debit.String(), Credit: row.Credit.String(),
			RunningBalance: row.RunningBalance.String(),
		})
	}
	return &FSLResponse{
		FloatingSubID: r.FloatingSubID, SubCode: r.SubCode, SubName: r.SubName,
		DimensionType:  r.DimensionType,
		OpeningBalance: r.OpeningBalance.String(),
		Rows:           rows,
		TotalDebit:     r.TotalDebit.String(),
		TotalCredit:    r.TotalCredit.String(),
		ClosingBalance: r.ClosingBalance.String(),
	}
}

type FSLResponse struct {
	FloatingSubID  uuid.UUID    `json:"floating_sub_id"`
	SubCode        string       `json:"sub_code"`
	SubName        string       `json:"sub_name"`
	DimensionType  string       `json:"dimension_type"`
	OpeningBalance string       `json:"opening_balance"`
	Rows           []*FSLRowDTO `json:"rows"`
	TotalDebit     string       `json:"total_debit"`
	TotalCredit    string       `json:"total_credit"`
	ClosingBalance string       `json:"closing_balance"`
}

type FSLRowDTO struct {
	EntryID          uuid.UUID `json:"entry_id"`
	DocumentNumber   int       `json:"document_number"`
	JournalNumber    *int      `json:"journal_number"`
	EntryDate        string    `json:"entry_date"`
	EntryDescription string    `json:"entry_description"`
	LineDescription  string    `json:"line_description"`
	AccountCode      string    `json:"account_code"`
	AccountName      string    `json:"account_name"`
	Debit            string    `json:"debit"`
	Credit           string    `json:"credit"`
	RunningBalance   string    `json:"running_balance"`
}
