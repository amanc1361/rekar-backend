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

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

type TicketRepo struct{ db *pgxpool.Pool }

func NewTicketRepo(db *pgxpool.Pool) *TicketRepo { return &TicketRepo{db: db} }

// ستون‌های تیکت به‌علاوه‌ی نام‌های joinشده. ترتیب باید دقیقاً با scanTicket یکی باشد.
const ticketColumns = `
	t.id, t.tenant_id, t.ticket_number, t.scope, t.ticket_type, t.subject,
	t.status, t.priority, t.category_id, t.department_id,
	t.requester_id, t.assignee_id, t.recipient_id, t.platform_admin_id,
	t.related_type, t.related_id, t.related_label,
	t.sla_policy_id, t.first_response_due, t.resolution_due,
	t.first_response_at, t.resolved_at, t.closed_at, t.last_activity_at, t.reopened_count,
	t.rating, t.rating_comment, t.is_private, t.created_by, t.created_at, t.updated_at,
	COALESCE(c.name,''), COALESCE(d.name,''),
	COALESCE(ru.full_name,''), COALESCE(au.full_name,''), COALESCE(re.full_name,''),
	COALESCE((SELECT COUNT(*) FROM ticket_messages m WHERE m.ticket_id = t.id), 0)`

const ticketJoins = `
	FROM tickets t
	LEFT JOIN ticket_categories  c  ON c.id  = t.category_id
	LEFT JOIN ticket_departments d  ON d.id  = t.department_id
	LEFT JOIN users              ru ON ru.id = t.requester_id
	LEFT JOIN users              au ON au.id = t.assignee_id
	LEFT JOIN users              re ON re.id = t.recipient_id`

func scanTicket(row pgx.Row) (*domain.Ticket, error) {
	t := &domain.Ticket{}
	err := row.Scan(
		&t.ID, &t.TenantID, &t.TicketNumber, &t.Scope, &t.TicketType, &t.Subject,
		&t.Status, &t.Priority, &t.CategoryID, &t.DepartmentID,
		&t.RequesterID, &t.AssigneeID, &t.RecipientID, &t.PlatformAdminID,
		&t.RelatedType, &t.RelatedID, &t.RelatedLabel,
		&t.SLAPolicyID, &t.FirstResponseDue, &t.ResolutionDue,
		&t.FirstResponseAt, &t.ResolvedAt, &t.ClosedAt, &t.LastActivityAt, &t.ReopenedCount,
		&t.Rating, &t.RatingComment, &t.IsPrivate, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
		&t.CategoryName, &t.DepartmentName,
		&t.RequesterName, &t.AssigneeName, &t.RecipientName,
		&t.MessageCount,
	)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Create تیکت، شماره‌ی بدون حفره، پیام اول، شرکت‌کنندگان و رویداد «ثبت» را
// در یک تراکنش می‌نویسد. اگر هر کدام خطا بدهد هیچ‌کدام نوشته نمی‌شود —
// وگرنه تیکتی بدون متن یا با شماره‌ی سوخته باقی می‌ماند.
func (r *TicketRepo) Create(ctx context.Context, t *domain.Ticket, firstMessage *domain.Message, watchers []uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// شماره‌ی بدون حفره — همان الگوی journal_sequences: upsert سپس قفل ردیف.
	if _, err = tx.Exec(ctx,
		`INSERT INTO ticket_sequences (tenant_id, last_number) VALUES ($1, 0)
		 ON CONFLICT (tenant_id) DO NOTHING`, t.TenantID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	var next int
	if err = tx.QueryRow(ctx,
		`UPDATE ticket_sequences SET last_number = last_number + 1, updated_at = NOW()
		  WHERE tenant_id = $1 RETURNING last_number`, t.TenantID).Scan(&next); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	t.TicketNumber = next

	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO tickets (
			id, tenant_id, ticket_number, scope, ticket_type, subject, status, priority,
			category_id, department_id, requester_id, assignee_id, recipient_id,
			related_type, related_id, related_label,
			sla_policy_id, first_response_due, resolution_due,
			last_activity_at, is_private, created_by
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,
			$9,$10,$11,$12,$13,
			$14,$15,$16,
			$17,$18,$19,
			NOW(),$20,$21
		)`,
		t.ID, t.TenantID, t.TicketNumber, t.Scope, t.TicketType, t.Subject, t.Status, t.Priority,
		t.CategoryID, t.DepartmentID, t.RequesterID, t.AssigneeID, t.RecipientID,
		t.RelatedType, t.RelatedID, t.RelatedLabel,
		t.SLAPolicyID, t.FirstResponseDue, t.ResolutionDue,
		t.IsPrivate, t.CreatedBy,
	); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if firstMessage != nil {
		if firstMessage.ID == uuid.Nil {
			firstMessage.ID = uuid.New()
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO ticket_messages (id, tenant_id, ticket_id, author_id, author_kind, body, visibility)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			firstMessage.ID, t.TenantID, t.ID, firstMessage.AuthorID,
			firstMessage.AuthorKind, firstMessage.Body, firstMessage.Visibility,
		); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	// شرکت‌کنندگان: درخواست‌دهنده + گیرنده + ناظران
	parts := map[uuid.UUID]domain.ParticipantRole{t.RequesterID: domain.RoleRequester}
	if t.RecipientID != nil {
		parts[*t.RecipientID] = domain.RoleRecipient
	}
	if t.AssigneeID != nil {
		parts[*t.AssigneeID] = domain.RoleAssignee
	}
	for _, w := range watchers {
		if _, ok := parts[w]; !ok {
			parts[w] = domain.RoleWatcher
		}
	}
	for uid, role := range parts {
		if _, err = tx.Exec(ctx, `
			INSERT INTO ticket_participants (tenant_id, ticket_id, user_id, role)
			VALUES ($1,$2,$3,$4) ON CONFLICT (ticket_id, user_id) DO NOTHING`,
			t.TenantID, t.ID, uid, role); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}

	if _, err = tx.Exec(ctx, `
		INSERT INTO ticket_events (tenant_id, ticket_id, actor_id, actor_kind, event_type, to_value)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		t.TenantID, t.ID, t.CreatedBy, domain.ActorUser, domain.EventCreated, string(t.Status),
	); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}

	if err = tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *TicketRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Ticket, error) {
	row := r.db.QueryRow(ctx, `SELECT `+ticketColumns+ticketJoins+` WHERE t.tenant_id=$1 AND t.id=$2`, tenantID, id)
	t, err := scanTicket(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TICKET_NOT_FOUND", "تیکت یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

func (r *TicketRepo) GetByIDAnyTenant(ctx context.Context, id uuid.UUID) (*domain.Ticket, error) {
	row := r.db.QueryRow(ctx, `SELECT `+ticketColumns+`, COALESCE(tn.name,'')`+ticketJoins+`
		LEFT JOIN tenants tn ON tn.id = t.tenant_id
		WHERE t.id=$1`, id)

	t := &domain.Ticket{}
	err := row.Scan(
		&t.ID, &t.TenantID, &t.TicketNumber, &t.Scope, &t.TicketType, &t.Subject,
		&t.Status, &t.Priority, &t.CategoryID, &t.DepartmentID,
		&t.RequesterID, &t.AssigneeID, &t.RecipientID, &t.PlatformAdminID,
		&t.RelatedType, &t.RelatedID, &t.RelatedLabel,
		&t.SLAPolicyID, &t.FirstResponseDue, &t.ResolutionDue,
		&t.FirstResponseAt, &t.ResolvedAt, &t.ClosedAt, &t.LastActivityAt, &t.ReopenedCount,
		&t.Rating, &t.RatingComment, &t.IsPrivate, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
		&t.CategoryName, &t.DepartmentName,
		&t.RequesterName, &t.AssigneeName, &t.RecipientName,
		&t.MessageCount, &t.TenantName,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("TICKET_NOT_FOUND", "تیکت یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

// buildFilter شرط‌های WHERE و آرگومان‌ها را از فیلتر می‌سازد.
// startArg شماره‌ی اولین placeholder است (چون tenant_id از قبل $1 است).
func buildFilter(f domain.ListFilter, args []any, startArg int) ([]string, []any, int) {
	var where []string
	n := startArg

	add := func(cond string, val any) {
		where = append(where, fmt.Sprintf(cond, n))
		args = append(args, val)
		n++
	}

	if f.Scope != "" {
		add("t.scope = $%d", f.Scope)
	}
	if f.TicketType != "" {
		add("t.ticket_type = $%d", f.TicketType)
	}
	if len(f.Status) > 0 {
		add("t.status = ANY($%d)", statusStrings(f.Status))
	}
	if len(f.Priority) > 0 {
		add("t.priority = ANY($%d)", priorityStrings(f.Priority))
	}
	if f.CategoryID != nil {
		add("t.category_id = $%d", *f.CategoryID)
	}
	if f.DepartmentID != nil {
		add("t.department_id = $%d", *f.DepartmentID)
	}
	if f.AssigneeID != nil {
		add("t.assignee_id = $%d", *f.AssigneeID)
	}
	if f.RequesterID != nil {
		add("t.requester_id = $%d", *f.RequesterID)
	}
	if f.Unassigned {
		where = append(where, "t.assignee_id IS NULL")
	}
	if f.OverdueOnly {
		where = append(where, `t.status NOT IN ('resolved','closed') AND (
			(t.first_response_at IS NULL AND t.first_response_due < NOW())
			OR (t.resolution_due < NOW()))`)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		where = append(where, fmt.Sprintf(`(t.subject ILIKE $%d OR t.ticket_number::text = $%d)`, n, n+1))
		args = append(args, "%"+s+"%", s)
		n += 2
	}
	if f.From != nil {
		add("t.created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("t.created_at <= $%d", *f.To)
	}
	// محدودسازی دسترسی: فقط تیکت‌هایی که کاربر در آن‌ها نقش دارد.
	if f.VisibleToUserID != nil {
		where = append(where, fmt.Sprintf(`(
			t.requester_id = $%d OR t.assignee_id = $%d OR t.recipient_id = $%d OR t.created_by = $%d
			OR EXISTS (SELECT 1 FROM ticket_participants p WHERE p.ticket_id = t.id AND p.user_id = $%d))`,
			n, n, n, n, n))
		args = append(args, *f.VisibleToUserID)
		n++
	}
	return where, args, n
}

func statusStrings(ss []domain.Status) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = string(s)
	}
	return out
}

func priorityStrings(ps []domain.Priority) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = string(p)
	}
	return out
}

func (r *TicketRepo) List(ctx context.Context, tenantID uuid.UUID, f domain.ListFilter) ([]domain.Ticket, int, error) {
	args := []any{tenantID}
	where, args, n := buildFilter(f, args, 2)
	cond := "t.tenant_id = $1"
	if len(where) > 0 {
		cond += " AND " + strings.Join(where, " AND ")
	}
	return r.runList(ctx, cond, args, n, f, false)
}

func (r *TicketRepo) ListPlatform(ctx context.Context, f domain.ListFilter) ([]domain.Ticket, int, error) {
	f.Scope = domain.ScopePlatform
	args := []any{}
	where, args, n := buildFilter(f, args, 1)
	cond := strings.Join(where, " AND ")
	if cond == "" {
		cond = "TRUE"
	}
	return r.runList(ctx, cond, args, n, f, true)
}

func (r *TicketRepo) runList(
	ctx context.Context, cond string, args []any, n int, f domain.ListFilter, withTenant bool,
) ([]domain.Ticket, int, error) {
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tickets t WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page, perPage := f.Page, f.PerPage
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	cols := ticketColumns
	joins := ticketJoins
	if withTenant {
		cols += `, COALESCE(tn.name,'')`
		joins += "\n\tLEFT JOIN tenants tn ON tn.id = t.tenant_id"
	}

	q := fmt.Sprintf(`SELECT %s %s WHERE %s ORDER BY t.last_activity_at DESC LIMIT $%d OFFSET $%d`,
		cols, joins, cond, n, n+1)
	args = append(args, perPage, (page-1)*perPage)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := make([]domain.Ticket, 0, perPage)
	for rows.Next() {
		t := domain.Ticket{}
		dest := []any{
			&t.ID, &t.TenantID, &t.TicketNumber, &t.Scope, &t.TicketType, &t.Subject,
			&t.Status, &t.Priority, &t.CategoryID, &t.DepartmentID,
			&t.RequesterID, &t.AssigneeID, &t.RecipientID, &t.PlatformAdminID,
			&t.RelatedType, &t.RelatedID, &t.RelatedLabel,
			&t.SLAPolicyID, &t.FirstResponseDue, &t.ResolutionDue,
			&t.FirstResponseAt, &t.ResolvedAt, &t.ClosedAt, &t.LastActivityAt, &t.ReopenedCount,
			&t.Rating, &t.RatingComment, &t.IsPrivate, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
			&t.CategoryName, &t.DepartmentName,
			&t.RequesterName, &t.AssigneeName, &t.RecipientName,
			&t.MessageCount,
		}
		if withTenant {
			dest = append(dest, &t.TenantName)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	return out, total, nil
}

func (r *TicketRepo) Update(ctx context.Context, tenantID uuid.UUID, t *domain.Ticket) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE tickets SET
			subject=$3, status=$4, priority=$5,
			category_id=$6, department_id=$7,
			assignee_id=$8, recipient_id=$9, platform_admin_id=$10,
			related_type=$11, related_id=$12, related_label=$13,
			sla_policy_id=$14, first_response_due=$15, resolution_due=$16,
			first_response_at=$17, resolved_at=$18, closed_at=$19,
			last_activity_at=$20, reopened_count=$21,
			rating=$22, rating_comment=$23, is_private=$24,
			updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, t.ID,
		t.Subject, t.Status, t.Priority,
		t.CategoryID, t.DepartmentID,
		t.AssigneeID, t.RecipientID, t.PlatformAdminID,
		t.RelatedType, t.RelatedID, t.RelatedLabel,
		t.SLAPolicyID, t.FirstResponseDue, t.ResolutionDue,
		t.FirstResponseAt, t.ResolvedAt, t.ClosedAt,
		t.LastActivityAt, t.ReopenedCount,
		t.Rating, t.RatingComment, t.IsPrivate,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("TICKET_NOT_FOUND", "تیکت یافت نشد", 404)
	}
	return nil
}

func (r *TicketRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `DELETE FROM tickets WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("TICKET_NOT_FOUND", "تیکت یافت نشد", 404)
	}
	return nil
}

func (r *TicketRepo) Stats(ctx context.Context, tenantID uuid.UUID, from, to *time.Time) (*domain.Stats, error) {
	s := &domain.Stats{}
	err := r.db.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status NOT IN ('resolved','closed')),
			COUNT(*) FILTER (WHERE status = 'resolved'),
			COUNT(*) FILTER (WHERE status = 'closed'),
			COUNT(*) FILTER (WHERE assignee_id IS NULL AND status NOT IN ('resolved','closed')),
			COUNT(*) FILTER (WHERE first_response_at IS NULL AND first_response_due < NOW() AND status NOT IN ('resolved','closed')),
			COUNT(*) FILTER (WHERE resolution_due < NOW() AND status NOT IN ('resolved','closed')),
			COALESCE(AVG(EXTRACT(EPOCH FROM (first_response_at - created_at))/60) FILTER (WHERE first_response_at IS NOT NULL), 0),
			COALESCE(AVG(EXTRACT(EPOCH FROM (resolved_at - created_at))/60) FILTER (WHERE resolved_at IS NOT NULL), 0),
			COALESCE(
				100.0 * COUNT(*) FILTER (WHERE first_response_at IS NOT NULL AND first_response_due IS NOT NULL AND first_response_at <= first_response_due)
				/ NULLIF(COUNT(*) FILTER (WHERE first_response_at IS NOT NULL AND first_response_due IS NOT NULL), 0), 0),
			COALESCE(AVG(rating) FILTER (WHERE rating IS NOT NULL), 0)
		FROM tickets
		WHERE tenant_id = $1
		  AND ($2::timestamptz IS NULL OR created_at >= $2)
		  AND ($3::timestamptz IS NULL OR created_at <= $3)`,
		tenantID, from, to,
	).Scan(
		&s.Total, &s.Open, &s.Resolved, &s.Closed, &s.Unassigned,
		&s.OverdueResponse, &s.OverdueResolution,
		&s.AvgFirstRespMins, &s.AvgResolutionMins, &s.SLACompliancePct, &s.AvgRating,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *TicketRepo) AgentStats(ctx context.Context, tenantID uuid.UUID, from, to *time.Time) ([]domain.AgentStat, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			t.assignee_id,
			COALESCE(u.full_name,''),
			COUNT(*),
			COUNT(*) FILTER (WHERE t.status IN ('resolved','closed')),
			COALESCE(AVG(EXTRACT(EPOCH FROM (t.first_response_at - t.created_at))/60) FILTER (WHERE t.first_response_at IS NOT NULL), 0),
			COALESCE(AVG(EXTRACT(EPOCH FROM (t.resolved_at - t.created_at))/60) FILTER (WHERE t.resolved_at IS NOT NULL), 0),
			COALESCE(AVG(t.rating) FILTER (WHERE t.rating IS NOT NULL), 0)
		FROM tickets t
		LEFT JOIN users u ON u.id = t.assignee_id
		WHERE t.tenant_id = $1 AND t.assignee_id IS NOT NULL
		  AND ($2::timestamptz IS NULL OR t.created_at >= $2)
		  AND ($3::timestamptz IS NULL OR t.created_at <= $3)
		GROUP BY t.assignee_id, u.full_name
		ORDER BY COUNT(*) DESC`,
		tenantID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.AgentStat{}
	for rows.Next() {
		var a domain.AgentStat
		if err := rows.Scan(&a.UserID, &a.UserName, &a.Assigned, &a.Resolved,
			&a.AvgFirstRespMins, &a.AvgResolutionMins, &a.AvgRating); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *TicketRepo) CountOpenForUser(ctx context.Context, tenantID, userID uuid.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM tickets t
		WHERE t.tenant_id = $1
		  AND t.status NOT IN ('resolved','closed')
		  AND (t.assignee_id = $2 OR t.requester_id = $2 OR t.recipient_id = $2)`,
		tenantID, userID).Scan(&n)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}
