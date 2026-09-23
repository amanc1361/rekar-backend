// Package usecase — منطق کسب‌وکار ماژول تیکتینگ.
package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

// TicketUseCase چرخه‌ی کامل یک تیکت را اداره می‌کند: ثبت، پاسخ، ارجاع،
// تغییر وضعیت، امتیازدهی و گزارش.
type TicketUseCase struct {
	tickets      domain.TicketRepository
	messages     domain.MessageRepository
	participants domain.ParticipantRepository
	events       domain.EventRepository
	sla          domain.SLARepository
	categories   domain.CategoryRepository
	departments  domain.DepartmentRepository
	attachments  domain.AttachmentRepository // اختیاری — با SetAttachments تزریق می‌شود
	notifier     domain.Notifier             // ممکن است nil باشد؛ همه‌ی فراخوانی‌ها محافظت‌شده‌اند
}

func NewTicketUseCase(
	tickets domain.TicketRepository,
	messages domain.MessageRepository,
	participants domain.ParticipantRepository,
	events domain.EventRepository,
	sla domain.SLARepository,
	categories domain.CategoryRepository,
	departments domain.DepartmentRepository,
) *TicketUseCase {
	return &TicketUseCase{
		tickets: tickets, messages: messages, participants: participants,
		events: events, sla: sla, categories: categories, departments: departments,
	}
}

// SetNotifier اعلان‌رسان را تزریق می‌کند. چون ماژول اعلان در container بعد
// از این ساخته می‌شود، از setter استفاده می‌کنیم (همان الگوی SetAttachments).
func (uc *TicketUseCase) SetNotifier(n domain.Notifier) { uc.notifier = n }

// Actor — کسی که عملیات را انجام می‌دهد؛ از context هندلر پر می‌شود.
type Actor struct {
	UserID    uuid.UUID
	AdminID   *uuid.UUID
	Kind      domain.ActorKind
	ManageAll bool // مجوز «مدیریت همه‌ی تیکت‌های شرکت» را دارد
	CanClose  bool // مجوز «حل و بستن تیکت» را دارد
}

// ── ثبت ──────────────────────────────────────────────────────────

func (uc *TicketUseCase) Create(ctx context.Context, in domain.CreateTicketInput) (*domain.Ticket, error) {
	in.Subject = strings.TrimSpace(in.Subject)
	in.Body = strings.TrimSpace(in.Body)
	if in.Subject == "" {
		return nil, apperror.New("TICKET_SUBJECT_REQUIRED", "عنوان تیکت الزامی است", 422)
	}
	if in.Body == "" {
		return nil, apperror.New("TICKET_BODY_REQUIRED", "متن تیکت الزامی است", 422)
	}
	if in.Priority == "" {
		in.Priority = domain.PriorityNormal
	}
	if in.Scope == "" {
		in.Scope = domain.ScopeInternal
	}
	if in.TicketType == "" {
		in.TicketType = domain.TypeSupport
	}
	// گفتگوی کاربر↔کاربر بدون گیرنده بی‌معناست
	if in.TicketType == domain.TypeUserMessage && in.RecipientID == nil {
		return nil, apperror.New("RECIPIENT_REQUIRED", "برای پیام به کاربر، گیرنده را مشخص کنید", 422)
	}
	// شکایت و گزارش تخلف به‌صورت پیش‌فرض خصوصی‌اند
	if in.TicketType == domain.TypeComplaint || in.TicketType == domain.TypeViolationReport {
		in.IsPrivate = true
	}

	// واحد پیش‌فرض از روی دسته، اگر کاربر واحد را مشخص نکرده باشد
	if in.DepartmentID == nil && in.CategoryID != nil {
		if cat, err := uc.categories.GetByID(ctx, in.TenantID, *in.CategoryID); err == nil {
			in.DepartmentID = cat.DepartmentID
		}
	}

	t := &domain.Ticket{
		TenantID:     in.TenantID,
		Scope:        in.Scope,
		TicketType:   in.TicketType,
		Subject:      in.Subject,
		Status:       domain.StatusNew,
		Priority:     in.Priority,
		CategoryID:   in.CategoryID,
		DepartmentID: in.DepartmentID,
		RequesterID:  in.RequesterID,
		RecipientID:  in.RecipientID,
		RelatedType:  in.RelatedType,
		RelatedID:    in.RelatedID,
		RelatedLabel: in.RelatedLabel,
		IsPrivate:    in.IsPrivate,
		CreatedBy:    in.RequesterID,
	}

	// SLA در لحظه‌ی ثبت قفل می‌شود؛ تغییر بعدی سیاست، سررسید تیکت‌های
	// قدیمی را جابه‌جا نمی‌کند (وگرنه گزارش عملکرد گذشته بی‌معنا می‌شود).
	uc.applySLA(ctx, t, time.Now())

	// تیکت بدون کارشناس به مسئول واحد می‌رود تا بی‌صاحب نماند
	if t.DepartmentID != nil {
		if d, err := uc.departments.GetByID(ctx, in.TenantID, *t.DepartmentID); err == nil && d.LeadUserID != nil {
			t.AssigneeID = d.LeadUserID
		}
	}

	first := &domain.Message{
		TenantID:   in.TenantID,
		AuthorID:   &in.RequesterID,
		AuthorKind: domain.ActorUser,
		Body:       in.Body,
		Visibility: domain.VisibilityPublic,
	}

	if err := uc.tickets.Create(ctx, t, first, in.WatcherIDs); err != nil {
		return nil, err
	}

	uc.notify(ctx, t, t.AssigneeID, "تیکت جدید", fmt.Sprintf("تیکت #%d — %s", t.TicketNumber, t.Subject))
	if t.RecipientID != nil {
		uc.notify(ctx, t, t.RecipientID, "پیام جدید", fmt.Sprintf("تیکت #%d — %s", t.TicketNumber, t.Subject))
	}
	return uc.tickets.GetByID(ctx, in.TenantID, t.ID)
}

// applySLA سیاست متناسب را پیدا و سررسیدها را ست می‌کند.
func (uc *TicketUseCase) applySLA(ctx context.Context, t *domain.Ticket, now time.Time) {
	policies, err := uc.sla.List(ctx, t.TenantID)
	if err != nil {
		slog.Warn("ticketing: خواندن سیاست‌های SLA ناموفق بود", "err", err)
		return
	}
	p := domain.MatchSLA(policies, t.CategoryID, t.Priority)
	if p == nil {
		return
	}
	t.SLAPolicyID = &p.ID
	t.FirstResponseDue, t.ResolutionDue = domain.SLADue(p, now)
}

// ── خواندن ───────────────────────────────────────────────────────

// Get تیکت را همراه با بررسی دسترسی برمی‌گرداند.
func (uc *TicketUseCase) Get(ctx context.Context, tenantID, id uuid.UUID, actor Actor) (*domain.Ticket, error) {
	t, err := uc.tickets.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}
	return t, nil
}

func (uc *TicketUseCase) assertCanView(ctx context.Context, t *domain.Ticket, actor Actor) error {
	if actor.Kind == domain.ActorPlatformAdmin {
		// ادمین سامانه فقط تیکت‌های گستره‌ی platform را می‌بیند
		if t.Scope != domain.ScopePlatform {
			return apperror.ErrForbidden
		}
		return nil
	}
	ids, err := uc.participants.UserIDs(ctx, t.TenantID, t.ID)
	if err != nil {
		return err
	}
	if !t.CanUserView(actor.UserID, actor.ManageAll, ids) {
		return apperror.New("TICKET_FORBIDDEN", "به این تیکت دسترسی ندارید", 403)
	}
	return nil
}

// Thread پیام‌ها، رویدادها و شرکت‌کنندگان را با رعایت دسترسی برمی‌گرداند.
func (uc *TicketUseCase) Thread(ctx context.Context, tenantID, id uuid.UUID, actor Actor) (
	[]domain.Message, []domain.Event, []domain.Participant, error,
) {
	t, err := uc.tickets.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, nil, nil, err
	}

	// یادداشت داخلی فقط برای کارشناس/مدیر — نه برای درخواست‌دهنده.
	includeInternal := isStaffFor(t, actor)

	msgs, err := uc.messages.ListByTicket(ctx, tenantID, id, includeInternal)
	if err != nil {
		return nil, nil, nil, err
	}
	evts, err := uc.events.ListByTicket(ctx, tenantID, id)
	if err != nil {
		return nil, nil, nil, err
	}
	parts, err := uc.participants.ListByTicket(ctx, tenantID, id)
	if err != nil {
		return nil, nil, nil, err
	}
	return msgs, evts, parts, nil
}

// List فهرست تیکت‌ها. اگر کاربر مجوز مدیریتی نداشته باشد، فیلتر دسترسی
// اجباری اعمال می‌شود تا فقط تیکت‌های مرتبط با خودش را ببیند.
func (uc *TicketUseCase) List(ctx context.Context, tenantID uuid.UUID, f domain.ListFilter, actor Actor) ([]domain.Ticket, int, error) {
	if !actor.ManageAll {
		uid := actor.UserID
		f.VisibleToUserID = &uid
	}
	return uc.tickets.List(ctx, tenantID, f)
}

// ── پاسخ ─────────────────────────────────────────────────────────

// Reply پیام جدیدی به تیکت اضافه می‌کند و وضعیت را متناسب جلو می‌برد.
func (uc *TicketUseCase) Reply(ctx context.Context, tenantID, ticketID uuid.UUID, body string, internal bool, actor Actor) (*domain.Message, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, apperror.New("MESSAGE_BODY_REQUIRED", "متن پیام الزامی است", 422)
	}

	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}
	if t.Status == domain.StatusClosed {
		return nil, apperror.New("TICKET_CLOSED", "این تیکت بسته است؛ برای ادامه آن را بازگشایی کنید", 409)
	}
	// یادداشت داخلی فقط از کارشناس/مدیر پذیرفته می‌شود
	if internal && !isStaffFor(t, actor) {
		return nil, apperror.New("INTERNAL_NOTE_FORBIDDEN", "ثبت یادداشت داخلی مجاز نیست", 403)
	}

	visibility := domain.VisibilityPublic
	if internal {
		visibility = domain.VisibilityInternal
	}

	m := &domain.Message{
		TenantID: tenantID, TicketID: ticketID,
		AuthorKind: actor.Kind, Body: body, Visibility: visibility,
	}
	if actor.Kind == domain.ActorPlatformAdmin {
		m.AuthorAdminID = actor.AdminID
	} else {
		uid := actor.UserID
		m.AuthorID = &uid
	}
	if err := uc.messages.Add(ctx, m); err != nil {
		return nil, err
	}

	uc.addEvent(ctx, t, actor, eventTypeForReply(internal), "", "", "")

	// یادداشت داخلی نه وضعیت را عوض می‌کند و نه SLA را می‌بندد.
	if !internal {
		isStaff := isStaffFor(t, actor)

		now := time.Now()
		if isStaff && t.FirstResponseAt == nil {
			t.FirstResponseAt = &now
		}

		from := t.Status
		switch {
		case isStaff && t.Status != domain.StatusResolved:
			t.Status = domain.StatusAnswered
		case !isStaff && (t.Status == domain.StatusAnswered || t.Status == domain.StatusPendingRequester || t.Status == domain.StatusNew):
			t.Status = domain.StatusOpen
		}
		t.LastActivityAt = now
		if err := uc.tickets.Update(ctx, tenantID, t); err != nil {
			return nil, err
		}
		if from != t.Status {
			uc.addEvent(ctx, t, actor, domain.EventStatusChanged, string(from), string(t.Status), "")
		}

		// طرف مقابل را خبر کن
		target := t.RequesterID
		if !isStaff && t.AssigneeID != nil {
			target = *t.AssigneeID
		}
		if target != actor.UserID {
			uc.notify(ctx, t, &target, "پاسخ جدید", fmt.Sprintf("تیکت #%d — %s", t.TicketNumber, t.Subject))
		}
	}

	return m, nil
}

// isStaffFor — آیا این شخص در این تیکت «پاسخ‌دهنده» است (نه درخواست‌دهنده).
//
// در تیکت پشتیبانی سامانه (scope=platform) فقط ادمین سامانه کارشناس است.
// بدون این تفکیک، مدیر شرکت یادداشت‌های داخلی پشتیبانی ریکار را می‌دید و
// پاسخ خودش هم «پاسخ اول پشتیبانی» ثبت می‌شد و SLA را جعلی می‌بست.
func isStaffFor(t *domain.Ticket, actor Actor) bool {
	if actor.Kind == domain.ActorPlatformAdmin {
		return true
	}
	if t.Scope == domain.ScopePlatform {
		return false
	}
	return actor.ManageAll || (t.AssigneeID != nil && *t.AssigneeID == actor.UserID)
}

func eventTypeForReply(internal bool) string {
	if internal {
		return domain.EventInternalNote
	}
	return domain.EventReplied
}

// ── تغییر وضعیت ──────────────────────────────────────────────────

func (uc *TicketUseCase) ChangeStatus(ctx context.Context, tenantID, ticketID uuid.UUID, to domain.Status, note string, actor Actor) (*domain.Ticket, error) {
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}
	// ثبت‌کننده همیشه می‌تواند تیکت خودش را ببندد یا بازگشایی کند؛ بقیه
	// مجوز «حل و بستن» می‌خواهند.
	if actor.Kind != domain.ActorPlatformAdmin && !actor.CanClose && t.RequesterID != actor.UserID {
		return nil, apperror.New("STATUS_FORBIDDEN", "اجازه‌ی تغییر وضعیت این تیکت را ندارید", 403)
	}
	if !domain.CanTransition(t.Status, to) {
		return nil, apperror.New("INVALID_STATUS_TRANSITION",
			fmt.Sprintf("تغییر وضعیت از «%s» به «%s» مجاز نیست", statusFa(t.Status), statusFa(to)), 422)
	}

	from := t.Status
	now := time.Now()
	t.Status = to
	t.LastActivityAt = now

	switch {
	case domain.IsReopen(from, to):
		t.ReopenedCount++
		t.ResolvedAt, t.ClosedAt = nil, nil
	case to == domain.StatusResolved:
		t.ResolvedAt = &now
	case to == domain.StatusClosed:
		if t.ResolvedAt == nil {
			t.ResolvedAt = &now
		}
		t.ClosedAt = &now
	}

	if err := uc.tickets.Update(ctx, tenantID, t); err != nil {
		return nil, err
	}

	evType := domain.EventStatusChanged
	if domain.IsReopen(from, to) {
		evType = domain.EventReopened
	}
	uc.addEvent(ctx, t, actor, evType, string(from), string(to), note)

	if t.RequesterID != actor.UserID {
		uc.notify(ctx, t, &t.RequesterID, "تغییر وضعیت تیکت",
			fmt.Sprintf("تیکت #%d به «%s» تغییر کرد", t.TicketNumber, statusFa(to)))
	}
	return t, nil
}

// ── ارجاع و تخصیص ────────────────────────────────────────────────

// Assign تیکت را به یک کارشناس (و اختیاراً واحد) می‌سپارد.
// همین متد «ارجاع» را هم پوشش می‌دهد: تفاوت فقط در ثبت رویداد است.
func (uc *TicketUseCase) Assign(ctx context.Context, tenantID, ticketID uuid.UUID, assigneeID, departmentID *uuid.UUID, note string, actor Actor) (*domain.Ticket, error) {
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}
	if t.Status == domain.StatusClosed {
		return nil, apperror.New("TICKET_CLOSED", "تیکت بسته قابل ارجاع نیست", 409)
	}

	fromAssignee := t.AssigneeName
	fromDept := t.DepartmentName
	isReferral := departmentID != nil && (t.DepartmentID == nil || *departmentID != *t.DepartmentID)

	if departmentID != nil {
		t.DepartmentID = departmentID
	}
	t.AssigneeID = assigneeID
	if t.Status == domain.StatusNew {
		t.Status = domain.StatusOpen
	}
	t.LastActivityAt = time.Now()

	if err := uc.tickets.Update(ctx, tenantID, t); err != nil {
		return nil, err
	}

	// کارشناس جدید باید در فهرست شرکت‌کنندگان باشد وگرنه تیکت خصوصی را نمی‌بیند
	if assigneeID != nil {
		_ = uc.participants.Add(ctx, &domain.Participant{
			TenantID: tenantID, TicketID: ticketID, UserID: *assigneeID, Role: domain.RoleAssignee,
		})
	}

	updated, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}

	evType := domain.EventAssigned
	from, to := fromAssignee, updated.AssigneeName
	if isReferral {
		evType = domain.EventReferred
		from, to = fromDept, updated.DepartmentName
	}
	uc.addEvent(ctx, updated, actor, evType, from, to, note)

	if assigneeID != nil && *assigneeID != actor.UserID {
		uc.notify(ctx, updated, assigneeID, "ارجاع تیکت",
			fmt.Sprintf("تیکت #%d به شما ارجاع شد", updated.TicketNumber))
	}
	return updated, nil
}

// ── به‌روزرسانی و متفرقه ─────────────────────────────────────────

func (uc *TicketUseCase) Update(ctx context.Context, tenantID, ticketID uuid.UUID, in domain.UpdateTicketInput, actor Actor) (*domain.Ticket, error) {
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}

	priorityChanged := false
	if in.Subject != nil && strings.TrimSpace(*in.Subject) != "" {
		t.Subject = strings.TrimSpace(*in.Subject)
	}
	if in.Priority != nil && *in.Priority != t.Priority {
		oldPrio := t.Priority
		t.Priority = *in.Priority
		priorityChanged = true
		uc.addEvent(ctx, t, actor, domain.EventPriorityChange, string(oldPrio), string(t.Priority), "")
	}
	if in.CategoryID != nil {
		t.CategoryID = in.CategoryID
	}
	if in.DepartmentID != nil {
		t.DepartmentID = in.DepartmentID
	}
	if in.RelatedType != nil {
		t.RelatedType = *in.RelatedType
	}
	if in.RelatedID != nil {
		t.RelatedID = in.RelatedID
	}
	if in.RelatedLabel != nil {
		t.RelatedLabel = *in.RelatedLabel
	}
	if in.RelatedType != nil || in.RelatedID != nil {
		uc.addEvent(ctx, t, actor, domain.EventRelatedLinked, "", t.RelatedLabel, "")
	}

	// اولویت که عوض شود، سررسید SLA باید دوباره حساب شود — وگرنه تیکتی که
	// «فوری» شده همچنان مهلت عادی دارد.
	if priorityChanged && !t.Status.IsTerminal() {
		uc.applySLA(ctx, t, t.CreatedAt)
	}
	t.LastActivityAt = time.Now()

	if err := uc.tickets.Update(ctx, tenantID, t); err != nil {
		return nil, err
	}
	return uc.tickets.GetByID(ctx, tenantID, ticketID)
}

// AddParticipant پایه‌ی «ارتباط کنترل‌شده»: افزودن آگاهانه‌ی یک همکار به گفتگو.
func (uc *TicketUseCase) AddParticipant(ctx context.Context, tenantID, ticketID, userID uuid.UUID, actor Actor) error {
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return err
	}
	if err := uc.participants.Add(ctx, &domain.Participant{
		TenantID: tenantID, TicketID: ticketID, UserID: userID, Role: domain.RoleWatcher,
	}); err != nil {
		return err
	}
	uc.addEvent(ctx, t, actor, domain.EventParticipantAdd, "", userID.String(), "")
	uc.notify(ctx, t, &userID, "افزوده شدن به تیکت",
		fmt.Sprintf("شما به تیکت #%d اضافه شدید", t.TicketNumber))
	return nil
}

func (uc *TicketUseCase) RemoveParticipant(ctx context.Context, tenantID, ticketID, userID uuid.UUID, actor Actor) error {
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return err
	}
	return uc.participants.Remove(ctx, tenantID, ticketID, userID)
}

// Rate رضایت‌سنجی؛ فقط درخواست‌دهنده و فقط پس از حل/بسته‌شدن.
func (uc *TicketUseCase) Rate(ctx context.Context, tenantID, ticketID uuid.UUID, rating int, comment string, actor Actor) (*domain.Ticket, error) {
	if rating < 1 || rating > 5 {
		return nil, apperror.New("INVALID_RATING", "امتیاز باید بین ۱ تا ۵ باشد", 422)
	}
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	if t.RequesterID != actor.UserID {
		return nil, apperror.New("RATING_FORBIDDEN", "فقط ثبت‌کننده‌ی تیکت می‌تواند امتیاز بدهد", 403)
	}
	if !t.Status.IsTerminal() {
		return nil, apperror.New("RATING_TOO_EARLY", "پس از حل یا بسته‌شدن تیکت می‌توانید امتیاز بدهید", 409)
	}
	t.Rating = &rating
	t.RatingComment = strings.TrimSpace(comment)
	if err := uc.tickets.Update(ctx, tenantID, t); err != nil {
		return nil, err
	}
	uc.addEvent(ctx, t, actor, domain.EventRated, "", fmt.Sprintf("%d", rating), t.RatingComment)
	return t, nil
}

func (uc *TicketUseCase) Delete(ctx context.Context, tenantID, ticketID uuid.UUID) error {
	return uc.tickets.Delete(ctx, tenantID, ticketID)
}

// ── گزارش ────────────────────────────────────────────────────────

func (uc *TicketUseCase) Stats(ctx context.Context, tenantID uuid.UUID, from, to *time.Time) (*domain.Stats, error) {
	return uc.tickets.Stats(ctx, tenantID, from, to)
}

func (uc *TicketUseCase) AgentStats(ctx context.Context, tenantID uuid.UUID, from, to *time.Time) ([]domain.AgentStat, error) {
	return uc.tickets.AgentStats(ctx, tenantID, from, to)
}

func (uc *TicketUseCase) CountOpenForUser(ctx context.Context, tenantID, userID uuid.UUID) (int, error) {
	return uc.tickets.CountOpenForUser(ctx, tenantID, userID)
}

// ── صف پشتیبانی سامانه (پنل ادمین) ───────────────────────────────

func (uc *TicketUseCase) ListPlatform(ctx context.Context, f domain.ListFilter) ([]domain.Ticket, int, error) {
	return uc.tickets.ListPlatform(ctx, f)
}

func (uc *TicketUseCase) GetPlatform(ctx context.Context, id uuid.UUID) (*domain.Ticket, error) {
	t, err := uc.tickets.GetByIDAnyTenant(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Scope != domain.ScopePlatform {
		return nil, apperror.ErrForbidden
	}
	return t, nil
}

// ── کمکی‌ها ──────────────────────────────────────────────────────

// addEvent تاریخچه را می‌نویسد. شکست آن نباید عملیات اصلی را برگرداند،
// ولی سکوت هم نمی‌کنیم چون تاریخچه برای حسابرسی مهم است.
func (uc *TicketUseCase) addEvent(ctx context.Context, t *domain.Ticket, actor Actor, evType, from, to, note string) {
	e := &domain.Event{
		TenantID: t.TenantID, TicketID: t.ID, ActorKind: actor.Kind,
		EventType: evType, FromValue: from, ToValue: to, Note: note,
	}
	if actor.Kind == domain.ActorPlatformAdmin {
		e.ActorAdminID = actor.AdminID
	} else if actor.UserID != uuid.Nil {
		uid := actor.UserID
		e.ActorID = &uid
	}
	if err := uc.events.Add(ctx, e); err != nil {
		slog.Warn("ticketing: ثبت رویداد ناموفق بود", "ticket", t.ID, "event", evType, "err", err)
	}
}

func (uc *TicketUseCase) notify(ctx context.Context, t *domain.Ticket, userID *uuid.UUID, title, message string) {
	if uc.notifier == nil || userID == nil || *userID == uuid.Nil {
		return
	}
	url := fmt.Sprintf("/tenants/%s/ticketing/tickets/%s", t.TenantID, t.ID)
	if err := uc.notifier.NotifyUser(ctx, t.TenantID, *userID, title, message, url); err != nil {
		slog.Warn("ticketing: ارسال اعلان ناموفق بود", "ticket", t.ID, "err", err)
	}
}

func statusFa(s domain.Status) string {
	switch s {
	case domain.StatusNew:
		return "جدید"
	case domain.StatusOpen:
		return "در حال بررسی"
	case domain.StatusPendingRequester:
		return "منتظر پاسخ شما"
	case domain.StatusAnswered:
		return "پاسخ داده شده"
	case domain.StatusResolved:
		return "حل شده"
	case domain.StatusClosed:
		return "بسته"
	default:
		return string(s)
	}
}
