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

	// مشتریان
	run(func() []SearchHit {
		return r.queryHits(ctx, "customer",
			`SELECT id, name, COALESCE(NULLIF(phone,''), code, '') FROM customers
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR phone ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// تأمین‌کنندگان
	run(func() []SearchHit {
		return r.queryHits(ctx, "supplier",
			`SELECT id, name, COALESCE(NULLIF(phone,''), code, '') FROM suppliers
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR phone ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// کالاها
	run(func() []SearchHit {
		return r.queryHits(ctx, "product",
			`SELECT id, name, COALESCE(NULLIF(code,''), sku, '') FROM products
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2 OR sku ILIKE $2 OR barcode ILIKE $2)
			 ORDER BY name LIMIT $3`, tenantID, like)
	})
	// حساب‌ها (کدینگ)
	run(func() []SearchHit {
		return r.queryHits(ctx, "account",
			`SELECT id, name, code FROM ledger_accounts
			 WHERE tenant_id=$1 AND (name ILIKE $2 OR code ILIKE $2)
			 ORDER BY code LIMIT $3`, tenantID, like)
	})
	// فاکتورهای فروش (نام مشتری یا شماره سند یا شرح)
	run(func() []SearchHit {
		return r.queryHits(ctx, "sales_invoice",
			`SELECT sd.id, 'فاکتور فروش #'||sd.document_number,
			        COALESCE(c.name,'') || ' — ' || COALESCE(sd.total_amount::text,'0')
			 FROM sales_documents sd
			 LEFT JOIN customers c ON c.id = sd.customer_id
			 WHERE sd.tenant_id=$1 AND (
			   sd.document_number::text ILIKE $2 OR sd.description ILIKE $2 OR c.name ILIKE $2
			 )
			 ORDER BY sd.document_number DESC LIMIT $3`, tenantID, like)
	})
	// فاکتورهای خرید
	run(func() []SearchHit {
		return r.queryHits(ctx, "purchase_invoice",
			`SELECT pd.id, 'فاکتور خرید #'||pd.document_number,
			        COALESCE(s.name,'') || ' — ' || COALESCE(pd.total_amount::text,'0')
			 FROM purchase_documents pd
			 LEFT JOIN suppliers s ON s.id = pd.supplier_id
			 WHERE pd.tenant_id=$1 AND (
			   pd.document_number::text ILIKE $2 OR pd.description ILIKE $2 OR s.name ILIKE $2
			 )
			 ORDER BY pd.document_number DESC LIMIT $3`, tenantID, like)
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
