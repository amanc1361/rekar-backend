package shop

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOrderReconcilerLinksCompletedReturnAndRefund(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var user, tenant, fy, detail, party, warehouse, unit, product, variant uuid.UUID
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	mustScan := func(row interface{ Scan(...any) error }, dest ...any) {
		t.Helper()
		if err := row.Scan(dest...); err != nil {
			t.Fatal(err)
		}
	}
	mustScan(db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,'reconciler test','x') RETURNING id`, phone), &user)
	mustScan(db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('reconciler',$1,$2) RETURNING id`, "rec"+uuid.NewString()[:8], user), &tenant)
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenant)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, user)
	})
	mustScan(db.QueryRow(ctx, `INSERT INTO fiscal_years(tenant_id,name,start_date,end_date) VALUES($1,'test','2026-03-21','2027-03-20') RETURNING id`, tenant), &fy)
	mustScan(db.QueryRow(ctx, `INSERT INTO tafsili_accounts(tenant_id,type_id,code,name) VALUES($1,11,'1199001','customer') RETURNING id`, tenant), &detail)
	mustScan(db.QueryRow(ctx, `INSERT INTO parties(tenant_id,code,name,party_type,accounting_detail_id) VALUES($1,'P1','customer','buyer_seller',$2) RETURNING id`, tenant, detail), &party)
	mustScan(db.QueryRow(ctx, `INSERT INTO warehouses(tenant_id,code,name,is_default) VALUES($1,'W1','main',true) RETURNING id`, tenant), &warehouse)
	mustScan(db.QueryRow(ctx, `SELECT id FROM units WHERE tenant_id=$1 ORDER BY created_at LIMIT 1`, tenant), &unit)
	mustScan(db.QueryRow(ctx, `INSERT INTO products(tenant_id,code,name,product_type,base_unit_id,structure_type,tracking_type,is_active)
		VALUES($1,'G1','goods','goods',$2,'simple','none',true) RETURNING id`, tenant, unit), &product)
	mustScan(db.QueryRow(ctx, `INSERT INTO product_variants(tenant_id,product_id,is_default,is_active) VALUES($1,$2,true,true) RETURNING id`, tenant, product), &variant)

	var invoice, invoiceLine, order, saleReturn uuid.UUID
	mustScan(db.QueryRow(ctx, `INSERT INTO sale_invoices(tenant_id,fiscal_year_id,invoice_number,invoice_date,party_id,settlement_type,default_warehouse_id,
		gross_total,lines_net_total,final_amount,line_count) VALUES($1,$2,1,'2026-11-13',$3,'cash',$4,1000,1000,1000,1) RETURNING id`, tenant, fy, party, warehouse), &invoice)
	mustScan(db.QueryRow(ctx, `INSERT INTO sale_invoice_lines(invoice_id,line_no,line_type,variant_id,warehouse_id,unit_id,item_code,item_name,unit_name,
		quantity,unit_price,gross_amount,net_amount) VALUES($1,1,'goods',$2,$3,$4,'G1','goods','عدد',2,500,1000,1000) RETURNING id`, invoice, variant, warehouse, unit), &invoiceLine)
	mustScan(db.QueryRow(ctx, `INSERT INTO shop_orders(tenant_id,order_number,status,party_id,customer_name,mobile,payment_method,subtotal,total,invoice_id)
		VALUES($1,1,'delivered',$2,'customer','09120000000','online',1000,1000,$3) RETURNING id`, tenant, party, invoice), &order)
	mustScan(db.QueryRow(ctx, `INSERT INTO sale_returns(tenant_id,fiscal_year_id,return_number,return_date,original_invoice_id,party_id,
		gross_total,lines_net_total,final_amount,line_count) VALUES($1,$2,1,'2026-11-13',$3,$4,1000,1000,1000,1) RETURNING id`, tenant, fy, invoice, party), &saleReturn)
	if _, err := db.Exec(ctx, `INSERT INTO sale_return_lines(return_id,line_no,original_line_id,variant_id,warehouse_id,unit_id,item_code,item_name,unit_name,
		quantity,original_unit_price,unit_price,gross_amount,net_amount) VALUES($1,1,$2,$3,$4,$5,'G1','goods','عدد',2,500,500,1000,1000)`, saleReturn, invoiceLine, variant, warehouse, unit); err != nil {
		t.Fatal(err)
	}

	r := NewReconciler(NewService(db), time.Minute)
	if err := r.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	var linkedReturn uuid.UUID
	var status, refundStatus string
	var amount int64
	mustScan(db.QueryRow(ctx, `SELECT return_id,status,refund_status,refund_amount::bigint FROM shop_orders WHERE id=$1`, order), &linkedReturn, &status, &refundStatus, &amount)
	if linkedReturn != saleReturn || status != "returned" || refundStatus != "pending" || amount != 1000 {
		t.Fatalf("return reconciliation mismatch: return=%s status=%s refund=%s amount=%d", linkedReturn, status, refundStatus, amount)
	}

	var returnRequest uuid.UUID
	mustScan(db.QueryRow(ctx, `INSERT INTO storefront_return_requests(tenant_id,order_id,reason,status,reviewed_by)
		VALUES($1,$2,'درخواست مرجوعی بازیابی‌شونده','processing',$3) RETURNING id`, tenant, order, user), &returnRequest)
	if err := r.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	var requestStatus string
	var reviewedAt *time.Time
	mustScan(db.QueryRow(ctx, `SELECT status,reviewed_at FROM storefront_return_requests WHERE id=$1`, returnRequest), &requestStatus, &reviewedAt)
	if requestStatus != "approved" || reviewedAt == nil {
		t.Fatalf("return request reconciliation mismatch: status=%s reviewed_at=%v", requestStatus, reviewedAt)
	}

	var cash, refund uuid.UUID
	mustScan(db.QueryRow(ctx, `INSERT INTO tafsili_accounts(tenant_id,type_id,code,name) VALUES($1,12,'1199002','bank') RETURNING id`, tenant), &detail)
	mustScan(db.QueryRow(ctx, `INSERT INTO cash_accounts(tenant_id,kind,code,title,accounting_detail_id) VALUES($1,'bank','B1','bank',$2) RETURNING id`, tenant, detail), &cash)
	requestID := uuid.NewSHA1(order, []byte("shop-refund"))
	mustScan(db.QueryRow(ctx, `INSERT INTO treasury_vouchers(tenant_id,kind,voucher_number,voucher_date,party_id,total_amount,client_request_id)
		VALUES($1,'payment',1,'2026-11-13',$2,1000,$3) RETURNING id`, tenant, party, requestID), &refund)
	if _, err := db.Exec(ctx, `INSERT INTO treasury_voucher_lines(voucher_id,line_no,method,cash_account_id,amount,reference) VALUES($1,1,'bank',$2,1000,'REF-1')`, refund, cash); err != nil {
		t.Fatal(err)
	}
	// Unpaid pending refunds ahead of this order must not exhaust the repair budget.
	if _, err := db.Exec(ctx, `INSERT INTO shop_orders(tenant_id,order_number,status,customer_name,mobile,payment_method,subtotal,total,refund_status,updated_at)
		SELECT $1,100+n,'returned','waiting','09120000000','online',1000,1000,'pending',NOW()-INTERVAL '1 day'
		FROM generate_series(1,12) n`, tenant); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcileRefunds(ctx, 1); err != nil {
		t.Fatal(err)
	}
	var linkedRefund uuid.UUID
	mustScan(db.QueryRow(ctx, `SELECT refund_id,status,refund_status,refund_reference FROM shop_orders WHERE id=$1`, order), &linkedRefund, &status, &refundStatus, &phone)
	if linkedRefund != refund || status != "refunded" || refundStatus != "completed" || phone != "REF-1" {
		t.Fatalf("refund reconciliation mismatch: refund=%s status=%s refund_status=%s reference=%s", linkedRefund, status, refundStatus, phone)
	}
}
