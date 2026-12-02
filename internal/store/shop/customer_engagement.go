package shop

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Feedback struct {
	ID            uuid.UUID `json:"id"`
	ProductID     uuid.UUID `json:"product_id"`
	ProductTitle  string    `json:"product_title"`
	Author        string    `json:"author"`
	Kind          string    `json:"kind"`
	Rating        *int      `json:"rating"`
	Body          string    `json:"body"`
	VerifiedBuyer bool      `json:"verified_buyer"`
	Status        string    `json:"status"`
	Reply         string    `json:"reply"`
	CreatedAt     time.Time `json:"created_at"`
}
type FeedbackInput struct {
	ProductID uuid.UUID `json:"product_id"`
	Kind      string    `json:"kind"`
	Rating    *int      `json:"rating"`
	Body      string    `json:"body"`
}

const feedbackCols = `f.id,f.product_id,p.name,f.author,f.kind,f.rating,f.body,f.verified_buyer,f.status,f.reply,f.created_at`

func scanFeedback(row pgx.Row) (*Feedback, error) {
	var f Feedback
	err := row.Scan(&f.ID, &f.ProductID, &f.ProductTitle, &f.Author, &f.Kind, &f.Rating, &f.Body, &f.VerifiedBuyer, &f.Status, &f.Reply, &f.CreatedAt)
	return &f, err
}
func (s *Service) Feedback(ctx context.Context, sub string, product uuid.UUID) ([]Feedback, error) {
	tenant, _, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	if _, err = s.Product(ctx, sub, product); err != nil {
		return nil, err
	}
	return s.feedbackList(ctx, tenant, product, "approved")
}
func (s *Service) feedbackList(ctx context.Context, tenant, product uuid.UUID, status string) ([]Feedback, error) {
	rows, err := s.db.Query(ctx, `SELECT `+feedbackCols+` FROM storefront_feedback f JOIN products p ON p.id=f.product_id WHERE f.tenant_id=$1 AND ($2::uuid='00000000-0000-0000-0000-000000000000' OR f.product_id=$2) AND ($3='' OR f.status=$3) ORDER BY f.created_at DESC LIMIT 200`, tenant, product, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Feedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}
func (s *Service) CreateFeedback(ctx context.Context, sub, secret string, in FeedbackInput) (*Feedback, error) {
	mobile, err := s.customerSession(ctx, sub, secret)
	if err != nil {
		return nil, err
	}
	tenant, _, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	if _, err = s.Product(ctx, sub, in.ProductID); err != nil {
		return nil, err
	}
	in.Body = strings.TrimSpace(in.Body)
	if len([]rune(in.Body)) < 5 || len([]rune(in.Body)) > 2000 || (in.Kind != "question" && in.Kind != "review") || (in.Kind == "review" && (in.Rating == nil || *in.Rating < 1 || *in.Rating > 5)) {
		return nil, rule("FEEDBACK_INVALID", "متن باید بین ۵ تا ۲۰۰۰ نویسه و امتیاز بین ۱ تا ۵ باشد")
	}
	if in.Kind == "question" {
		in.Rating = nil
	}
	var verified bool
	err = s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM shop_orders o JOIN shop_order_lines l ON l.order_id=o.id JOIN product_variants v ON v.id=l.variant_id WHERE o.tenant_id=$1 AND o.mobile=$2 AND o.invoice_id IS NOT NULL AND o.status IN ('shipped','delivered','returned','refunded') AND v.product_id=$3)`, tenant, mobile, in.ProductID).Scan(&verified)
	if err != nil {
		return nil, err
	}
	if in.Kind == "review" && !verified {
		return nil, rule("REVIEW_BUYER", "ثبت نظر و امتیاز فقط برای خریدار این کالا ممکن است")
	}
	profile, err := s.CustomerProfile(ctx, sub, secret)
	if err != nil {
		return nil, err
	}
	author := profile.CustomerName
	if author == "" {
		author = "مشتری فروشگاه"
	}
	runes := []rune(author)
	if len(runes) > 100 {
		author = string(runes[:100])
	}
	// A transaction-scoped lock also enforces the per-customer daily quota across devices.
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, tenant.String()+mobile+"feedback"); err != nil {
		return nil, err
	}
	var count int
	err = tx.QueryRow(ctx, `SELECT COUNT(*) FROM storefront_feedback WHERE tenant_id=$1 AND mobile=$2 AND created_at>NOW()-INTERVAL '1 day'`, tenant, mobile).Scan(&count)
	if err != nil {
		return nil, err
	}
	if count >= 10 {
		return nil, rule("FEEDBACK_LIMIT", "سقف ثبت روزانه تکمیل شده است")
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO storefront_feedback(tenant_id,product_id,mobile,author,kind,rating,body,verified_buyer) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING id`, tenant, in.ProductID, mobile, author, in.Kind, in.Rating, in.Body, verified).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, rule("REVIEW_EXISTS", "قبلاً برای این کالا نظر ثبت کرده‌اید")
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return scanFeedback(s.db.QueryRow(ctx, `SELECT `+feedbackCols+` FROM storefront_feedback f JOIN products p ON p.id=f.product_id WHERE f.id=$1`, id))
}
func (s *Service) ModerateFeedback(ctx context.Context, tenant, user, id uuid.UUID, status, reply string) (*Feedback, error) {
	if status != "pending" && status != "approved" && status != "rejected" {
		return nil, rule("FEEDBACK_STATUS", "وضعیت معتبر نیست")
	}
	reply = strings.TrimSpace(reply)
	if len([]rune(reply)) > 2000 {
		return nil, rule("FEEDBACK_REPLY", "پاسخ بیش از حد طولانی است")
	}
	cmd, err := s.db.Exec(ctx, `UPDATE storefront_feedback SET status=$4,reply=$5,reviewed_by=$3 WHERE tenant_id=$1 AND id=$2`, tenant, id, user, status, reply)
	if err != nil {
		return nil, err
	}
	if cmd.RowsAffected() == 0 {
		return nil, apperror.New("NOT_FOUND", "نظر یافت نشد", 404)
	}
	return scanFeedback(s.db.QueryRow(ctx, `SELECT `+feedbackCols+` FROM storefront_feedback f JOIN products p ON p.id=f.product_id WHERE f.id=$1 AND f.tenant_id=$2`, id, tenant))
}
func (s *Service) SubscribeStock(ctx context.Context, sub, secret string, product uuid.UUID, consent bool) error {
	mobile, err := s.customerSession(ctx, sub, secret)
	if err != nil {
		return err
	}
	tenant, _, err := s.shopTenant(ctx, sub)
	if err != nil {
		return err
	}
	if !consent {
		_, err = s.db.Exec(ctx, `DELETE FROM storefront_stock_subscriptions WHERE tenant_id=$1 AND product_id=$2 AND mobile=$3`, tenant, product, mobile)
		return err
	}
	p, err := s.Product(ctx, sub, product)
	if err != nil {
		return err
	}
	for _, v := range p.Variants {
		if v.Available.IsPositive() && v.Price != nil && v.Price.IsPositive() {
			return rule("STOCK_AVAILABLE", "این کالا اکنون قابل خرید است")
		}
	}
	_, err = s.db.Exec(ctx, `INSERT INTO storefront_stock_subscriptions(tenant_id,product_id,mobile) VALUES($1,$2,$3) ON CONFLICT(tenant_id,product_id,mobile) DO UPDATE SET consented_at=CASE WHEN storefront_stock_subscriptions.notified_at IS NOT NULL THEN NOW() ELSE storefront_stock_subscriptions.consented_at END,notified_at=NULL`, tenant, product, mobile)
	return err
}

type AnalyticsInput struct {
	ID        uuid.UUID  `json:"id"`
	VisitorID uuid.UUID  `json:"visitor_id"`
	EventType string     `json:"event_type"`
	ProductID *uuid.UUID `json:"product_id"`
	Consent   bool       `json:"consent"`
}

func (s *Service) TrackAnalytics(ctx context.Context, sub string, in AnalyticsInput) error {
	tenant, _, err := s.shopTenant(ctx, sub)
	if err != nil {
		return err
	}
	if !in.Consent {
		return nil
	}
	if in.ID == uuid.Nil || in.VisitorID == uuid.Nil || (in.EventType != "view" && in.EventType != "add_cart" && in.EventType != "checkout") {
		return rule("ANALYTICS_EVENT", "رویداد معتبر نیست")
	}
	if in.ProductID != nil {
		if _, err := s.Product(ctx, sub, *in.ProductID); err != nil {
			return err
		}
	}
	_, err = s.db.Exec(ctx, `INSERT INTO storefront_analytics_events(id,tenant_id,visitor_id,event_type,product_id)
 SELECT $1,$2,$3,$4,$5 WHERE EXISTS(SELECT 1 FROM storefront_growth_settings WHERE tenant_id=$2 AND analytics_enabled)
 AND (SELECT COUNT(*) FROM storefront_analytics_events WHERE tenant_id=$2 AND visitor_id=$3 AND created_at>NOW()-INTERVAL '1 day')<500 ON CONFLICT DO NOTHING`, in.ID, tenant, in.VisitorID, in.EventType, in.ProductID)
	return err
}
func (s *Service) GrowthStats(ctx context.Context, tenant uuid.UUID, days int) (map[string]any, error) {
	if days < 1 || days > 90 {
		days = 30
	}
	out := map[string]any{"days": days}
	var views, adds, checkouts, orders, paid, failed int
	var revenue string
	err := s.db.QueryRow(ctx, `SELECT COUNT(DISTINCT visitor_id) FILTER(WHERE event_type='view'),COUNT(DISTINCT visitor_id) FILTER(WHERE event_type='add_cart'),COUNT(DISTINCT visitor_id) FILTER(WHERE event_type='checkout') FROM storefront_analytics_events WHERE tenant_id=$1 AND created_at>=NOW()-$2*INTERVAL '1 day'`, tenant, days).Scan(&views, &adds, &checkouts)
	if err != nil {
		return nil, err
	}
	err = s.db.QueryRow(ctx, `SELECT COUNT(*),COUNT(*) FILTER(WHERE status IN ('paid','processing','shipped','delivered','returned','refunded') AND invoice_id IS NOT NULL),COALESCE(SUM(total-COALESCE((SELECT SUM(cr.refund_amount) FROM storefront_return_requests cr WHERE cr.order_id=shop_orders.id AND cr.refund_id IS NOT NULL),CASE WHEN refund_status='completed' THEN refund_amount ELSE 0 END)) FILTER(WHERE invoice_id IS NOT NULL),0)::text FROM shop_orders WHERE tenant_id=$1 AND created_at>=NOW()-$2*INTERVAL '1 day'`, tenant, days).Scan(&orders, &paid, &revenue)
	if err != nil {
		return nil, err
	}
	err = s.db.QueryRow(ctx, `SELECT COUNT(*) FROM storefront_message_jobs WHERE tenant_id=$1 AND status='failed'`, tenant).Scan(&failed)
	if err != nil {
		return nil, err
	}
	out["visitors"] = views
	out["add_to_cart"] = adds
	out["checkouts"] = checkouts
	out["orders"] = orders
	out["fulfilled_orders"] = paid
	out["net_sales"] = revenue
	out["failed_messages"] = failed
	return out, nil
}
