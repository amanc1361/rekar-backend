package dto

import (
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
}

func ToAccountResponse(a *domain.LedgerAccount) *AccountResponse {
	return &AccountResponse{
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
}

type JournalLineResponse struct {
	ID           uuid.UUID                `json:"id"`
	LineNo       int                      `json:"line_no"`
	AccountID    uuid.UUID                `json:"account_id"`
	Description  string                   `json:"description"`
	Debit        string                   `json:"debit"`
	Credit       string                   `json:"credit"`
	CurrencyCode string                   `json:"currency_code"`
	FCAmount     string                   `json:"fc_amount"`
	ExchangeRate string                   `json:"exchange_rate"`
	Dimensions   []*LineDimensionResponse `json:"dimensions"`
}

type LineDimensionResponse struct {
	DimensionTypeID   uuid.UUID `json:"dimension_type_id"`
	DimensionTypeCode string    `json:"dimension_type_code"`
	FloatingSubID     uuid.UUID `json:"floating_sub_id"`
	FloatingSubCode   string    `json:"floating_sub_code"`
	FloatingSubName   string    `json:"floating_sub_name"`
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
			Dimensions:   []*LineDimensionResponse{},
		}
		for _, d := range l.Dimensions {
			ll.Dimensions = append(ll.Dimensions, &LineDimensionResponse{
				DimensionTypeID:   d.DimensionTypeID,
				DimensionTypeCode: d.DimensionTypeCode,
				FloatingSubID:     d.FloatingSubID,
				FloatingSubCode:   d.FloatingSubCode,
				FloatingSubName:   d.FloatingSubName,
			})
		}
		resp.Lines = append(resp.Lines, ll)
	}
	return resp
}

// ── Fiscal Year ──────────────────────────────────────────────────

type FiscalYearResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	StartDate   string    `json:"start_date"`
	EndDate     string    `json:"end_date"`
	Status      string    `json:"status"`
}

func ToFiscalYearResponse(fy *domain.FiscalYear) *FiscalYearResponse {
	return &FiscalYearResponse{
		ID: fy.ID, Name: fy.Name, Description: fy.Description,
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
}

type TrialBalanceResponse struct {
	Rows               []*TrialBalanceRowDTO `json:"rows"`
	TotalOpeningDebit  string                `json:"total_opening_debit"`
	TotalOpeningCredit string                `json:"total_opening_credit"`
	TotalPeriodDebit   string                `json:"total_period_debit"`
	TotalPeriodCredit  string                `json:"total_period_credit"`
	TotalClosingDebit  string                `json:"total_closing_debit"`
	TotalClosingCredit string                `json:"total_closing_credit"`
	IsBalanced         bool                  `json:"is_balanced"`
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
		})
	}
	return &TrialBalanceResponse{
		Rows:               rows,
		TotalOpeningDebit:  r.TotalOpeningDebit.String(),
		TotalOpeningCredit: r.TotalOpeningCredit.String(),
		TotalPeriodDebit:   r.TotalPeriodDebit.String(),
		TotalPeriodCredit:  r.TotalPeriodCredit.String(),
		TotalClosingDebit:  r.TotalClosingDebit.String(),
		TotalClosingCredit: r.TotalClosingCredit.String(),
		IsBalanced:         r.IsBalanced,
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

// ── Floating Sub Ledger — کارت حساب تفصیل شناور ──────────────────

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

// ── Balance Sheet ────────────────────────────────────────────────

type BSItemDTO struct {
	AccountCode string       `json:"account_code"`
	AccountName string       `json:"account_name"`
	Level       int          `json:"level"`
	Balance     string       `json:"balance"`
	Children    []*BSItemDTO `json:"children"`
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
}

func ToBalanceSheetResponse(r *domain.BalanceSheetReport) *BalanceSheetResponse {
	return &BalanceSheetResponse{
		AsOfDate:          r.AsOfDate.Format("2006-01-02"),
		Assets:            convertBSItems(r.Assets),
		Liabilities:       convertBSItems(r.Liabilities),
		Equity:            convertBSItems(r.Equity),
		TotalAssets:       r.TotalAssets.String(),
		TotalLiabilities:  r.TotalLiabilities.String(),
		TotalEquity:       r.TotalEquity.String(),
		NetIncomeOfPeriod: r.NetIncomeOfPeriod.String(),
		IsBalanced:        r.IsBalanced,
	}
}

func convertBSItems(items []*domain.BalanceSheetItem) []*BSItemDTO {
	result := make([]*BSItemDTO, 0, len(items))
	for _, item := range items {
		result = append(result, &BSItemDTO{
			AccountCode: item.AccountCode, AccountName: item.AccountName,
			Level: item.Level, Balance: item.Balance.String(),
			Children: convertBSItems(item.Children),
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
