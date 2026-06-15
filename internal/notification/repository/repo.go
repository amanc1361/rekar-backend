package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/notification/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) domain.Repository {
	return &repo{db: db}
}

// ════════════════════════════════════════════════════════════════
// Notifications
// ════════════════════════════════════════════════════════════════

const notifCols = `
	n.id, n.tenant_id, n.user_id, n.category, n.type, n.severity,
	n.title, n.message,
	COALESCE(n.related_type, ''), n.related_id,
	COALESCE(n.action_url, ''), COALESCE(n.action_label, ''),
	COALESCE(n.metadata, '{}'::JSONB),
	n.source, COALESCE(n.dedup_key, ''),
	n.created_at
`

// نسخه بدون alias برای INSERT ... RETURNING
const notifColsNoAlias = `
	id, tenant_id, user_id, category, type, severity,
	title, message,
	COALESCE(related_type, ''), related_id,
	COALESCE(action_url, ''), COALESCE(action_label, ''),
	COALESCE(metadata, '{}'::JSONB),
	source, COALESCE(dedup_key, ''),
	created_at
`

func scanNotification(row pgx.Row) (*domain.Notification, error) {
	n := &domain.Notification{}
	var category, severity string
	err := row.Scan(
		&n.ID, &n.TenantID, &n.UserID, &category, &n.Type, &severity,
		&n.Title, &n.Message,
		&n.RelatedType, &n.RelatedID,
		&n.ActionURL, &n.ActionLabel,
		&n.Metadata, &n.Source, &n.DedupKey,
		&n.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	n.Category = domain.Category(category)
	n.Severity = domain.Severity(severity)
	return n, nil
}

func (r *repo) Create(
	ctx context.Context, in *domain.CreateNotificationInput,
) (*domain.Notification, error) {
	metadata := in.Metadata
	if len(metadata) == 0 {
		metadata = json.RawMessage(`{}`)
	}
	source := in.Source
	if source == "" {
		source = "manual"
	}
	row := r.db.QueryRow(ctx, `
		INSERT INTO notifications
		  (tenant_id, user_id, category, type, severity, title, message,
		   related_type, related_id, action_url, action_label,
		   metadata, source, dedup_key)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,
			NULLIF($14, ''))
		RETURNING `+notifColsNoAlias,
		in.TenantID, in.UserID, string(in.Category), in.Type, string(in.Severity),
		in.Title, in.Message,
		in.RelatedType, in.RelatedID, in.ActionURL, in.ActionLabel,
		metadata, source, in.DedupKey,
	)
	n, err := scanNotification(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create notification: %w", err))
	}
	return n, nil
}

// CreateIfNotDeduped — اگر dedup_key در dedupWindow اخیر استفاده شده، می‌گذرد
func (r *repo) CreateIfNotDeduped(
	ctx context.Context, in *domain.CreateNotificationInput, dedupWindow time.Duration,
) (*domain.Notification, bool, error) {
	if in.DedupKey == "" {
		// no dedup → always create
		n, err := r.Create(ctx, in)
		return n, true, err
	}
	// چک existence
	var exists bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM notifications
			WHERE tenant_id = $1 AND dedup_key = $2
			  AND created_at > NOW() - $3::INTERVAL
		)`,
		in.TenantID, in.DedupKey, fmt.Sprintf("%d seconds", int(dedupWindow.Seconds())),
	).Scan(&exists)
	if err != nil {
		return nil, false, apperror.ErrInternal.Wrap(err)
	}
	if exists {
		return nil, false, nil // skipped
	}
	n, err := r.Create(ctx, in)
	return n, true, err
}

// List — لیست اعلانات
// منطق:
//   - اعلانات با user_id = userID (شخصی)
//   - + اعلانات با user_id = NULL (tenant-wide)
//   - is_read از notification_reads
func (r *repo) List(
	ctx context.Context, tenantID uuid.UUID, f domain.NotificationListFilters,
) ([]*domain.Notification, error) {
	args := []any{tenantID, f.UserID}
	where := "n.tenant_id=$1 AND (n.user_id=$2 OR n.user_id IS NULL)"
	i := 3

	if f.Category != nil {
		where += fmt.Sprintf(" AND n.category=$%d", i)
		args = append(args, string(*f.Category))
		i++
	}
	if f.OnlyUnread {
		where += " AND nr.notification_id IS NULL"
	}
	if f.Before != nil {
		where += fmt.Sprintf(" AND n.created_at < $%d", i)
		args = append(args, *f.Before)
		i++
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	q := `
		SELECT ` + notifCols + `, nr.read_at
		FROM notifications n
		LEFT JOIN notification_reads nr ON nr.notification_id = n.id AND nr.user_id = $2
		WHERE ` + where + `
		ORDER BY n.created_at DESC
		LIMIT ` + fmt.Sprintf("%d", limit)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.Notification{}
	for rows.Next() {
		n := &domain.Notification{}
		var category, severity string
		var readAt *time.Time
		err := rows.Scan(
			&n.ID, &n.TenantID, &n.UserID, &category, &n.Type, &severity,
			&n.Title, &n.Message,
			&n.RelatedType, &n.RelatedID,
			&n.ActionURL, &n.ActionLabel,
			&n.Metadata, &n.Source, &n.DedupKey,
			&n.CreatedAt, &readAt,
		)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		n.Category = domain.Category(category)
		n.Severity = domain.Severity(severity)
		n.ReadAt = readAt
		n.IsRead = readAt != nil
		result = append(result, n)
	}
	return result, nil
}

func (r *repo) GetByID(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.Notification, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+notifCols+` FROM notifications n WHERE n.id=$1 AND n.tenant_id=$2`,
		id, tenantID,
	)
	n, err := scanNotification(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("NOTIFICATION_NOT_FOUND", "اعلان یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}

func (r *repo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM notifications WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("NOTIFICATION_NOT_FOUND", "اعلان یافت نشد", 404)
	}
	return nil
}

func (r *repo) CountUnread(
	ctx context.Context, tenantID, userID uuid.UUID,
) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM notifications n
		LEFT JOIN notification_reads nr ON nr.notification_id = n.id AND nr.user_id = $2
		WHERE n.tenant_id = $1
		  AND (n.user_id = $2 OR n.user_id IS NULL)
		  AND nr.notification_id IS NULL`,
		tenantID, userID,
	).Scan(&n)
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}

func (r *repo) MarkRead(
	ctx context.Context, notificationID, userID uuid.UUID,
) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO notification_reads (notification_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (notification_id, user_id) DO NOTHING`,
		notificationID, userID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *repo) MarkAllRead(
	ctx context.Context, tenantID, userID uuid.UUID,
) error {
	// همه اعلانات unread این کاربر را خوانده‌شده علامت بزن
	_, err := r.db.Exec(ctx, `
		INSERT INTO notification_reads (notification_id, user_id)
		SELECT n.id, $2
		FROM notifications n
		LEFT JOIN notification_reads nr ON nr.notification_id = n.id AND nr.user_id = $2
		WHERE n.tenant_id = $1
		  AND (n.user_id = $2 OR n.user_id IS NULL)
		  AND nr.notification_id IS NULL
		ON CONFLICT DO NOTHING`,
		tenantID, userID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// ════════════════════════════════════════════════════════════════
// Alert Rules
// ════════════════════════════════════════════════════════════════

const ruleCols = `
	r.id, r.tenant_id, r.name, COALESCE(r.description,''),
	r.rule_type, r.params, r.schedule,
	r.last_run_at, r.next_run_at,
	r.is_active, r.severity,
	r.created_at, r.updated_at, r.created_by
`

// نسخه بدون alias برای استفاده در INSERT ... RETURNING (که جدول alias ندارد)
const ruleColsNoAlias = `
	id, tenant_id, name, COALESCE(description,''),
	rule_type, params, schedule,
	last_run_at, next_run_at,
	is_active, severity,
	created_at, updated_at, created_by
`

func scanRule(row pgx.Row) (*domain.AlertRule, error) {
	rl := &domain.AlertRule{}
	var ruleType, schedule, severity string
	err := row.Scan(
		&rl.ID, &rl.TenantID, &rl.Name, &rl.Description,
		&ruleType, &rl.Params, &schedule,
		&rl.LastRunAt, &rl.NextRunAt,
		&rl.IsActive, &severity,
		&rl.CreatedAt, &rl.UpdatedAt, &rl.CreatedBy,
	)
	if err != nil {
		return nil, err
	}
	rl.RuleType = domain.RuleType(ruleType)
	rl.Schedule = domain.Schedule(schedule)
	rl.Severity = domain.Severity(severity)
	return rl, nil
}

func (r *repo) CreateRule(
	ctx context.Context, in *domain.CreateAlertRuleInput,
) (*domain.AlertRule, error) {
	params := in.Params
	if len(params) == 0 {
		params = json.RawMessage(`{}`)
	}
	severity := in.Severity
	if severity == "" {
		severity = domain.SeverityWarning
	}
	// اگر active است، next_run را الان تنظیم می‌کنیم (immediately due)
	var nextRun *time.Time
	if in.IsActive {
		now := time.Now()
		nextRun = &now
	}

	row := r.db.QueryRow(ctx, `
		INSERT INTO alert_rules
		  (tenant_id, name, description, rule_type, params, schedule,
		   next_run_at, is_active, severity, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING `+ruleColsNoAlias,
		in.TenantID, in.Name, in.Description, string(in.RuleType),
		params, string(in.Schedule),
		nextRun, in.IsActive, string(severity), in.CreatedBy,
	)
	rl, err := scanRule(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return rl, nil
}

func (r *repo) GetRule(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.AlertRule, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+ruleCols+` FROM alert_rules r WHERE r.id=$1 AND r.tenant_id=$2`,
		id, tenantID)
	rl, err := scanRule(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RULE_NOT_FOUND", "قانون یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return rl, nil
}

func (r *repo) UpdateRule(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAlertRuleInput,
) (*domain.AlertRule, error) {
	params := in.Params
	if len(params) == 0 {
		params = json.RawMessage(`{}`)
	}
	_, err := r.db.Exec(ctx, `
		UPDATE alert_rules SET
			name = $1, description = $2, params = $3,
			schedule = $4, is_active = $5, severity = $6,
			updated_at = NOW()
		WHERE id = $7 AND tenant_id = $8`,
		in.Name, in.Description, params,
		string(in.Schedule), in.IsActive, string(in.Severity),
		id, tenantID,
	)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetRule(ctx, tenantID, id)
}

func (r *repo) DeleteRule(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM alert_rules WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("RULE_NOT_FOUND", "قانون یافت نشد", 404)
	}
	return nil
}

func (r *repo) ListRules(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.AlertRule, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+ruleCols+`
		 FROM alert_rules r
		 WHERE r.tenant_id=$1
		 ORDER BY r.is_active DESC, r.created_at DESC`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AlertRule{}
	for rows.Next() {
		rl, err := scanRule(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, rl)
	}
	return result, nil
}

// ListDueRules — قوانینی که next_run_at <= now
func (r *repo) ListDueRules(
	ctx context.Context, now time.Time,
) ([]*domain.AlertRule, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+ruleCols+`
		 FROM alert_rules r
		 WHERE r.is_active = TRUE
		   AND (r.next_run_at IS NULL OR r.next_run_at <= $1)
		   AND r.schedule != 'on_event'
		 ORDER BY r.next_run_at NULLS FIRST
		 LIMIT 100`,
		now)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.AlertRule{}
	for rows.Next() {
		rl, err := scanRule(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, rl)
	}
	return result, nil
}

func (r *repo) MarkRuleRun(
	ctx context.Context, id uuid.UUID, lastRun, nextRun time.Time,
) error {
	_, err := r.db.Exec(ctx,
		`UPDATE alert_rules SET last_run_at=$1, next_run_at=$2 WHERE id=$3`,
		lastRun, nextRun, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
