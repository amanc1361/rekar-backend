package reports

import (
	"context"

	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// tafsiliTypeName — نام نوع تفصیلی برای سربرگ گزارش. خالی یعنی همه‌ی انواع.
func tafsiliTypeName(ctx context.Context, tafsilis domain.TafsiliRepository, typeID *int16) (string, error) {
	if typeID == nil {
		return "همه‌ی انواع تفصیلی", nil
	}
	types, err := tafsilis.ListTypes(ctx)
	if err != nil {
		return "", err
	}
	for _, t := range types {
		if t.ID == *typeID {
			return t.Name, nil
		}
	}
	return "", domain.ErrTafsiliTypeNotFound
}
