// Package commission — موتور محاسبه و مدیریت کمیسیون‌ها
package commission

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	repo    domain.Repository
	posting PostingIntegration // nil-safe
}

func New(repo domain.Repository) *UseCase {
	return &UseCase{repo: repo}
}

// SetPosting — تزریق posting integration (در container)
func (uc *UseCase) SetPosting(p PostingIntegration) {
	uc.posting = p
}

// ════════════════════════════════════════════════════════════════
// CALCULATION ENGINE
// ════════════════════════════════════════════════════════════════

// ResolveCommissionFor — قاعده‌ی کمیسیون مؤثر را برای یک agent در یک context resolve می‌کند.
//
// الگوریتم:
//
//	۱) یافتن همه قواعد فعال match-کننده (با FindMatchingRules)
//	۲) اولین (priority بالاترین، scope جزئی‌تر) قاعده انتخاب می‌شود
//	۳) اگر قاعده‌ای نباشد، defaults agent استفاده می‌شود
//
// خروجی: (type, rate, fixedAmount, base) قاعده‌ی نهایی
type ResolvedCommissionRule struct {
	Type        domain.CommissionType
	Rate        *decimal.Decimal
	FixedAmount *decimal.Decimal
	Base        domain.CommissionBase
	RuleID      *uuid.UUID // اگر از قاعده‌ای آمده، نه default
}

func (uc *UseCase) ResolveCommissionFor(
	ctx context.Context, tenantID uuid.UUID, agent *domain.SalesAgent,
	productID, categoryID *uuid.UUID, customerID uuid.UUID,
) (*ResolvedCommissionRule, error) {
	rules, err := uc.repo.FindMatchingRules(ctx, tenantID, agent.ID, productID, categoryID, customerID)
	if err != nil {
		return nil, err
	}
	// rules sorted by priority DESC, then specificity (product > category > customer > all)
	if len(rules) > 0 {
		r := rules[0]
		return &ResolvedCommissionRule{
			Type:        r.CommissionType,
			Rate:        r.Rate,
			FixedAmount: r.FixedAmount,
			Base:        r.Base,
			RuleID:      &r.ID,
		}, nil
	}
	// fallback به defaults agent
	if agent.DefaultCommissionType == "" {
		return nil, apperror.New("NO_DEFAULT",
			fmt.Sprintf("agent '%s' فاقد تنظیمات پیش‌فرض کمیسیون است", agent.FullName), 400)
	}
	return &ResolvedCommissionRule{
		Type:        agent.DefaultCommissionType,
		Rate:        agent.DefaultCommissionRate,
		FixedAmount: agent.DefaultFixedPerInvoice,
		Base:        agent.DefaultCommissionBase,
	}, nil
}

// CalculateCommissionAmount — مبلغ کمیسیون را محاسبه می‌کند
func CalculateCommissionAmount(
	rule *ResolvedCommissionRule, baseAmount, sharePercent decimal.Decimal,
) decimal.Decimal {
	if !baseAmount.IsPositive() {
		return decimal.Zero
	}
	// share factor
	share := sharePercent
	if !share.IsPositive() {
		share = decimal.NewFromInt(100)
	}
	shareFactor := share.Div(decimal.NewFromInt(100))

	var amt decimal.Decimal
	switch rule.Type {
	case domain.CommissionPercentage:
		if rule.Rate != nil {
			amt = baseAmount.Mul(*rule.Rate).Div(decimal.NewFromInt(100))
		}
	case domain.CommissionFixed:
		if rule.FixedAmount != nil {
			amt = *rule.FixedAmount
		}
	case domain.CommissionMixed:
		// fixed + percentage
		if rule.FixedAmount != nil {
			amt = amt.Add(*rule.FixedAmount)
		}
		if rule.Rate != nil {
			amt = amt.Add(baseAmount.Mul(*rule.Rate).Div(decimal.NewFromInt(100)))
		}
	}
	return amt.Mul(shareFactor)
}

// ════════════════════════════════════════════════════════════════
// CREATE commissions for a sales document
// ════════════════════════════════════════════════════════════════

// CreateForDocument — کمیسیون‌های یک فاکتور را محاسبه و ذخیره می‌کند
// (می‌تواند چند رکورد commission per (agent × document) باشد در صورت split)
//
// Phase 3.2:
//   - برای هر share، rule resolve می‌شود تا base آن مشخص شود
//   - بسته به rule.Base، baseAmount از Gross/Net/Total گرفته می‌شود
//   - اگر rule.Base != collected: status فوراً approved می‌شود (پایه مستقل از وصول است)
//   - اگر rule.Base == collected: status pending می‌ماند تا hook payment آن را approve کند
//
// اگر shares خالی باشد، هیچ کمیسیونی ساخته نمی‌شود.
func (uc *UseCase) CreateForDocument(
	ctx context.Context, in *domain.CreateCommissionsForDocInput,
) ([]*domain.Commission, error) {
	if len(in.Shares) == 0 {
		return nil, nil
	}

	// اعتبار: مجموع share ها باید 100 باشد (با اجازه برای کسر گرد)
	total := decimal.Zero
	for _, s := range in.Shares {
		total = total.Add(s.SharePercent)
	}
	if total.Sub(decimal.NewFromInt(100)).Abs().GreaterThan(decimal.NewFromFloat(0.01)) {
		return nil, apperror.New("INVALID_SHARES",
			fmt.Sprintf("مجموع share باید 100 باشد، اکنون %s است", total.String()), 400)
	}

	// Legacy: اگر فقط BaseAmount داده شده، هر سه را پر می‌کنیم
	grossAmt := in.GrossAmount
	netAmt := in.NetAmount
	if grossAmt.IsZero() && netAmt.IsZero() && in.BaseAmount.IsPositive() {
		grossAmt = in.BaseAmount
		netAmt = in.BaseAmount
	}

	created := []*domain.Commission{}
	for _, share := range in.Shares {
		agent, err := uc.repo.GetAgent(ctx, in.TenantID, share.AgentID)
		if err != nil {
			return nil, err
		}
		if agent.Status != domain.AgentActive {
			continue // skip inactive agents
		}

		var primaryProductID *uuid.UUID
		var primaryCategoryID *uuid.UUID
		if len(in.ProductIDs) > 0 {
			primaryProductID = &in.ProductIDs[0]
		}
		if len(in.CategoryIDs) > 0 {
			primaryCategoryID = &in.CategoryIDs[0]
		}
		rule, err := uc.ResolveCommissionFor(ctx, in.TenantID, agent,
			primaryProductID, primaryCategoryID, in.CustomerID)
		if err != nil {
			return nil, err
		}

		// Phase 3.2: انتخاب baseAmount بر حسب rule.Base
		var baseAmount decimal.Decimal
		switch rule.Base {
		case domain.BaseGross:
			baseAmount = grossAmt
		case domain.BaseNet:
			baseAmount = netAmt
		case domain.BaseCollected:
			// در زمان Confirm پایه net است؛ ولی approve منوط به وصول کامل است
			baseAmount = netAmt
		default:
			baseAmount = netAmt
		}

		amount := CalculateCommissionAmount(rule, baseAmount, share.SharePercent)

		// Phase 3.2: status اولیه بر اساس base
		initialStatus := domain.CommissionPending
		if rule.Base != domain.BaseCollected {
			// gross/net: همان لحظه approved
			initialStatus = domain.CommissionApproved
		}

		c := &domain.Commission{
			TenantID:          in.TenantID,
			AgentID:           agent.ID,
			SalesDocumentID:   in.SalesDocumentID,
			AgentTypeSnapshot: string(agent.AgentType),
			AgentCodeSnapshot: agent.Code,
			AgentNameSnapshot: agent.FullName,
			BaseAmount:        baseAmount,
			SharePercent:      share.SharePercent,
			CommissionType:    rule.Type,
			Rate:              rule.Rate,
			FixedAmount:       rule.FixedAmount,
			Base:              rule.Base,
			CalculatedAmount:  amount,
			Status:            initialStatus,
		}
		saved, err := uc.repo.CreateCommission(ctx, c)
		if err != nil {
			return nil, err
		}

		// اگر فوراً approved شد: ساخت journal entry (اگر posting موجود است)
		if initialStatus == domain.CommissionApproved && uc.posting != nil && amount.IsPositive() {
			desc := fmt.Sprintf("کمیسیون %s — تأیید خودکار (پایه %s)",
				agent.FullName, rule.Base)
			// userID: در این مسیر userID نداریم؛ از created_by فاکتور می‌گذریم
			// (ساده‌سازی: zero UUID به‌عنوان system action)
			_, _ = uc.posting.PostCommissionApproval(
				ctx, in.TenantID, saved.ID, agent.ID, in.SalesDocumentID, uuid.Nil,
				amount, desc,
			)
		}

		created = append(created, saved)
	}
	return created, nil
}

// ════════════════════════════════════════════════════════════════
// LIFECYCLE
// ════════════════════════════════════════════════════════════════

// Get
func (uc *UseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Commission, error) {
	return uc.repo.GetCommission(ctx, tenantID, id)
}

// Approve — کمیسیون pending را به approved تغییر می‌دهد (پول وصول شده)
// در صورت موجود بودن posting، یک journal entry هم می‌سازد:
//
//	Dr هزینه کمیسیون / Cr کمیسیون قابل پرداخت
func (uc *UseCase) Approve(ctx context.Context, tenantID, id, userID uuid.UUID) error {
	c, err := uc.repo.GetCommission(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.Status != domain.CommissionPending {
		return apperror.New("INVALID_STATUS", "فقط کمیسیون pending قابل تأیید است", 400)
	}
	if err := uc.repo.UpdateCommissionStatus(ctx, tenantID, id, domain.CommissionApproved, userID, nil); err != nil {
		return err
	}

	// Posting (Phase 3.1): سند حسابداری approve
	if uc.posting != nil && c.CalculatedAmount.IsPositive() {
		desc := fmt.Sprintf("کمیسیون %s — تأیید", c.AgentNameSnapshot)
		_, err := uc.posting.PostCommissionApproval(
			ctx, tenantID, c.ID, c.AgentID, c.SalesDocumentID, userID,
			c.CalculatedAmount, desc,
		)
		// non-fatal: status تغییر کرده، حتی اگر journal fail شود
		_ = err
	}
	return nil
}

// MarkPaidWithCashAccount — پرداخت کمیسیون با ساخت journal entry
// (اگر posting و cashAccountID داده شود)
func (uc *UseCase) MarkPaidWithCashAccount(
	ctx context.Context, tenantID, id, userID uuid.UUID, cashAccountID *uuid.UUID,
) error {
	c, err := uc.repo.GetCommission(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.Status != domain.CommissionApproved {
		return apperror.New("NOT_APPROVED", "فقط کمیسیون تأیید‌شده قابل پرداخت است", 400)
	}

	var paymentJournalID *uuid.UUID
	// Posting (Phase 3.1): سند حسابداری پرداخت
	if uc.posting != nil && c.CalculatedAmount.IsPositive() && cashAccountID != nil {
		desc := fmt.Sprintf("کمیسیون %s — پرداخت", c.AgentNameSnapshot)
		jID, err := uc.posting.PostCommissionPayment(
			ctx, tenantID, c.ID, c.AgentID, userID,
			c.CalculatedAmount, *cashAccountID, desc,
		)
		if err == nil {
			paymentJournalID = jID
		}
	}

	return uc.repo.UpdateCommissionStatus(ctx, tenantID, id, domain.CommissionPaid, userID, paymentJournalID)
}

// MarkPaid — backward-compat: بدون ساخت journal، فقط status را به paid تغییر می‌دهد
func (uc *UseCase) MarkPaid(
	ctx context.Context, tenantID, id, userID uuid.UUID, paymentJournalID *uuid.UUID,
) error {
	c, err := uc.repo.GetCommission(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.Status != domain.CommissionApproved {
		return apperror.New("NOT_APPROVED", "فقط کمیسیون تأیید‌شده قابل پرداخت است", 400)
	}
	return uc.repo.UpdateCommissionStatus(ctx, tenantID, id, domain.CommissionPaid, userID, paymentJournalID)
}

// Cancel — کمیسیون را لغو می‌کند (می‌توان از هر وضعیت غیر paid استفاده کرد)
func (uc *UseCase) Cancel(ctx context.Context, tenantID, id, userID uuid.UUID) error {
	c, err := uc.repo.GetCommission(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.Status == domain.CommissionPaid {
		return apperror.New("ALREADY_PAID", "کمیسیون پرداخت‌شده را نمی‌توان لغو کرد", 400)
	}
	return uc.repo.UpdateCommissionStatus(ctx, tenantID, id, domain.CommissionCancelled, userID, nil)
}

// List
func (uc *UseCase) List(
	ctx context.Context, tenantID uuid.UUID, filters domain.CommissionFilters,
) ([]*domain.Commission, error) {
	return uc.repo.ListCommissions(ctx, tenantID, filters)
}

// ListByDoc
func (uc *UseCase) ListByDoc(
	ctx context.Context, tenantID, docID uuid.UUID,
) ([]*domain.Commission, error) {
	return uc.repo.ListCommissionsByDoc(ctx, tenantID, docID)
}

// CancelByDoc — کمیسیون‌های یک سند را cancel می‌کند (در صورت void)
func (uc *UseCase) CancelByDoc(ctx context.Context, tenantID, docID uuid.UUID) error {
	return uc.repo.DeleteCommissionsByDoc(ctx, tenantID, docID)
}

// OnPaymentReceived — هنگام دریافت پول، کمیسیون‌های pending مرتبط با
// فاکتور را به approved منتقل می‌کند.
//
// Phase 3.2: فقط برای base=collected و فقط اگر فاکتور fully paid شده.
// gross/net در زمان Confirm فاکتور خود به‌خود approved شده‌اند.
func (uc *UseCase) OnPaymentReceived(
	ctx context.Context, tenantID, salesDocID, userID uuid.UUID,
	paidAmount, totalAmount decimal.Decimal,
) error {
	// فقط اگر فاکتور fully paid شده
	if paidAmount.LessThan(totalAmount) {
		return nil
	}
	// فقط pending هایی که base=collected هستند
	list, err := uc.repo.ListPendingCollectedByDoc(ctx, tenantID, salesDocID)
	if err != nil {
		return err
	}
	for _, c := range list {
		if err := uc.repo.UpdateCommissionStatus(
			ctx, tenantID, c.ID, domain.CommissionApproved, userID, nil,
		); err != nil {
			// non-fatal — log و ادامه
			continue
		}
		// ساخت journal entry approve (اگر posting موجود)
		if uc.posting != nil && c.CalculatedAmount.IsPositive() {
			desc := fmt.Sprintf("کمیسیون %s — تأیید پس از وصول کامل", c.AgentNameSnapshot)
			_, _ = uc.posting.PostCommissionApproval(
				ctx, tenantID, c.ID, c.AgentID, c.SalesDocumentID, userID,
				c.CalculatedAmount, desc,
			)
		}
	}
	return nil
}
