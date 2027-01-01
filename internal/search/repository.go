package search

import (
	"context"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SearchHit — یک نتیجه‌ی جستجو از هر نوع موجودیت
type SearchHit struct {
	Type     string `json:"type"`     // customer | supplier | product | sales_invoice | purchase_invoice | journal | cheque_received | cheque_issued | account
	ID       string `json:"id"`       // شناسه (برای ساخت لینک)
	Title    string `json:"title"`    // عنوان اصلی (نام/شماره)
	Subtitle string `json:"subtitle"` // توضیح فرعی (کد/مبلغ/وضعیت)
}

// GlobalSearchResult — نتایج گروه‌بندی‌شده
type GlobalSearchResult struct {
	Hits []SearchHit `json:"hits"`
}

// Repository — جستجوی سراسری در همه‌ی موجودیت‌ها
type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

const perTypeLimit = 6

// Search — موجودیت‌های مجاز (allowed از مجوز خواندن هر موجودیت در handler)
// را به‌صورت موازی جستجو می‌کند؛ نوع بدون مجوز اصلاً کوئری نمی‌شود.
func (r *Repository) Search(ctx context.Context, tenantID uuid.UUID, query string, allowed map[string]bool) ([]SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchHit{}, nil
	}
	like := "%" + q + "%"

	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		all []SearchHit
	)

	run := func(typ string, fn func() []SearchHit) {
		if !allowed[typ] {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			hits := fn()
			if len(hits) > 0 {
				mu.Lock()
				all = append(all, hits...)
				mu.Unlock()
			}
		}()
	}

	// طرف حساب‌ها (Store)
	run("party", func() []SearchHit {
		return r.queryHits(ctx, "party",
			`SELECT id, name, COALESCE(mobile, phone, code) FROM parties
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR mobile ILIKE $2 OR phone ILIKE $2 OR national_id ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// کالاها
	run("product", func() []SearchHit {
		return r.queryHits(ctx, "product",
			`SELECT id, name, code FROM products
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR barcode ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// حساب‌ها (کدینگ)
	run("account", func() []SearchHit {
		return r.queryHits(ctx, "account",
			`SELECT id, name, code FROM ledger_accounts
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2)
			 ORDER BY code LIMIT $3`, tenantID, like)
	})
	// فاکتورهای فروش فروشگاه (شماره، شرح، نام یا کد طرف حساب)
	run("sales_invoice", func() []SearchHit {
		return r.queryHits(ctx, "sales_invoice",
			`SELECT si.id, 'فاکتور فروش #'||si.invoice_number,
			        COALESCE(c.name,'') || ' — ' || COALESCE(si.final_amount::text,'0')
			 FROM sale_invoices si
			 JOIN parties c ON c.id = si.party_id
			 WHERE si.tenant_id=$1 AND (
			   si.invoice_number::text ILIKE $2 OR si.description ILIKE $2 OR c.name ILIKE $2 OR c.code ILIKE $2
			 )
			 ORDER BY si.invoice_number DESC LIMIT $3`, tenantID, like)
	})
	// فاکتورهای خرید
	run("purchase_invoice", func() []SearchHit {
		return r.queryHits(ctx, "purchase_invoice",
			`SELECT pi.id, 'فاکتور خرید #'||pi.invoice_number,
			        COALESCE(s.name,'') || ' — ' || COALESCE(pi.final_amount::text,'0')
			 FROM purchase_invoices pi
			 JOIN parties s ON s.id = pi.party_id
			 WHERE pi.tenant_id=$1 AND (
			   pi.invoice_number::text ILIKE $2 OR pi.description ILIKE $2 OR s.name ILIKE $2 OR s.code ILIKE $2
			 )
			 ORDER BY pi.invoice_number DESC LIMIT $3`, tenantID, like)
	})
	// اسناد حسابداری
	run("journal", func() []SearchHit {
		return r.queryHits(ctx, "journal",
			`SELECT id, 'سند #'||document_number, COALESCE(description,'')
			 FROM journal_entries
			 WHERE tenant_id=$1 AND (document_number::text ILIKE $2 OR description ILIKE $2)
			 ORDER BY document_number DESC LIMIT $3`, tenantID, like)
	})
	// چک‌ها (خزانه‌داری): نوع cheque_received / cheque_issued برای مسیر صفحه‌ی چک
	for _, dir := range []string{"received", "issued"} {
		d := dir
		run("cheque_"+d, func() []SearchHit {
			return r.queryHits(ctx, "cheque_"+d,
				`SELECT c.id, 'چک '||c.cheque_number, p.name || ' — ' || c.amount::text
				 FROM treasury_cheques c JOIN parties p ON p.id = c.party_id
				 WHERE c.tenant_id=$1 AND c.direction = '`+d+`' AND (c.cheque_number ILIKE $2 OR c.sayad_id ILIKE $2 OR c.drawer_name ILIKE $2)
				 ORDER BY c.due_date DESC LIMIT $3`, tenantID, like)
		})
	}

	wg.Wait()
	return all, nil
}

// queryHits — یک کوئری سه‌ستونه (id, title, subtitle) را اجرا و به SearchHit تبدیل می‌کند
func (r *Repository) queryHits(ctx context.Context, typ, sql string, tenantID uuid.UUID, like string) []SearchHit {
	rows, err := r.db.Query(ctx, sql, tenantID, like, perTypeLimit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []SearchHit{}
	for rows.Next() {
		var id uuid.UUID
		var title, subtitle string
		if err := rows.Scan(&id, &title, &subtitle); err != nil {
			continue
		}
		out = append(out, SearchHit{
			Type:     typ,
			ID:       id.String(),
			Title:    strings.TrimSpace(title),
			Subtitle: strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(subtitle), "—")),
		})
	}
	return out
}
