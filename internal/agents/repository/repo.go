package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/agents/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) domain.Repository {
	return &repo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Sales Agents
// ════════════════════════════════════════════════════════════════

const agentCols = `
	a.id, a.tenant_id, a.user_id, a.code, a.full_name,
	COALESCE(a.national_code, ''), COALESCE(a.phone, ''), COALESCE(a.email, ''), COALESCE(a.address, ''),
	a.agent_type,
	COALESCE(a.territory, ''), a.can_issue_invoices, a.visit_allowance_per_day,
	COALESCE(a.default_commission_type, ''), a.default_commission_rate,
	a.default_fixed_per_invoice, COALESCE(a.default_commission_base, 'net'),
	a.marketer_validity_months,
	a.status, a.hire_date, COALESCE(a.notes, ''),
	a.created_at, a.created_by, a.updated_at
`

func scanAgent(row pgx.Row) (*domain.SalesAgent, error) {
	a := &domain.SalesAgent{}
	var (
		agentType string
		ctype     string
		cbase     string
		status    string
	)
	err := row.Scan(
		&a.ID, &a.TenantID, &a.UserID, &a.Code, &a.FullName,
		&a.NationalCode, &a.Phone, &a.Email, &a.Address,
		&agentType,
		&a.Territory, &a.CanIssueInvoices, &a.VisitAllowancePerDay,
		&ctype, &a.DefaultCommissionRate,
		&a.DefaultFixedPerInvoice, &cbase,
		&a.MarketerValidityMonths,
		&status, &a.HireDate, &a.Notes,
		&a.CreatedAt, &a.CreatedBy, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	a.AgentType = domain.AgentType(agentType)
	a.DefaultCommissionType = domain.CommissionType(ctype)
	a.DefaultCommissionBase = domain.CommissionBase(cbase)
	a.Status = domain.AgentStatus(status)
	return a, nil
}

func (r *repo) CreateAgent(ctx context.Context, in *domain.CreateAgentInput) (*domain.SalesAgent, error) {
	status := in.Status
	if status == "" {
		status = domain.AgentActive
	}
	cbase := in.DefaultCommissionBase
	if cbase == "" {
		cbase = domain.BaseNet
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO sales_agents
		  (tenant_id, user_id, code, full_name,
		   national_code, phone, email, address,
		   agent_type,
		   territory, can_issue_invoices, visit_allowance_per_day,
		   default_commission_type, default_commission_rate,
		   default_fixed_per_invoice, default_commission_base,
		   marketer_validity_months,
		   status, hire_date, notes, created_by)
		VALUES ($1, $2, $3, $4,
		        NULLIF($5,''), NULLIF($6,''), NULLIF($7,''), NULLIF($8,''),
		        $9,
		        NULLIF($10,''), $11, $12,
		        NULLIF($13,''), $14, $15, $16,
		        $17, $18, $19, NULLIF($20,''), $21)
		RETURNING `+agentCols,
		in.TenantID, in.UserID, in.Code, in.FullName,
		in.NationalCode, in.Phone, in.Email, in.Address,
		string(in.AgentType),
		in.Territory, in.CanIssueInvoices, in.VisitAllowancePerDay,
		string(in.DefaultCommissionType), in.DefaultCommissionRate,
		in.DefaultFixedPerInvoice, string(cbase),
		in.MarketerValidityMonths,
		string(status), in.HireDate, in.Notes, in.CreatedBy,
	)
	a, err := scanAgent(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_AGENT",
				"agent با این کد قبلاً ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *repo) GetAgent(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesAgent, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+agentCols+` FROM sales_agents a WHERE a.id=$1 AND a.tenant_id=$2`,
		id, tenantID)
	a, err := scanAgent(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("AGENT_NOT_FOUND", "agent یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *repo) UpdateAgent(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAgentInput) (*domain.SalesAgent, error) {
	cbase := in.DefaultCommissionBase
	if cbase == "" {
		cbase = domain.BaseNet
	}
	_, err := r.db.Exec(ctx, `
		UPDATE sales_agents SET
			user_id=$1, full_name=$2,
			national_code=NULLIF($3,''), phone=NULLIF($4,''),
			email=NULLIF($5,''), address=NULLIF($6,''),
			territory=NULLIF($7,''), can_issue_invoices=$8,
			visit_allowance_per_day=$9,
			default_commission_type=NULLIF($10,''),
			default_commission_rate=$11,
			default_fixed_per_invoice=$12,
			default_commission_base=$13,
			marketer_validity_months=$14,
			status=$15, hire_date=$16, notes=NULLIF($17,''),
			updated_at=NOW()
		WHERE id=$18 AND tenant_id=$19`,
		in.UserID, in.FullName,
		in.NationalCode, in.Phone, in.Email, in.Address,
		in.Territory, in.CanIssueInvoices,
		in.VisitAllowancePerDay,
		string(in.DefaultCommissionType), in.DefaultCommissionRate,
		in.DefaultFixedPerInvoice, string(cbase),
		in.MarketerValidityMonths,
		string(in.Status), in.HireDate, in.Notes,
		id, tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetAgent(ctx, tenantID, id)
}

func (r *repo) DeleteAgent(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: آیا کمیسیون ثبت‌شده دارد؟
	var n int
	_ = r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM commissions WHERE tenant_id=$1 AND agent_id=$2`,
		tenantID, id,
	).Scan(&n)
	if n > 0 {
		return apperror.New("AGENT_HAS_COMMISSIONS",
			fmt.Sprintf("این agent دارای %d رکورد کمیسیون است و قابل حذف نیست. می‌توانید آن را غیرفعال کنید", n),
			409)
	}
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM sales_agents WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("AGENT_NOT_FOUND", "agent یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListAgents(ctx context.Context, tenantID uuid.UUID, filters domain.AgentFilters) ([]*domain.SalesAgent, error) {
	args := []any{tenantID}
	where := []string{"a.tenant_id=$1"}
	i := 2
	if filters.AgentType != nil {
		where = append(where, fmt.Sprintf("a.agent_type=$%d", i))
		args = append(args, string(*filters.AgentType))
		i++
	}
	if filters.OnlyActive {
		where = append(where, "a.status='active'")
	}
	if filters.Search != "" {
		where = append(where, fmt.Sprintf("(a.code ILIKE $%d OR a.full_name ILIKE $%d OR a.phone ILIKE $%d)", i, i, i))
		args = append(args, "%"+filters.Search+"%")
		i++
	}
	q := `SELECT ` + agentCols + `
		FROM sales_agents a
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY a.status DESC, a.full_name`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.SalesAgent{}
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Commission Rules
// ════════════════════════════════════════════════════════════════

const ruleCols = `
	id, tenant_id, agent_id, scope, scope_id,
	commission_type, rate, fixed_amount, base, priority, is_active,
	COALESCE(notes, ''), created_at
`

func scanRule(row pgx.Row) (*domain.CommissionRule, error) {
	r := &domain.CommissionRule{}
	var scope, ctype, cbase string
	err := row.Scan(
		&r.ID, &r.TenantID, &r.AgentID, &scope, &r.ScopeID,
		&ctype, &r.Rate, &r.FixedAmount, &cbase, &r.Priority, &r.IsActive,
		&r.Notes, &r.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	r.Scope = domain.RuleScope(scope)
	r.CommissionType = domain.CommissionType(ctype)
	r.Base = domain.CommissionBase(cbase)
	return r, nil
}

func (r *repo) UpsertRule(ctx context.Context, in *domain.UpsertRuleInput) (*domain.CommissionRule, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO commission_rules
		  (tenant_id, agent_id, scope, scope_id, commission_type, rate, fixed_amount, base, priority, is_active, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11,''))
		ON CONFLICT (tenant_id, agent_id, scope, scope_id)
		DO UPDATE SET
		    commission_type = EXCLUDED.commission_type,
		    rate = EXCLUDED.rate,
		    fixed_amount = EXCLUDED.fixed_amount,
		    base = EXCLUDED.base,
		    priority = EXCLUDED.priority,
		    is_active = EXCLUDED.is_active,
		    notes = EXCLUDED.notes
		RETURNING `+ruleCols,
		in.TenantID, in.AgentID, string(in.Scope), in.ScopeID,
		string(in.CommissionType), in.Rate, in.FixedAmount, string(in.Base),
		in.Priority, in.IsActive, in.Notes,
	)
	rule, err := scanRule(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return rule, nil
}

func (r *repo) DeleteRule(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM commission_rules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("RULE_NOT_FOUND", "قاعده کمیسیون یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListRulesByAgent(ctx context.Context, tenantID, agentID uuid.UUID) ([]*domain.CommissionRule, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+ruleCols+`
		 FROM commission_rules
		 WHERE tenant_id=$1 AND agent_id=$2
		 ORDER BY priority DESC, scope`,
		tenantID, agentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.CommissionRule{}
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, rule)
	}
	return result, nil
}

func (r *repo) FindMatchingRules(
	ctx context.Context, tenantID, agentID uuid.UUID,
	productID, categoryID *uuid.UUID, customerID uuid.UUID,
) ([]*domain.CommissionRule, error) {
	// قواعد فعال این agent که scope آنها match می‌کند
	// ترتیب: priority بزرگ‌تر اول
	rows, err := r.db.Query(ctx, `
		SELECT `+ruleCols+`
		FROM commission_rules
		WHERE tenant_id=$1 AND agent_id=$2 AND is_active=TRUE
		  AND (
		    scope = 'all'
		    OR (scope = 'product'  AND scope_id = $3)
		    OR (scope = 'category' AND scope_id = $4)
		    OR (scope = 'customer' AND scope_id = $5)
		  )
		ORDER BY priority DESC,
		         CASE scope
		             WHEN 'product'  THEN 1
		             WHEN 'category' THEN 2
		             WHEN 'customer' THEN 3
		             ELSE 4
		         END`,
		tenantID, agentID, productID, categoryID, customerID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.CommissionRule{}
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, rule)
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════
// Commissions
// ════════════════════════════════════════════════════════════════

const commCols = `
	id, tenant_id, agent_id, sales_document_id,
	agent_type_snapshot, COALESCE(agent_code_snapshot,''), COALESCE(agent_name_snapshot,''),
	base_amount, share_percent, commission_type, rate, fixed_amount, COALESCE(base, 'net'), calculated_amount,
	status, approved_at, approved_by, paid_at, paid_by, payment_journal_id,
	COALESCE(notes, ''),
	created_at, updated_at
`

func scanCommission(row pgx.Row) (*domain.Commission, error) {
	c := &domain.Commission{}
	var ctype, cbase, status string
	err := row.Scan(
		&c.ID, &c.TenantID, &c.AgentID, &c.SalesDocumentID,
		&c.AgentTypeSnapshot, &c.AgentCodeSnapshot, &c.AgentNameSnapshot,
		&c.BaseAmount, &c.SharePercent, &ctype, &c.Rate, &c.FixedAmount, &cbase, &c.CalculatedAmount,
		&status, &c.ApprovedAt, &c.ApprovedBy, &c.PaidAt, &c.PaidBy, &c.PaymentJournalID,
		&c.Notes,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	c.CommissionType = domain.CommissionType(ctype)
	c.Base = domain.CommissionBase(cbase)
	c.Status = domain.CommissionStatus(status)
	return c, nil
}

func (r *repo) CreateCommission(ctx context.Context, c *domain.Commission) (*domain.Commission, error) {
	base := c.Base
	if base == "" {
		base = domain.BaseNet
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO commissions
		  (tenant_id, agent_id, sales_document_id,
		   agent_type_snapshot, agent_code_snapshot, agent_name_snapshot,
		   base_amount, share_percent, commission_type, rate, fixed_amount, base, calculated_amount,
		   status, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NULLIF($15,''))
		RETURNING `+commCols,
		c.TenantID, c.AgentID, c.SalesDocumentID,
		c.AgentTypeSnapshot, c.AgentCodeSnapshot, c.AgentNameSnapshot,
		c.BaseAmount, c.SharePercent, string(c.CommissionType), c.Rate, c.FixedAmount, string(base), c.CalculatedAmount,
		string(c.Status), c.Notes,
	)
	created, err := scanCommission(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return created, nil
}

func (r *repo) GetCommission(ctx context.Context, tenantID, id uuid.UUID) (*domain.Commission, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+commCols+` FROM commissions WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	c, err := scanCommission(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("COMMISSION_NOT_FOUND", "کمیسیون یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *repo) UpdateCommissionStatus(
	ctx context.Context, tenantID, id uuid.UUID,
	status domain.CommissionStatus, byUser uuid.UUID, paymentJournalID *uuid.UUID,
) error {
	var query string
	var args []any
	switch status {
	case domain.CommissionApproved:
		query = `UPDATE commissions SET status=$1, approved_at=NOW(), approved_by=$2, updated_at=NOW()
		         WHERE id=$3 AND tenant_id=$4`
		args = []any{string(status), byUser, id, tenantID}
	case domain.CommissionPaid:
		query = `UPDATE commissions SET status=$1, paid_at=NOW(), paid_by=$2, payment_journal_id=$3, updated_at=NOW()
		         WHERE id=$4 AND tenant_id=$5`
		args = []any{string(status), byUser, paymentJournalID, id, tenantID}
	case domain.CommissionCancelled:
		query = `UPDATE commissions SET status=$1, updated_at=NOW()
		         WHERE id=$2 AND tenant_id=$3`
		args = []any{string(status), id, tenantID}
	default:
		return apperror.New("INVALID_STATUS", "وضعیت نامعتبر", 400)
	}
	cmd, err := r.db.Exec(ctx, query, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("COMMISSION_NOT_FOUND", "کمیسیون یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListCommissions(
	ctx context.Context, tenantID uuid.UUID, filters domain.CommissionFilters,
) ([]*domain.Commission, error) {
	args := []any{tenantID}
	where := []string{"c.tenant_id=$1"}
	i := 2
	if filters.AgentID != nil {
		where = append(where, fmt.Sprintf("c.agent_id=$%d", i))
		args = append(args, *filters.AgentID)
		i++
	}
	if filters.Status != nil {
		where = append(where, fmt.Sprintf("c.status=$%d", i))
		args = append(args, string(*filters.Status))
		i++
	}
	if filters.Base != nil {
		where = append(where, fmt.Sprintf("c.base=$%d", i))
		args = append(args, string(*filters.Base))
		i++
	}
	if filters.FromDate != nil {
		where = append(where, fmt.Sprintf("c.created_at >= $%d", i))
		args = append(args, *filters.FromDate)
		i++
	}
	if filters.ToDate != nil {
		where = append(where, fmt.Sprintf("c.created_at <= $%d", i))
		args = append(args, *filters.ToDate)
		i++
	}
	q := `SELECT ` + commCols + ` FROM commissions c
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY c.created_at DESC LIMIT 500`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Commission{}
	for rows.Next() {
		c, err := scanCommission(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *repo) ListCommissionsByDoc(ctx context.Context, tenantID, docID uuid.UUID) ([]*domain.Commission, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+commCols+` FROM commissions
		 WHERE tenant_id=$1 AND sales_document_id=$2 ORDER BY created_at`,
		tenantID, docID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Commission{}
	for rows.Next() {
		c, err := scanCommission(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

// Phase 3.2: ListPendingCollectedByDoc — فقط pending هایی که base=collected دارند
// برای auto-approve روی payment استفاده می‌شود
func (r *repo) ListPendingCollectedByDoc(
	ctx context.Context, tenantID, docID uuid.UUID,
) ([]*domain.Commission, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+commCols+` FROM commissions
		 WHERE tenant_id=$1 AND sales_document_id=$2
		   AND status='pending' AND base='collected'
		 ORDER BY created_at`,
		tenantID, docID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.Commission{}
	for rows.Next() {
		c, err := scanCommission(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *repo) DeleteCommissionsByDoc(ctx context.Context, tenantID, docID uuid.UUID) error {
	// فقط پیش‌نویس/تأیید/معلق را پاک کن. paid را نگه‌می‌داریم.
	_, err := r.db.Exec(ctx,
		`DELETE FROM commissions
		 WHERE tenant_id=$1 AND sales_document_id=$2 AND status IN ('pending', 'approved', 'cancelled')`,
		tenantID, docID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Attributions
// ════════════════════════════════════════════════════════════════

const attribCols = `
	att.id, att.tenant_id, att.marketer_agent_id, att.customer_id,
	att.attributed_at, att.valid_until,
	att.status, COALESCE(att.notes, ''),
	att.created_at, att.created_by,
	COALESCE(a.full_name, ''), COALESCE(c.name, '')
`

func scanAttribution(row pgx.Row) (*domain.MarketerAttribution, error) {
	a := &domain.MarketerAttribution{}
	var status string
	err := row.Scan(
		&a.ID, &a.TenantID, &a.MarketerAgentID, &a.CustomerID,
		&a.AttributedAt, &a.ValidUntil,
		&status, &a.Notes,
		&a.CreatedAt, &a.CreatedBy,
		&a.MarketerName, &a.CustomerName,
	)
	if err != nil {
		return nil, err
	}
	a.Status = domain.AttributionStatus(status)
	return a, nil
}

func (r *repo) CreateAttribution(ctx context.Context, in *domain.CreateAttributionInput) (*domain.MarketerAttribution, error) {
	// محاسبه valid_until از روی agent.marketer_validity_months
	var months *int
	_ = r.db.QueryRow(ctx,
		`SELECT marketer_validity_months FROM sales_agents WHERE id=$1`,
		in.MarketerAgentID,
	).Scan(&months)
	validUntil := in.AttributedAt
	if months != nil && *months > 0 {
		validUntil = in.AttributedAt.AddDate(0, *months, 0)
	} else {
		validUntil = in.AttributedAt.AddDate(99, 0, 0) // عملاً نامحدود
	}

	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO marketer_attributions
			  (tenant_id, marketer_agent_id, customer_id, attributed_at, valid_until, notes, created_by)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6,''), $7)
			RETURNING *
		)
		SELECT `+attribCols+`
		FROM ins att
		LEFT JOIN sales_agents a ON a.id = att.marketer_agent_id
		LEFT JOIN floating_subs c ON c.id = att.customer_id`,
		in.TenantID, in.MarketerAgentID, in.CustomerID,
		in.AttributedAt, validUntil, in.Notes, in.CreatedBy,
	)
	a, err := scanAttribution(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("DUPLICATE_ATTRIBUTION",
				"این مشتری قبلاً به همین بازاریاب نسبت داده شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *repo) GetAttribution(ctx context.Context, tenantID, id uuid.UUID) (*domain.MarketerAttribution, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+attribCols+`
		 FROM marketer_attributions att
		 LEFT JOIN sales_agents a ON a.id = att.marketer_agent_id
		 LEFT JOIN floating_subs c ON c.id = att.customer_id
		 WHERE att.id=$1 AND att.tenant_id=$2`,
		id, tenantID)
	a, err := scanAttribution(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ATTRIBUTION_NOT_FOUND", "ارجاع یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (r *repo) RevokeAttribution(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`UPDATE marketer_attributions SET status='revoked' WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ATTRIBUTION_NOT_FOUND", "ارجاع یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListAttributions(
	ctx context.Context, tenantID uuid.UUID, marketerID, customerID *uuid.UUID,
) ([]*domain.MarketerAttribution, error) {
	args := []any{tenantID}
	where := []string{"att.tenant_id=$1"}
	i := 2
	if marketerID != nil {
		where = append(where, fmt.Sprintf("att.marketer_agent_id=$%d", i))
		args = append(args, *marketerID)
		i++
	}
	if customerID != nil {
		where = append(where, fmt.Sprintf("att.customer_id=$%d", i))
		args = append(args, *customerID)
		i++
	}
	q := `SELECT ` + attribCols + `
		FROM marketer_attributions att
		LEFT JOIN sales_agents a ON a.id = att.marketer_agent_id
		LEFT JOIN floating_subs c ON c.id = att.customer_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY att.attributed_at DESC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.MarketerAttribution{}
	for rows.Next() {
		a, err := scanAttribution(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, a)
	}
	return result, nil
}

func (r *repo) FindActiveAttribution(
	ctx context.Context, tenantID, customerID uuid.UUID, atDate time.Time,
) (*domain.MarketerAttribution, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+attribCols+`
		 FROM marketer_attributions att
		 LEFT JOIN sales_agents a ON a.id = att.marketer_agent_id
		 LEFT JOIN floating_subs c ON c.id = att.customer_id
		 WHERE att.tenant_id=$1 AND att.customer_id=$2
		   AND att.status='active'
		   AND att.attributed_at <= $3 AND att.valid_until >= $3
		 ORDER BY att.attributed_at DESC LIMIT 1`,
		tenantID, customerID, atDate)
	a, err := scanAttribution(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

// ════════════════════════════════════════════════════════════════
// Visit Logs
// ════════════════════════════════════════════════════════════════

const visitCols = `
	v.id, v.tenant_id, v.agent_id, v.customer_id,
	v.visit_date, v.visit_time, v.duration_minutes,
	v.outcome, v.related_sales_doc_id,
	COALESCE(v.notes, ''), COALESCE(v.location_address, ''),
	v.created_at, v.created_by,
	v.latitude, v.longitude, v.accuracy_meters, v.location_recorded_at,
	COALESCE(a.full_name, ''), COALESCE(c.name, '')
`

func scanVisit(row pgx.Row) (*domain.VisitLog, error) {
	v := &domain.VisitLog{}
	var outcome string
	err := row.Scan(
		&v.ID, &v.TenantID, &v.AgentID, &v.CustomerID,
		&v.VisitDate, &v.VisitTime, &v.DurationMinutes,
		&outcome, &v.RelatedSalesDocID,
		&v.Notes, &v.LocationAddress,
		&v.CreatedAt, &v.CreatedBy,
		&v.Latitude, &v.Longitude, &v.AccuracyMeters, &v.LocationRecordedAt,
		&v.AgentName, &v.CustomerName,
	)
	if err != nil {
		return nil, err
	}
	v.Outcome = domain.VisitOutcome(outcome)
	return v, nil
}

func (r *repo) CreateVisit(ctx context.Context, in *domain.CreateVisitInput) (*domain.VisitLog, error) {
	row := r.db.QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO visit_logs
			  (tenant_id, agent_id, customer_id, visit_date, visit_time, duration_minutes,
			   outcome, related_sales_doc_id, notes, location_address, created_by,
			   latitude, longitude, accuracy_meters, location_recorded_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9,''), NULLIF($10,''), $11,
			        $12, $13, $14, $15)
			RETURNING *
		)
		SELECT `+visitCols+`
		FROM ins v
		LEFT JOIN sales_agents a ON a.id = v.agent_id
		LEFT JOIN floating_subs c ON c.id = v.customer_id`,
		in.TenantID, in.AgentID, in.CustomerID,
		in.VisitDate, in.VisitTime, in.DurationMinutes,
		string(in.Outcome), in.RelatedSalesDocID, in.Notes, in.LocationAddress, in.CreatedBy,
		in.Latitude, in.Longitude, in.AccuracyMeters, in.LocationRecordedAt,
	)
	v, err := scanVisit(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return v, nil
}

func (r *repo) GetVisit(ctx context.Context, tenantID, id uuid.UUID) (*domain.VisitLog, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+visitCols+`
		 FROM visit_logs v
		 LEFT JOIN sales_agents a ON a.id = v.agent_id
		 LEFT JOIN floating_subs c ON c.id = v.customer_id
		 WHERE v.id=$1 AND v.tenant_id=$2`,
		id, tenantID)
	v, err := scanVisit(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("VISIT_NOT_FOUND", "ویزیت یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return v, nil
}

func (r *repo) DeleteVisit(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM visit_logs WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("VISIT_NOT_FOUND", "ویزیت یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListVisits(ctx context.Context, tenantID uuid.UUID, filters domain.VisitFilters) ([]*domain.VisitLog, error) {
	args := []any{tenantID}
	where := []string{"v.tenant_id=$1"}
	i := 2
	if filters.AgentID != nil {
		where = append(where, fmt.Sprintf("v.agent_id=$%d", i))
		args = append(args, *filters.AgentID)
		i++
	}
	if filters.CustomerID != nil {
		where = append(where, fmt.Sprintf("v.customer_id=$%d", i))
		args = append(args, *filters.CustomerID)
		i++
	}
	if filters.Outcome != nil {
		where = append(where, fmt.Sprintf("v.outcome=$%d", i))
		args = append(args, string(*filters.Outcome))
		i++
	}
	if filters.FromDate != nil {
		where = append(where, fmt.Sprintf("v.visit_date >= $%d", i))
		args = append(args, *filters.FromDate)
		i++
	}
	if filters.ToDate != nil {
		where = append(where, fmt.Sprintf("v.visit_date <= $%d", i))
		args = append(args, *filters.ToDate)
		i++
	}
	limit := 500
	if filters.Limit > 0 && filters.Limit <= 500 {
		limit = filters.Limit
	}
	q := `SELECT ` + visitCols + `
		FROM visit_logs v
		LEFT JOIN sales_agents a ON a.id = v.agent_id
		LEFT JOIN floating_subs c ON c.id = v.customer_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY v.visit_date DESC, v.visit_time DESC NULLS LAST
		LIMIT ` + fmt.Sprintf("%d", limit)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.VisitLog{}
	for rows.Next() {
		v, err := scanVisit(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, v)
	}
	return result, nil
}

func (r *repo) CountVisitsByDateRange(
	ctx context.Context, tenantID, agentID uuid.UUID, from, to time.Time,
) (int, int, error) {
	var total, withOrder int
	err := r.db.QueryRow(ctx, `
		SELECT
		    COUNT(*),
		    COUNT(*) FILTER (WHERE outcome = 'order_placed')
		FROM visit_logs
		WHERE tenant_id=$1 AND agent_id=$2 AND visit_date BETWEEN $3 AND $4`,
		tenantID, agentID, from, to,
	).Scan(&total, &withOrder)
	if err != nil {
		return 0, 0, apperror.ErrInternal.Wrap(err)
	}
	return total, withOrder, nil
}

// avoid unused
var _ = decimal.Zero
