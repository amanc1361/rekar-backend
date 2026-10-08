package container

import (
	"context"

	"github.com/google/uuid"

	notifdomain "github.com/saas-accounting/backend/internal/notification/domain"
	notifcrud "github.com/saas-accounting/backend/internal/notification/usecase/crud"
	ticketdomain "github.com/saas-accounting/backend/internal/ticketing/domain"
)

// ticketNotifier ماژول تیکتینگ را به سیستم اعلان وصل می‌کند بدون اینکه
// ticketing به notification وابسته شود (جهت وابستگی به بیرون نمی‌شکند).
type ticketNotifier struct{ crud *notifcrud.UseCase }

var _ ticketdomain.Notifier = (*ticketNotifier)(nil)

func newTicketNotifier(crud *notifcrud.UseCase) *ticketNotifier {
	return &ticketNotifier{crud: crud}
}

func (n *ticketNotifier) NotifyUser(ctx context.Context, tenantID, userID uuid.UUID, title, message, actionURL string) error {
	if n.crud == nil {
		return nil
	}
	uid := userID
	_, err := n.crud.CreateUserNotification(ctx, &notifdomain.CreateNotificationInput{
		TenantID:    tenantID,
		UserID:      &uid,
		Category:    notifdomain.CategoryTicket,
		Type:        "ticket_activity",
		Severity:    notifdomain.SeverityInfo,
		Title:       title,
		Message:     message,
		ActionURL:   actionURL,
		ActionLabel: "مشاهده تیکت",
		Source:      "ticketing",
	})
	return err
}

// membershipNotifier — اعلان «خروج عضو از شرکت» برای مالک (ماژول شرکت به اعلان‌ها وابسته نمی‌شود)
type membershipNotifier struct{ crud *notifcrud.UseCase }

func (n *membershipNotifier) NotifyUser(ctx context.Context, tenantID, userID uuid.UUID, title, message, actionURL string) error {
	if n.crud == nil {
		return nil
	}
	uid := userID
	_, err := n.crud.CreateUserNotification(ctx, &notifdomain.CreateNotificationInput{
		TenantID: tenantID, UserID: &uid, Category: notifdomain.CategorySystem, Type: "member_left", Severity: notifdomain.SeverityInfo,
		Title: title, Message: message, ActionURL: actionURL, ActionLabel: "مشاهده اعضا", Source: "tenant",
	})
	return err
}
