package salesreports

// دسترسی‌ها (migration ۱۴۴)
const (
	PermSales    = "store:sales_report:read"
	PermPurchase = "store:purchase_report:read"
	PermService  = "store:service_report:read"
	PermProfit   = "store:profit_report:read"
)

var settlementOpts = []Option{{"cash", "نقدی"}, {"credit", "نسیه"}, {"mixed", "ترکیبی"}}
var yesNo = []Option{{"true", "دارد"}, {"false", "ندارد"}}

// src — منبع با پیش‌شرط فیلتر
func src(sql, pred string) string { return `SELECT * FROM (` + sql + `) s WHERE ` + pred }

var (
	cParty     = Col{Key: "party_name", Header: "طرف حساب", Kind: Text}
	cPartyCode = Col{Key: "party_code", Header: "کد شخص", Kind: Text}
	cDate      = Col{Key: "date", Header: "تاریخ", Kind: Date}
	cProdCode  = Col{Key: "product_code", Header: "کد کالا", Kind: Text}
	cProdName  = Col{Key: "product_name", Header: "نام کالا", Kind: Text}
	cLabel     = Col{Key: "variant_label", Header: "گونه", Kind: Text}
	cBaseUnit  = Col{Key: "base_unit", Header: "واحد", Kind: Text, NoFilter: true, NoSort: true}
	cWarehouse = Col{Key: "warehouse_name", Header: "انبار", Kind: Text}
	cQty       = Col{Key: "quantity", Header: "مقدار", Kind: Number}
	// ابعاد ردیف فروش با واحد سطحی (فقط نمایش؛ جمع و تجمیع بر اساس مقدار)
	cLength = Col{Key: "length", Header: "طول", Kind: Number}
	cWidth  = Col{Key: "width", Header: "عرض", Kind: Number}
	cUnit   = Col{Key: "unit_name", Header: "واحد", Kind: Text, NoFilter: true, NoSort: true}
	cFi     = Col{Key: "unit_price", Header: "فی", Kind: Number}
	cDisc   = Col{Key: "discount_amount", Header: "تخفیف", Kind: Number, Total: true}
	cNet    = Col{Key: "net_amount", Header: "مبلغ", Kind: Number, Total: true}
)

func num(key, header string, total bool) Col {
	return Col{Key: key, Header: header, Kind: Number, Total: total}
}

// ═══ فاکتورها (۱ و ۱۰) ═══

func invoiceList(table string, purchase bool) func(string) string {
	extra := ""
	if purchase {
		extra = ", COALESCE(i.supplier_invoice_number, '') AS supplier_invoice_number"
	}
	return func(pred string) string {
		return src(`SELECT i.id, i.invoice_number, i.invoice_date AS date, i.party_id, p.party_type, p.code AS party_code, p.name AS party_name`+extra+`,
			i.settlement_type, i.vat_enabled::text AS vat_enabled, i.gross_total, i.line_discount_total AS discount, i.additions_total, i.deductions_total,
			i.vat_total, i.final_amount
			FROM `+table+` i JOIN parties p ON p.id = i.party_id WHERE i.tenant_id = $1 AND i.invoice_date BETWEEN $2 AND $3`, pred)
	}
}

func invoiceCols(purchase bool) []Col {
	cols := []Col{{Key: "invoice_number", Header: "شماره فاکتور", Kind: Number}}
	if purchase {
		cols[0].Header = "شماره فاکتور خرید"
		cols = append(cols, Col{Key: "supplier_invoice_number", Header: "شماره فاکتور فروشنده", Kind: Text})
	}
	party := cParty
	if purchase {
		party.Header = "فروشنده"
	}
	return append(cols, cDate, cPartyCode, party,
		Col{Key: "settlement_type", Header: "نوع تسویه", Kind: Enum, Options: settlementOpts},
		Col{Key: "vat_enabled", Header: "مالیات بر ارزش افزوده", Kind: Enum, Options: yesNo},
		num("gross_total", "جمع ناخالص", true), num("discount", "تخفیف", true), num("additions_total", "اضافات", true),
		num("deductions_total", "کسورات", true), num("vat_total", "مالیات بر ارزش افزوده", true), num("final_amount", "مبلغ نهایی", true))
}

// ═══ کالا: فروش ═══

// soldByProduct — منبع مشترک «کالاهای فروخته‌شده» و «میزان فروش کالا» (فروش و برگشت هر کالا)
func soldByProduct(pred string) string {
	return `WITH g AS (` + src(saleGoods(false), pred) + `), r AS (` + src(saleReturnGoods(false), pred) + `)
		SELECT v.variant_id, v.code AS product_code, v.name AS product_name, COALESCE(v.label, '') AS variant_label, COALESCE(v.base_unit, '') AS base_unit,
		       COALESCE(gg.qty, 0) AS sold_qty, COALESCE(rr.qty, 0) AS return_qty, COALESCE(gg.qty, 0) - COALESCE(rr.qty, 0) AS net_qty,
		       COALESCE(gg.inv, 0) AS invoice_count, COALESCE(gg.amt, 0) AS sales_amount, COALESCE(rr.amt, 0) AS return_amount,
		       COALESCE(gg.amt, 0) - COALESCE(rr.amt, 0) AS net_sales
		  FROM (SELECT variant_id, count(DISTINCT invoice_id) AS inv, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM g GROUP BY variant_id) gg
		  FULL JOIN (SELECT variant_id, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM r GROUP BY variant_id) rr ON rr.variant_id = gg.variant_id
		  JOIN variant_catalog v ON v.variant_id = COALESCE(gg.variant_id, rr.variant_id)`
}

// saleLinesWithReturns — ردیف‌های فروش با برگشت‌های مرتبط به همان ردیف (کالاهای فروخته‌شده با جزئیات، خریداران با جزئیات)
func saleLinesWithReturns(pred string) string {
	return `SELECT s.*, COALESCE(rt.qty, 0) AS returned_qty, COALESCE(rt.amt, 0) AS returned_amount FROM (` + src(saleGoods(false), pred) + `) s
		LEFT JOIN (SELECT rl.original_line_id, SUM(rl.quantity) AS qty, SUM(rl.net_amount) AS amt FROM sale_return_lines rl
		             JOIN sale_returns r ON r.id = rl.return_id WHERE r.tenant_id = $1 GROUP BY rl.original_line_id) rt ON rt.original_line_id = s.line_id`
}

// buyers — خریداران کالا (خدمات وارد نمی‌شوند)
func buyers(pred string) string {
	return `WITH g AS (` + src(saleGoods(false), pred) + `), r AS (` + src(saleReturnGoods(false), pred) + `)
		SELECT p.id AS party_id, p.code AS party_code, p.name AS party_name, COALESCE(gg.inv, 0) AS invoice_count, COALESCE(gg.qty, 0) AS quantity,
		       COALESCE(gg.amt, 0) AS sales_amount, COALESCE(rr.amt, 0) AS return_amount, COALESCE(gg.amt, 0) - COALESCE(rr.amt, 0) AS net_amount
		  FROM (SELECT party_id, count(DISTINCT invoice_id) AS inv, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM g GROUP BY party_id) gg
		  FULL JOIN (SELECT party_id, SUM(net_amount) AS amt FROM r GROUP BY party_id) rr ON rr.party_id = gg.party_id
		  JOIN parties p ON p.id = COALESCE(gg.party_id, rr.party_id)`
}

// ═══ کالا: خرید ═══

func suppliers(pred string) string {
	return `WITH g AS (` + src(purchaseGoods, pred) + `), r AS (` + src(purchaseReturnGoods, pred) + `)
		SELECT p.id AS party_id, p.code AS party_code, p.name AS party_name, COALESCE(gg.inv, 0) AS invoice_count,
		       COALESCE(gg.qty, 0) AS purchase_qty, COALESCE(gg.amt, 0) AS purchase_amount, COALESCE(rr.qty, 0) AS return_qty,
		       COALESCE(rr.amt, 0) AS return_amount, COALESCE(gg.amt, 0) - COALESCE(rr.amt, 0) AS net_amount
		  FROM (SELECT party_id, count(DISTINCT invoice_id) AS inv, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM g GROUP BY party_id) gg
		  FULL JOIN (SELECT party_id, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM r GROUP BY party_id) rr ON rr.party_id = gg.party_id
		  JOIN parties p ON p.id = COALESCE(gg.party_id, rr.party_id)`
}

func purchasedByPartyProduct(pred string) string {
	return `WITH g AS (` + src(purchaseGoods, pred) + `), r AS (` + src(purchaseReturnGoods, pred) + `)
		SELECT p.id AS party_id, p.code AS party_code, p.name AS party_name, v.variant_id, v.code AS product_code, v.name AS product_name,
		       COALESCE(v.label, '') AS variant_label, COALESCE(v.base_unit, '') AS base_unit,
		       COALESCE(gg.qty, 0) AS purchase_qty, COALESCE(rr.qty, 0) AS return_qty, COALESCE(gg.qty, 0) - COALESCE(rr.qty, 0) AS net_qty,
		       COALESCE(gg.amt, 0) AS purchase_amount, COALESCE(rr.amt, 0) AS return_amount, COALESCE(gg.amt, 0) - COALESCE(rr.amt, 0) AS net_amount
		  FROM (SELECT party_id, variant_id, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM g GROUP BY party_id, variant_id) gg
		  FULL JOIN (SELECT party_id, variant_id, SUM(base_qty) AS qty, SUM(net_amount) AS amt FROM r GROUP BY party_id, variant_id) rr
		         ON rr.party_id = gg.party_id AND rr.variant_id = gg.variant_id
		  JOIN parties p ON p.id = COALESCE(gg.party_id, rr.party_id)
		  JOIN variant_catalog v ON v.variant_id = COALESCE(gg.variant_id, rr.variant_id)`
}

// ═══ خدمات ═══

func servicesAgg(pred string) string {
	return `SELECT s.service_id, MIN(s.service_code) AS service_code, MIN(s.service_name) AS service_name, count(*) AS times, SUM(s.quantity) AS quantity,
		       SUM(s.gross_amount) AS gross_amount, SUM(s.discount_amount) AS discount_amount, SUM(s.net_amount) AS net_amount,
		       SUM(s.share_amount) AS share_amount
		  FROM (` + src(serviceLines, pred) + `) s GROUP BY s.service_id`
}

func employeesAgg(pred string) string {
	return `SELECT s.employee_id, MIN(s.employee_code) AS employee_code, MIN(s.employee_name) AS employee_name, count(*) AS times,
		       SUM(s.net_amount) AS net_amount, SUM(s.share_amount) AS share_amount
		  FROM (` + src(serviceLines, pred) + `) s WHERE s.employee_id IS NOT NULL GROUP BY s.employee_id`
}

func recipientsAgg(pred string) string {
	return `SELECT s.party_id, MIN(s.party_code) AS party_code, MIN(s.party_name) AS party_name, count(*) AS times, SUM(s.quantity) AS quantity,
		       SUM(s.net_amount) AS net_amount, MAX(s.date) AS last_date
		  FROM (` + src(serviceLines, pred) + `) s GROUP BY s.party_id`
}

// ═══ سود/زیان (بهای واقعی Inventory) ═══

// profitByProduct — سود/زیان کلی دوره: فروش و برگشت بازه، بهای خروج و بهای بازگشتی واقعی؛ ردیف بی‌بهای قطعی ← سود ساخته نمی‌شود
func profitByProduct(pred string) string {
	return `WITH g AS (` + src(saleGoods(true), pred) + `), r AS (` + src(saleReturnGoods(true), pred) + `),
		agg AS (
		  SELECT COALESCE(gg.variant_id, rr.variant_id) AS variant_id,
		         COALESCE(gg.amt, 0) AS sales_amount, COALESCE(rr.amt, 0) AS return_amount, COALESCE(gg.amt, 0) - COALESCE(rr.amt, 0) AS net_sales,
		         COALESCE(gg.cost, 0) AS cogs, COALESCE(rr.cost, 0) AS restored_cost, COALESCE(gg.cost, 0) - COALESCE(rr.cost, 0) AS net_cogs,
		         COALESCE(gg.unresolved, 0) + COALESCE(rr.unresolved, 0) AS unresolved_lines
		    FROM (SELECT variant_id, SUM(net_amount) AS amt, SUM(cost) AS cost, count(*) FILTER (WHERE cost IS NULL) AS unresolved FROM g GROUP BY variant_id) gg
		    FULL JOIN (SELECT variant_id, SUM(net_amount) AS amt, SUM(cost) AS cost, count(*) FILTER (WHERE cost IS NULL) AS unresolved FROM r GROUP BY variant_id) rr
		           ON rr.variant_id = gg.variant_id)
		SELECT v.variant_id, v.code AS product_code, v.name AS product_name, COALESCE(v.label, '') AS variant_label,
		       a.sales_amount, a.return_amount, a.net_sales, a.cogs, a.restored_cost, a.net_cogs, a.unresolved_lines,
		       CASE WHEN a.unresolved_lines = 0 THEN a.net_sales - a.net_cogs END AS profit,
		       CASE WHEN a.unresolved_lines = 0 AND a.net_sales > 0 THEN round((a.net_sales - a.net_cogs) * 100 / a.net_sales, 2) END AS margin
		  FROM agg a JOIN variant_catalog v ON v.variant_id = a.variant_id`
}

// profitLines — سود/زیان موردی هر ردیف فروش با اثر برگشت‌های همان ردیف (درآمد و بهای بازگشتی)
func profitLines(pred string) string {
	return `SELECT s.line_id, s.invoice_id, s.invoice_number, s.date, s.party_id, s.party_code, s.party_name, s.variant_id, s.product_code, s.product_name,
		       s.variant_label, s.warehouse_name, s.quantity, s.unit_name, s.unit_price, s.net_amount, s.cost,
		       CASE WHEN s.cost IS NOT NULL THEN s.net_amount - s.cost END AS profit,
		       CASE WHEN s.cost IS NOT NULL AND s.net_amount > 0 THEN round((s.net_amount - s.cost) * 100 / s.net_amount, 2) END AS margin,
		       COALESCE(rt.qty, 0) AS returned_qty, COALESCE(rt.amt, 0) AS returned_amount, COALESCE(rt.cost, 0) AS restored_cost,
		       CASE WHEN s.cost IS NOT NULL AND COALESCE(rt.unresolved, 0) = 0
		            THEN (s.net_amount - COALESCE(rt.amt, 0)) - (s.cost - COALESCE(rt.cost, 0)) END AS net_profit,
		       CASE WHEN s.cost IS NULL OR COALESCE(rt.unresolved, 0) > 0 THEN 'unresolved' ELSE 'final' END AS cost_status,
		       CASE WHEN s.cost IS NULL OR COALESCE(rt.unresolved, 0) > 0 THEN 1 ELSE 0 END AS unresolved_lines
		  FROM (` + src(saleGoods(true), pred) + `) s
		  LEFT JOIN (SELECT r.original_line_id, SUM(r.quantity) AS qty, SUM(r.net_amount) AS amt, SUM(r.cost) AS cost,
		                    count(*) FILTER (WHERE r.cost IS NULL) AS unresolved
		               FROM (` + returnLinesAllTime + `) r GROUP BY r.original_line_id) rt ON rt.original_line_id = s.line_id`
}

// returnLinesAllTime — همه‌ی برگشت‌های ردیف‌ها (اثر برگشت روی همان ردیف فروش، صرف‌نظر از تاریخ برگشت) با بهای بازگشتی واقعی
const returnLinesAllTime = `
		SELECT l.original_line_id, l.quantity, l.net_amount, c.cost
		  FROM (SELECT l.*, row_number() OVER (PARTITION BY l.return_id, l.warehouse_id ORDER BY l.line_no) AS wh_pos
		          FROM sale_return_lines l JOIN sale_returns r0 ON r0.id = l.return_id WHERE r0.tenant_id = $1) l
		  LEFT JOIN LATERAL (
		    SELECT il.total_cost AS cost FROM sale_return_stock s
		      JOIN inventory_transactions t ON t.id = s.transaction_id AND t.status = 'finalized'
		      JOIN inventory_transaction_lines il ON il.transaction_id = t.id AND il.line_no = l.wh_pos AND il.variant_id = l.variant_id
		     WHERE s.invoice_id = l.return_id AND s.warehouse_id = l.warehouse_id) c ON TRUE`

var costStatus = []Option{{"final", "قطعی"}, {"unresolved", "نامعلوم (سند انبار قطعی نیست)"}}

// ═══ تعریف گزارش‌ها ═══

var goodsFilters = []Filter{FParty, FPartyType, FVariant, FCategory, FWarehouse}

var serviceLineCols = []Col{cDate, {Key: "invoice_number", Header: "شماره فاکتور", Kind: Number}, cPartyCode, cParty,
	{Key: "service_code", Header: "کد خدمت", Kind: Text}, {Key: "service_name", Header: "خدمت", Kind: Text},
	num("quantity", "تعداد", true), cFi, cDisc, cNet,
	{Key: "employee_name", Header: "کارکن انجام‌دهنده", Kind: Text},
	{Key: "share_type", Header: "نوع سهم", Kind: Enum, Options: []Option{{"percentage", "درصد"}, {"fixed_amount", "مبلغ"}}},
	{Key: "share_percent", Header: "درصد سهم", Kind: Number}, num("share_amount", "سهم کارکن", true)}

// Reports — گزارش‌های زیرمنوی «گزارش‌های فروش» (کلید ← تعریف)
var Reports = []*Report{
	{Key: "sale-invoices", Title: "صورت فاکتورهای فروش", Perm: PermSales, Group: "sales", Base: invoiceList("sale_invoices", false),
		Cols: invoiceCols(false), Filters: []Filter{FParty, FPartyType}, DefaultSort: "invoice_number", Desc: true},
	{Key: "suppliers", Title: "صورت فروشندگان کالا", Perm: PermPurchase, Group: "purchases", Base: suppliers,
		Cols: []Col{cPartyCode, cParty, num("invoice_count", "تعداد فاکتور خرید", true), num("purchase_qty", "مقدار خرید", true),
			num("purchase_amount", "مبلغ خرید", true), num("return_qty", "مقدار برگشت از خرید", true), num("return_amount", "مبلغ برگشت از خرید", true),
			num("net_amount", "خرید خالص", true)},
		Filters: goodsFilters, DefaultSort: "net_amount", Desc: true},
	{Key: "sold-products", Title: "صورت کالاهای فروخته‌شده", Perm: PermSales, Group: "sales", Base: soldByProduct,
		Cols: []Col{cProdCode, cProdName, cLabel, cBaseUnit, num("sold_qty", "مقدار فروش", true), num("return_qty", "مقدار برگشت از فروش", true),
			num("net_qty", "مقدار خالص فروش", true), num("sales_amount", "مبلغ فروش", true), num("return_amount", "مبلغ برگشت", true),
			num("net_sales", "فروش خالص", true)},
		Filters: goodsFilters, DefaultSort: "net_sales", Desc: true},
	{Key: "sold-products-detail", Title: "صورت کالاهای فروخته‌شده با جزئیات", Perm: PermSales, Group: "sales", Base: saleLinesWithReturns,
		Cols: []Col{cDate, {Key: "invoice_number", Header: "شماره فاکتور", Kind: Number}, cParty, cProdCode, cProdName, cLabel, cWarehouse, cLength, cWidth, cQty, cUnit, cFi,
			cDisc, Col{Key: "net_amount", Header: "مبلغ خالص ردیف", Kind: Number, Total: true},
			num("returned_qty", "مقدار برگشتی", false), num("returned_amount", "مبلغ برگشتی", true)},
		Filters: goodsFilters, DefaultSort: "date", Desc: true},
	{Key: "buyers", Title: "صورت خریداران کالا", Perm: PermSales, Group: "sales", Base: buyers,
		Cols: []Col{cPartyCode, cParty, num("invoice_count", "تعداد فاکتور فروش", true), num("quantity", "مقدار کالاهای خریداری‌شده", true),
			num("sales_amount", "مبلغ فروش", true), num("return_amount", "مبلغ برگشت از فروش", true), num("net_amount", "خرید خالص مشتری", true)},
		Filters: goodsFilters, DefaultSort: "net_amount", Desc: true},
	{Key: "buyers-detail", Title: "صورت خریداران کالا با جزئیات", Perm: PermSales, Group: "sales", Base: saleLinesWithReturns,
		Cols: []Col{Col{Key: "party_name", Header: "خریدار", Kind: Text}, cDate, {Key: "invoice_number", Header: "شماره فاکتور", Kind: Number},
			cProdCode, cProdName, cLabel, cWarehouse, cLength, cWidth, cQty, cUnit, cFi, cDisc, cNet},
		Filters: goodsFilters, DefaultSort: "party_name"},
	{Key: "services-performed", Title: "صورت خدمات انجام‌شده", Perm: PermService, Group: "services", Base: servicesAgg,
		Cols: []Col{{Key: "service_code", Header: "کد خدمت", Kind: Text}, {Key: "service_name", Header: "شرح خدمت", Kind: Text},
			num("times", "تعداد دفعات ارائه", true), num("quantity", "مجموع تعداد", true), num("gross_amount", "مبلغ ناخالص", true),
			num("discount_amount", "تخفیف", true), num("net_amount", "مبلغ خالص خدمات", true), num("share_amount", "جمع سهم کارکن", true)},
		Filters: []Filter{FParty, FService, FEmployee}, DefaultSort: "net_amount", Desc: true},
	{Key: "party-services", Title: "صورت خدمات ارائه‌شده به یک شخص", Perm: PermService, Group: "services",
		Base: func(pred string) string { return src(serviceLines, pred) }, Cols: serviceLineCols,
		Filters: []Filter{FParty, FService, FEmployee}, Required: []Filter{FParty}, DefaultSort: "date", Desc: true},
	{Key: "employee-services", Title: "خدمات انجام‌شده توسط کارکن", Perm: PermService, Group: "services", Base: employeesAgg,
		Cols: []Col{{Key: "employee_code", Header: "کد کارکن", Kind: Text}, {Key: "employee_name", Header: "نام کارکن", Kind: Text},
			num("times", "تعداد خدمات انجام‌شده", true), num("net_amount", "مبلغ خالص خدمات", true), num("share_amount", "جمع سهم کارکن", true)},
		Filters: []Filter{FEmployee, FService, FParty}, DefaultSort: "share_amount", Desc: true},
	{Key: "purchase-invoices", Title: "صورت فاکتورهای خرید", Perm: PermPurchase, Group: "purchases", Base: invoiceList("purchase_invoices", true),
		Cols: invoiceCols(true), Filters: []Filter{FParty, FPartyType}, DefaultSort: "invoice_number", Desc: true},
	{Key: "purchased-products", Title: "صورت کالاهای خریداری‌شده از اشخاص", Perm: PermPurchase, Group: "purchases", Base: purchasedByPartyProduct,
		Cols: []Col{Col{Key: "party_name", Header: "فروشنده", Kind: Text}, cProdCode, cProdName, cLabel, cBaseUnit,
			num("purchase_qty", "مقدار خرید", true), num("return_qty", "مقدار برگشت از خرید", true), num("net_qty", "خرید خالص", true),
			num("purchase_amount", "مبلغ خرید", true), num("return_amount", "مبلغ برگشت", true), num("net_amount", "مبلغ خالص خرید", true)},
		Filters: goodsFilters, DefaultSort: "net_amount", Desc: true},
	{Key: "purchased-products-detail", Title: "صورت کالاهای خریداری‌شده از اشخاص با جزئیات", Perm: PermPurchase, Group: "purchases",
		Base: func(pred string) string { return src(purchaseGoods, pred) },
		Cols: []Col{cDate, {Key: "invoice_number", Header: "شماره فاکتور خرید", Kind: Number}, Col{Key: "party_name", Header: "فروشنده", Kind: Text},
			cProdCode, cProdName, cLabel, cWarehouse, cQty, cUnit, cFi, cDisc, cNet},
		Filters: goodsFilters, DefaultSort: "date", Desc: true},
	{Key: "suppliers-detail", Title: "صورت فروشندگان کالا با جزئیات", Perm: PermPurchase, Group: "purchases",
		Base: func(pred string) string { return src(purchaseGoods, pred) },
		Cols: []Col{Col{Key: "party_name", Header: "فروشنده", Kind: Text}, cDate, {Key: "invoice_number", Header: "شماره فاکتور", Kind: Number},
			cProdCode, cProdName, cLabel, cWarehouse, cQty, cUnit, cFi, cDisc, cNet},
		Filters: goodsFilters, Required: []Filter{FParty}, DefaultSort: "date", Desc: true},
	{Key: "profit-summary", Title: "سود/زیان کلی کالای فروش‌رفته", Perm: PermProfit, Group: "profit", Base: profitByProduct,
		Cols: []Col{cProdCode, cProdName, cLabel, num("sales_amount", "مبلغ فروش کالا", true), num("return_amount", "مبلغ برگشت از فروش", true),
			num("net_sales", "فروش خالص", true), num("cogs", "بهای تمام‌شده‌ی فروش", true), num("restored_cost", "بهای برگشتی", true),
			num("net_cogs", "بهای تمام‌شده‌ی خالص", true), num("profit", "سود/زیان", true), num("margin", "درصد حاشیه‌ی سود", false),
			num("unresolved_lines", "ردیف بی‌بهای قطعی", true)},
		Filters: goodsFilters, DefaultSort: "profit", Desc: true},
	{Key: "profit-detail", Title: "سود/زیان موردی کالای فروش‌رفته", Perm: PermProfit, Group: "profit", Base: profitLines,
		Cols: []Col{cDate, {Key: "invoice_number", Header: "شماره فاکتور", Kind: Number}, cParty, cProdCode, cProdName, cWarehouse, cQty, cUnit,
			Col{Key: "unit_price", Header: "فی فروش", Kind: Number}, Col{Key: "net_amount", Header: "مبلغ خالص فروش", Kind: Number, Total: true},
			num("cost", "بهای تمام‌شده‌ی واقعی انبار", true), num("profit", "سود/زیان", true), num("margin", "درصد سود", false),
			num("returned_qty", "مقدار برگشتی", false), num("returned_amount", "مبلغ برگشتی", true), num("restored_cost", "بهای بازگشتی", true),
			num("net_profit", "سود/زیان پس از برگشت", true), {Key: "cost_status", Header: "وضعیت بها", Kind: Enum, Options: costStatus},
			{Key: "unresolved_lines", Kind: Number, Total: true, Hidden: true, NoFilter: true, NoSort: true}},
		Filters: goodsFilters, DefaultSort: "date", Desc: true},
	{Key: "product-sales-volume", Title: "میزان فروش کالا", Perm: PermSales, Group: "sales", Base: soldByProduct,
		Cols: []Col{cProdCode, cProdName, cLabel, cBaseUnit, num("sold_qty", "مقدار فروش", true), num("return_qty", "مقدار برگشت", true),
			num("net_qty", "مقدار خالص فروش", true), num("invoice_count", "تعداد فاکتور", false), num("net_sales", "مبلغ فروش خالص", true)},
		Filters: goodsFilters, DefaultSort: "net_qty", Desc: true},
	{Key: "service-recipients", Title: "صورت دریافت‌کنندگان یک نوع خدمت", Perm: PermService, Group: "services", Base: recipientsAgg,
		Cols: []Col{cPartyCode, cParty, num("times", "تعداد دفعات دریافت خدمت", true), num("quantity", "مجموع تعداد", true),
			num("net_amount", "مبلغ کل خدمت", true), Col{Key: "last_date", Header: "آخرین تاریخ دریافت خدمت", Kind: Date}},
		Filters: []Filter{FService, FEmployee}, Required: []Filter{FService}, DefaultSort: "net_amount", Desc: true},
	// جزئیات مشترک خدمات (Drill-down گزارش‌های ۸، ۹ و ۱۷): فیلتر شخص، خدمت یا کارکن
	{Key: "service-lines", Title: "جزئیات خدمات", Perm: PermService, Group: "services",
		Base: func(pred string) string { return src(serviceLines, pred) }, Cols: serviceLineCols,
		Filters: []Filter{FParty, FService, FEmployee}, DefaultSort: "date", Desc: true},
}

// Find — تعریف گزارش با کلید
func Find(key string) *Report {
	for _, r := range Reports {
		if r.Key == key {
			return r
		}
	}
	return nil
}
