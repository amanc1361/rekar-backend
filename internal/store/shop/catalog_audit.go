package shop

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CatalogAuditEvent struct {
	ID             uuid.UUID       `json:"id"`
	AdminID        uuid.UUID       `json:"admin_id"`
	AdminName      string          `json:"admin_name"`
	Action         string          `json:"action"`
	ItemKind       string          `json:"item_kind"`
	ItemID         uuid.UUID       `json:"item_id"`
	PackageKey     string          `json:"package_key"`
	PackageName    string          `json:"package_name"`
	PackageVersion int             `json:"package_version"`
	Details        json.RawMessage `json:"details"`
	CreatedAt      time.Time       `json:"created_at"`
}

type catalogAuditItem struct {
	Key     string
	Name    string
	Version int
}

func loadCatalogAuditItem(ctx context.Context, q catalogStateQuerier, kind string, id uuid.UUID) (catalogAuditItem, error) {
	var item catalogAuditItem
	var err error
	switch kind {
	case "templates":
		err = q.QueryRow(ctx, `SELECT template_key,name,package_version FROM storefront_templates WHERE id=$1 AND tenant_id IS NULL`, id).Scan(&item.Key, &item.Name, &item.Version)
	case "modules":
		err = q.QueryRow(ctx, `SELECT module_key,name,package_version FROM storefront_module_packages WHERE id=$1 AND tenant_id IS NULL`, id).Scan(&item.Key, &item.Name, &item.Version)
	default:
		return item, apperror.ErrInvalidID
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return item, apperror.New("SHOP_CATALOG_NOT_FOUND", "بسته کتابخانه یافت نشد", 404)
	}
	if err != nil {
		return item, apperror.ErrInternal.Wrap(err)
	}
	return item, nil
}

func recordCatalogAudit(ctx context.Context, tx pgx.Tx, adminID uuid.UUID, action, kind string, itemID uuid.UUID, item catalogAuditItem, details any) error {
	detailsRaw, err := json.Marshal(details)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_catalog_admin_events
		(admin_id,action,item_kind,item_id,package_key,package_name,package_version,details)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, adminID, action, kind, itemID, item.Key, item.Name, item.Version, detailsRaw); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *Service) ListCatalogAudit(ctx context.Context, limit int) ([]CatalogAuditEvent, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.Query(ctx, `SELECT e.id,e.admin_id,a.full_name,e.action,e.item_kind,e.item_id,
		e.package_key,e.package_name,e.package_version,e.details,e.created_at
		FROM storefront_catalog_admin_events e JOIN platform_admins a ON a.id=e.admin_id
		ORDER BY e.created_at DESC,e.id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]CatalogAuditEvent, 0)
	for rows.Next() {
		var event CatalogAuditEvent
		if err := rows.Scan(&event.ID, &event.AdminID, &event.AdminName, &event.Action, &event.ItemKind, &event.ItemID,
			&event.PackageKey, &event.PackageName, &event.PackageVersion, &event.Details, &event.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, event)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}
