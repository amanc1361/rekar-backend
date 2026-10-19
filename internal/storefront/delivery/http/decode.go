package http

import (
	"encoding/json"
	"net/http"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// decode — بدنه‌ی JSON درخواست (کمکی مشترک handler های فروشگاه آنلاین)
func decode(r *http.Request, dst interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}
