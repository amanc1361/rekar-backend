package container

// قلاب‌های واگذاری کار عضوِ خارج‌شونده (ماژول شرکت به تیکت و صندوق فروشگاهی وابسته نمی‌شود)

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ticketOffboarder — تیکت‌های باز ارجاع‌شده یا خطاب‌شده به عضو به صف دپارتمان برمی‌گردند (با رویداد در تاریخچه)؛
// عضویت دپارتمان‌ها و سرپرستی دپارتمان برداشته می‌شود
type ticketOffboarder struct{ db *pgxpool.Pool }

func (o ticketOffboarder) OffboardMember(ctx context.Context, tenantID, userID uuid.UUID) error {
	tx, err := o.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for _, q := range []string{
		`INSERT INTO ticket_events (tenant_id, ticket_id, actor_kind, event_type, from_value, to_value, note)
		 SELECT tenant_id, id, 'system', 'assigned', assignee_id::text, '', 'بازگشت به صف دپارتمان: خروج مسئول تیکت از شرکت'
		   FROM tickets WHERE tenant_id = $1 AND assignee_id = $2 AND status NOT IN ('resolved', 'closed')`,
		`UPDATE tickets SET assignee_id = NULL, updated_at = NOW() WHERE tenant_id = $1 AND assignee_id = $2 AND status NOT IN ('resolved', 'closed')`,
		`UPDATE tickets SET recipient_id = NULL, updated_at = NOW() WHERE tenant_id = $1 AND recipient_id = $2 AND status NOT IN ('resolved', 'closed')`,
		`DELETE FROM ticket_department_members WHERE tenant_id = $1 AND user_id = $2`,
		`UPDATE ticket_departments SET lead_user_id = NULL WHERE tenant_id = $1 AND lead_user_id = $2`,
	} {
		if _, err := tx.Exec(ctx, q, tenantID, userID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

// cashierOffboarder — صندوقدار پیوندخورده به عضو غیرفعال می‌شود (ورود با PIN به صندوق فروشگاهی قطع می‌شود)
type cashierOffboarder struct{ db *pgxpool.Pool }

func (o cashierOffboarder) OffboardMember(ctx context.Context, tenantID, userID uuid.UUID) error {
	if _, err := o.db.Exec(ctx, `UPDATE pos_cashiers SET is_active = FALSE, updated_at = NOW() WHERE tenant_id = $1 AND user_id = $2 AND is_active`,
		tenantID, userID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
