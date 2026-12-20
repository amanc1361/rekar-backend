package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// Cost endpoints require prd:cost:read. Operational endpoints remain usable
// without returning financial fields, including nested rows and dashboards.
// RawMessage preserves decimal representations and large integer identifiers.
func operationalPayload(r *http.Request, payload any) (any, error) {
	if middleware.Allowed(r.Context(), "prd:cost:read") {
		return payload, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return redactProductionCosts(raw)
}
func financialField(k string) bool {
	k = strings.ToLower(k)
	return strings.Contains(k, "cost") && !strings.HasSuffix(k, "_id") && k != "cost_status" && k != "cost_alloc_method" ||
		k == "amount" || k == "unit_rate" || k == "sales_value" || k == "direct_amount" || k == "credit_per_unit" || k == "labor" || k == "overhead" || k == "allocated" || k == "in_process" ||
		k == "default_labor_per_unit" || k == "default_overhead_percent"
}
func redactProductionCosts(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	switch raw[0] {
	case '{':
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
		for k, v := range obj {
			if financialField(k) {
				delete(obj, k)
				continue
			}
			red, err := redactProductionCosts(v)
			if err != nil {
				return nil, err
			}
			obj[k] = red
		}
		return json.Marshal(obj)
	case '[':
		var arr []json.RawMessage
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, err
		}
		for i, v := range arr {
			red, err := redactProductionCosts(v)
			if err != nil {
				return nil, err
			}
			arr[i] = red
		}
		return json.Marshal(arr)
	}
	return raw, nil
}
func operationalOK(w http.ResponseWriter, r *http.Request, payload any) {
	out, err := operationalPayload(r, payload)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	response.OK(w, out)
}
func operationalCreated(w http.ResponseWriter, r *http.Request, payload any) {
	out, err := operationalPayload(r, payload)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	response.Created(w, out)
}
