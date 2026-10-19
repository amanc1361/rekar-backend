// Package salesreports — گزارش‌های فروش، خرید و خدمات فروشگاه (فقط خواندنی).
//
// منابع داده‌ی مشترک (هر گزارش فقط ستون‌ها و گروه‌بندی خودش را تعریف می‌کند؛ منطق داده تکرار نمی‌شود):
//   - ردیف کالای فروش / برگشت از فروش / خرید / برگشت از خرید (Store) با مقدار به واحد اصلی (تبدیل موجود product_units)
//   - ردیف خدمت فروش با کارکن انجام‌دهنده و سهم Snapshot
//   - بهای واقعی (فقط گزارش‌های سود/زیان): بهای حرکت همان ردیف در سند انبار قطعی فروش/برگشت، با همان قاعده‌ی پیوند ردیف
//     که برگشت از فروش با آن بهای اصلی را پیدا می‌کند (جایگاه ردیف کالا در گروه انبارش). حسابداری منبع بها نیست.
//
// همه‌ی منابع: $1 = شرکت، $2..$3 = بازه‌ی تاریخ سند.
package salesreports

// saleGoods — ردیف‌های کالای فاکتور فروش در بازه؛ withCost ← بهای واقعی ردیف از Inventory (NULL = هنوز قطعی/قابل حل نیست)
func saleGoods(withCost bool) string {
	cost := ""
	costCol := ""
	if withCost {
		costCol = ", c.cost"
		cost = `
		LEFT JOIN LATERAL (
		  SELECT il.total_cost AS cost FROM sale_invoice_issues s
		    JOIN inventory_transactions t ON t.id = s.transaction_id AND t.status = 'finalized'
		    JOIN inventory_transaction_lines il ON il.transaction_id = t.id AND il.line_no = l.wh_pos AND il.variant_id = l.variant_id
		   WHERE s.invoice_id = l.invoice_id AND s.warehouse_id = l.warehouse_id) c ON TRUE`
	}
	return `
		SELECT l.id AS line_id, i.id AS invoice_id, i.invoice_number, i.invoice_date AS date, i.party_id, p.code AS party_code, p.name AS party_name,
		       p.party_type, l.variant_id, vc.code AS product_code, vc.name AS product_name, COALESCE(vc.label, '') AS variant_label,
		       COALESCE(vc.base_unit, '') AS base_unit, vc.category_id, l.warehouse_id, COALESCE(w.name, '') AS warehouse_name,
		       l.quantity, l.unit_name, l.unit_price, l.discount_amount, l.net_amount, l.quantity * COALESCE(pu.conversion_factor, 1) AS base_qty,
		       l.length, l.width` + costCol + `
		  FROM (SELECT l.*, row_number() OVER (PARTITION BY l.invoice_id, l.warehouse_id ORDER BY l.line_no) AS wh_pos
		          FROM sale_invoice_lines l JOIN sale_invoices i0 ON i0.id = l.invoice_id
		         WHERE i0.tenant_id = $1 AND i0.invoice_date BETWEEN $2 AND $3 AND l.line_type = 'goods') l
		  JOIN sale_invoices i ON i.id = l.invoice_id
		  JOIN parties p ON p.id = i.party_id
		  JOIN variant_catalog vc ON vc.variant_id = l.variant_id
		  LEFT JOIN warehouses w ON w.id = l.warehouse_id
		  LEFT JOIN product_units pu ON pu.product_id = vc.product_id AND pu.unit_id = l.unit_id` + cost
}

// saleReturnGoods — ردیف‌های برگشت از فروش در بازه (تاریخ برگشت)؛ withCost ← بهای بازگشتی واقعی (همان بهای خروج اصلی)
func saleReturnGoods(withCost bool) string {
	cost, costCol := "", ""
	if withCost {
		costCol = ", c.cost"
		cost = `
		LEFT JOIN LATERAL (
		  SELECT il.total_cost AS cost FROM sale_return_stock s
		    JOIN inventory_transactions t ON t.id = s.transaction_id AND t.status = 'finalized'
		    JOIN inventory_transaction_lines il ON il.transaction_id = t.id AND il.line_no = l.wh_pos AND il.variant_id = l.variant_id
		   WHERE s.invoice_id = l.return_id AND s.warehouse_id = l.warehouse_id) c ON TRUE`
	}
	return `
		SELECT l.id AS line_id, l.original_line_id, r.id AS return_id, r.return_number, r.return_date AS date, r.party_id, rp.party_type, l.variant_id, vc.category_id,
		       l.warehouse_id, l.net_amount, l.quantity * COALESCE(pu.conversion_factor, 1) AS base_qty` + costCol + `
		  FROM (SELECT l.*, row_number() OVER (PARTITION BY l.return_id, l.warehouse_id ORDER BY l.line_no) AS wh_pos
		          FROM sale_return_lines l JOIN sale_returns r0 ON r0.id = l.return_id
		         WHERE r0.tenant_id = $1 AND r0.return_date BETWEEN $2 AND $3) l
		  JOIN sale_returns r ON r.id = l.return_id
		  JOIN parties rp ON rp.id = r.party_id
		  JOIN variant_catalog vc ON vc.variant_id = l.variant_id
		  LEFT JOIN product_units pu ON pu.product_id = vc.product_id AND pu.unit_id = l.unit_id` + cost
}

// purchaseGoods — ردیف‌های کالای فاکتور خرید در بازه
const purchaseGoods = `
		SELECT l.id AS line_id, i.id AS invoice_id, i.invoice_number, COALESCE(i.supplier_invoice_number, '') AS supplier_invoice_number,
		       i.invoice_date AS date, i.party_id, p.code AS party_code, p.name AS party_name, p.party_type, l.variant_id,
		       vc.code AS product_code, vc.name AS product_name, COALESCE(vc.label, '') AS variant_label, COALESCE(vc.base_unit, '') AS base_unit,
		       vc.category_id, l.warehouse_id, COALESCE(w.name, '') AS warehouse_name, l.quantity, l.unit_name, l.unit_price, l.discount_amount,
		       l.net_amount, l.quantity * COALESCE(pu.conversion_factor, 1) AS base_qty
		  FROM purchase_invoices i
		  JOIN purchase_invoice_lines l ON l.invoice_id = i.id AND l.line_type = 'goods'
		  JOIN parties p ON p.id = i.party_id
		  JOIN variant_catalog vc ON vc.variant_id = l.variant_id
		  LEFT JOIN warehouses w ON w.id = l.warehouse_id
		  LEFT JOIN product_units pu ON pu.product_id = vc.product_id AND pu.unit_id = l.unit_id
		 WHERE i.tenant_id = $1 AND i.invoice_date BETWEEN $2 AND $3`

// purchaseReturnGoods — ردیف‌های برگشت از خرید در بازه (تاریخ برگشت)
const purchaseReturnGoods = `
		SELECT l.id AS line_id, r.id AS return_id, r.return_date AS date, r.party_id, rp.party_type, l.variant_id, vc.category_id, l.warehouse_id, l.net_amount,
		       l.quantity * COALESCE(pu.conversion_factor, 1) AS base_qty
		  FROM purchase_returns r
		  JOIN purchase_return_lines l ON l.return_id = r.id
		  JOIN parties rp ON rp.id = r.party_id
		  JOIN variant_catalog vc ON vc.variant_id = l.variant_id
		  LEFT JOIN product_units pu ON pu.product_id = vc.product_id AND pu.unit_id = l.unit_id
		 WHERE r.tenant_id = $1 AND r.return_date BETWEEN $2 AND $3`

// serviceLines — ردیف‌های خدمت فاکتور فروش در بازه با کارکن انجام‌دهنده و سهم (خدمت برگشت‌پذیر نیست)
const serviceLines = `
		SELECT l.id AS line_id, i.id AS invoice_id, i.invoice_number, i.invoice_date AS date, i.party_id, p.code AS party_code, p.name AS party_name,
		       p.party_type, l.service_id, COALESCE(s.code, l.item_code) AS service_code, COALESCE(s.description, l.item_name) AS service_name,
		       l.quantity, l.unit_name, l.unit_price, l.gross_amount, l.discount_amount, l.net_amount,
		       l.performed_by_party_id AS employee_id, COALESCE(e.code, '') AS employee_code, COALESCE(e.name, '') AS employee_name,
		       COALESCE(l.employee_share_type, '') AS share_type, l.employee_share_percent AS share_percent, l.employee_share_amount AS share_amount
		  FROM sale_invoices i
		  JOIN sale_invoice_lines l ON l.invoice_id = i.id AND l.line_type = 'service'
		  JOIN parties p ON p.id = i.party_id
		  LEFT JOIN services s ON s.id = l.service_id
		  LEFT JOIN parties e ON e.id = l.performed_by_party_id
		 WHERE i.tenant_id = $1 AND i.invoice_date BETWEEN $2 AND $3`
