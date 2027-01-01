package docshare

import (
	"encoding/json"
	"strings"
)

// نسخه‌ی عمومی سند فقط با allowlist ساخته می‌شود: هر فیلد تازه‌ای که
// به سند داخلی اضافه شود، تا وقتی صریح اینجا نیاید بیرون نمی‌رود.
// بهای تمام‌شده (cost_total و cost حواله‌ها)، حاشیه سود، پورسانت/
// سهم کارمند، انبار، سند حسابداری (voucher)، وضعیت مالیاتی و شناسه‌های
// داخلی عمداً در فهرست نیستند.
var publicDocKeys = map[string]bool{
	"id": true, "invoice_number": true, "return_number": true,
	"invoice_date": true, "return_date": true, "due_date": true,
	"valid_until": true, "expired": true,
	"supplier_invoice_number": true,
	"party_id":                true, "party_code": true, "party_name": true,
	"settlement_type": true, "vat_enabled": true, "description": true,
	"gross_total": true, "line_discount_total": true, "lines_net_total": true,
	"additions_total": true, "deductions_total": true, "vat_total": true,
	"final_amount": true, "returned_amount": true,
	"allocated_amount": true, "outstanding_amount": true, "payment_status": true,
	"original_invoice_number": true, "original_invoice_date": true,
	"line_count": true, "goods_line_count": true,
}

var publicLineKeys = map[string]bool{
	"line_no": true, "line_type": true,
	"item_code": true, "item_name": true, "unit_name": true,
	"variant_attributes": true,
	"quantity":           true, "unit_price": true, "original_unit_price": true,
	"discount_percent": true, "discount_amount": true,
	"gross_amount": true, "net_amount": true,
	"vat_rate": true, "vat_amount": true,
	"description": true,
	"length":      true, "width": true, "piece_count": true,
}

var publicChargeKeys = map[string]bool{
	"kind": true, "description": true, "calc_type": true,
	"percent": true, "amount": true,
}

// کلیدهای حساس در هر عمقی (مثلاً داخل variant_attributes) حذف می‌شوند؛
// دفاع دوم روی allowlist.
func sensitiveKey(k string) bool {
	k = strings.ToLower(k)
	for _, frag := range []string{
		"cost", "margin", "profit", "commission", "employee_share",
		"performed_by", "share_percent", "share_amount", "warehouse",
	} {
		if strings.Contains(k, frag) {
			return true
		}
	}
	return false
}

func stripSensitive(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if sensitiveKey(k) {
				continue
			}
			out[k] = stripSensitive(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = stripSensitive(val)
		}
		return out
	default:
		return v
	}
}

func filterKeys(in map[string]any, allowed map[string]bool) map[string]any {
	out := make(map[string]any, len(allowed))
	for k, v := range in {
		if allowed[k] && !sensitiveKey(k) {
			out[k] = stripSensitive(v)
		}
	}
	return out
}

func filterList(v any, allowed map[string]bool) []any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]any, 0, len(arr))
	for _, item := range arr {
		if m, ok := item.(map[string]any); ok {
			out = append(out, filterKeys(m, allowed))
		}
	}
	return out
}

// sanitizePublicDoc — سند داخلی را به نسخه‌ی چاپی/عمومی تبدیل می‌کند.
// در صورت خطای تبدیل، سند خالی برمی‌گردد (fail-closed: سند داخلی
// هرگز خام بیرون نمی‌رود).
func sanitizePublicDoc(doc any) map[string]any {
	b, err := json.Marshal(doc)
	if err != nil {
		return map[string]any{}
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return map[string]any{}
	}
	out := filterKeys(raw, publicDocKeys)
	if lines := filterList(raw["lines"], publicLineKeys); lines != nil {
		out["lines"] = lines
	}
	if charges := filterList(raw["charges"], publicChargeKeys); charges != nil {
		out["charges"] = charges
	}
	return out
}
