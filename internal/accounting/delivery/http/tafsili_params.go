package http

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// parseTafsiliType — پارامتر اختیاری ?tafsili_type=؛ خالی یعنی همه‌ی انواع تفصیلی
func parseTafsiliType(r *http.Request) (*int16, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("tafsili_type"))
	if raw == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(raw, 10, 16)
	if err != nil || n < 0 {
		return nil, apperror.New("INVALID_TAFSILI_TYPE", "نوع تفصیلی نامعتبر است", 400)
	}
	v := int16(n)
	return &v, nil
}
