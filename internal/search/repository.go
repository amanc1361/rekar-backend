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
	Type     string `json:"type"`     // customer | supplier | product | sales_invoice | purchase_invoice | journal | treasury_tx | cheque | account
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

// Search — همه‌ی موجودیت‌ها را به‌صورت موازی جستجو می‌کند
func (r *Repository) Search(ctx context.Context, tenantID uuid.UUID, query string) ([]SearchHit, error) {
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

	run := func(fn func() []SearchHit) {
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
	run(func() []SearchHit {
		return r.queryHits(ctx, "party",
			`SELECT id, name, COALESCE(mobile, phone, code) FROM parties
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR mobile ILIKE $2 OR phone ILIKE $2 OR national_id ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// کالاها
	run(func() []SearchHit {
		return r.queryHits(ctx, "product",
			`SELECT id, name, code FROM products
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR barcode ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// حساب‌ها (کدینگ)
	run(func() []SearchHit {
		return r.queryHits(ctx, "account",
			`SELECT id, name, code FROM ledger_accounts
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2)
			 ORDER BY code LIMIT $3`, tenantID, like)
	})
	// فاکتورهای فروش فروشگاه (شماره، شرح، نام یا کد طرف حساب)
	run(func() []SearchHit {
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
	run(func() []SearchHit {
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
	run(func() []SearchHit {
		return r.queryHits(ctx, "journal",
			`SELECT id, 'سند #'||document_number, COALESCE(description,'')
			 FROM journal_entries
			 WHERE tenant_id=$1 AND (document_number::text ILIKE $2 OR description ILIKE $2)
			 ORDER BY document_number DESC LIMIT $3`, tenantID, like)
	})
	// تراکنش‌های خزانه
	run(func() []SearchHit {
		return r.queryHits(ctx, "treasury_tx",
			`SELECT id, 'تراکنش #'||transaction_number,
			        COALESCE(description,'') || ' — ' || COALESCE(amount::text,'0')
			 FROM treasury_transactions
			 WHERE tenant_id=$1 AND (transaction_number::text ILIKE $2 OR description ILIKE $2)
			 ORDER BY transaction_number DESC LIMIT $3`, tenantID, like)
	})
	// چک‌ها
	run(func() []SearchHit {
		return r.queryHits(ctx, "cheque",
			`SELECT id, 'چک '||COALESCE(cheque_number,''),
			        COALESCE(description,'') || ' — ' || COALESCE(amount::text,'0')
			 FROM cheques
			 WHERE tenant_id=$1 AND (cheque_number ILIKE $2 OR description ILIKE $2)
			 ORDER BY created_at DESC LIMIT $3`, tenantID, like)
	})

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
