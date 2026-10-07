package fixedassets

// شمارش فیزیکی اموال: دارایی‌های مورد انتظار یک محل (یا همه) ← نتیجه‌ی هر دارایی ← بستن شمارش (تاریخچه می‌ماند)

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Count struct {
	ID           uuid.UUID    `json:"id"`
	CountNo      string       `json:"count_no"`
	CountDate    time.Time    `json:"count_date"`
	LocationID   *uuid.UUID   `json:"location_id"`
	LocationName string       `json:"location_name"`
	Status       string       `json:"status"`
	Notes        string       `json:"notes"`
	Total        int          `json:"total"`
	Checked      int          `json:"checked"`
	Variances    int          `json:"variances"`
	Lines        []*CountLine `json:"lines,omitempty"`
}

type CountLine struct {
	ID                uuid.UUID  `json:"id"`
	AssetID           uuid.UUID  `json:"asset_id"`
	AssetCode         string     `json:"asset_code"`
	AssetTag          string     `json:"asset_tag"`
	Title             string     `json:"title"`
	ExpectedLocation  string     `json:"expected_location"`
	Result            *string    `json:"result"`
	FoundLocationID   *uuid.UUID `json:"found_location_id"`
	FoundLocationName string     `json:"found_location_name"`
	Note              string     `json:"note"`
}

var countResults = map[string]bool{"found": true, "missing": true, "moved": true, "damaged": true}

type CountInput struct {
	Date       time.Time  `json:"date"`
	LocationID *uuid.UUID `json:"location_id"`
	Notes      string     `json:"notes"`
}

func (s *Service) CreateCount(ctx context.Context, tenantID, userID uuid.UUID, in CountInput) (*Count, error) {
	if in.Date.IsZero() {
		return nil, bad("INVALID_DATE", "تاریخ شمارش الزامی است")
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if in.LocationID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_locations WHERE tenant_id = $1 AND id = $2)`, tenantID, *in.LocationID).Scan(&ok); err != nil || !ok {
				return bad("INVALID_LOCATION", "محل یافت نشد")
			}
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "fa_count:"+tenantID.String()); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		var n int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(substring(count_no FROM 5)::bigint), 0) + 1 FROM fa_physical_counts WHERE tenant_id = $1 AND count_no ~ '^CNT-[0-9]+$'`, tenantID).Scan(&n); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if err := tx.QueryRow(ctx, `INSERT INTO fa_physical_counts (tenant_id, count_no, count_date, location_id, notes, created_by) VALUES ($1,$2,$3,$4,NULLIF($5,''),$6) RETURNING id`,
			tenantID, fmt.Sprintf("CNT-%06d", n), dateOnly(in.Date), in.LocationID, in.Notes, userID).Scan(&id); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		tag, err := tx.Exec(ctx, `INSERT INTO fa_physical_count_lines (count_id, asset_id, expected_location_id)
		      SELECT $1, a.id, a.location_id FROM fa_assets a
		       WHERE a.tenant_id = $2 AND a.status IN ('cip', 'active', 'fully_depreciated', 'inactive') AND ($3::uuid IS NULL OR a.location_id = $3)`,
			id, tenantID, in.LocationID)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if tag.RowsAffected() == 0 {
			return bad("NO_ASSETS", "در این محل دارایی‌ای برای شمارش نیست")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetCount(ctx, tenantID, id)
}

const countCols = `c.id, c.count_no, c.count_date, c.location_id, COALESCE(l.name, ''), c.status, COALESCE(c.notes, ''),
	(SELECT count(*) FROM fa_physical_count_lines x WHERE x.count_id = c.id),
	(SELECT count(*) FROM fa_physical_count_lines x WHERE x.count_id = c.id AND x.result IS NOT NULL),
	(SELECT count(*) FROM fa_physical_count_lines x WHERE x.count_id = c.id AND x.result IN ('missing', 'moved', 'damaged'))`

func scanCount(row pgx.Row) (*Count, error) {
	c := &Count{}
	err := row.Scan(&c.ID, &c.CountNo, &c.CountDate, &c.LocationID, &c.LocationName, &c.Status, &c.Notes, &c.Total, &c.Checked, &c.Variances)
	return c, err
}

func (s *Service) ListCounts(ctx context.Context, tenantID uuid.UUID) ([]*Count, error) {
	rows, err := s.db.Query(ctx, `SELECT `+countCols+` FROM fa_physical_counts c LEFT JOIN fa_locations l ON l.id = c.location_id
	                               WHERE c.tenant_id = $1 ORDER BY c.count_date DESC, c.count_no DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Count{}
	for rows.Next() {
		c, err := scanCount(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetCount(ctx context.Context, tenantID, id uuid.UUID) (*Count, error) {
	c, err := scanCount(s.db.QueryRow(ctx, `SELECT `+countCols+` FROM fa_physical_counts c LEFT JOIN fa_locations l ON l.id = c.location_id
	                                         WHERE c.tenant_id = $1 AND c.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("شمارش")
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	rows, err := s.db.Query(ctx, `SELECT x.id, a.id, a.asset_code, COALESCE(a.asset_tag, ''), a.title, COALESCE(el.name, ''), x.result, x.found_location_id,
	       COALESCE(fl.name, ''), COALESCE(x.note, '')
	  FROM fa_physical_count_lines x JOIN fa_assets a ON a.id = x.asset_id
	  LEFT JOIN fa_locations el ON el.id = x.expected_location_id LEFT JOIN fa_locations fl ON fl.id = x.found_location_id
	 WHERE x.count_id = $1 ORDER BY a.asset_code`, id)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	c.Lines = []*CountLine{}
	for rows.Next() {
		l := &CountLine{}
		if err := rows.Scan(&l.ID, &l.AssetID, &l.AssetCode, &l.AssetTag, &l.Title, &l.ExpectedLocation, &l.Result, &l.FoundLocationID, &l.FoundLocationName, &l.Note); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		c.Lines = append(c.Lines, l)
	}
	return c, rows.Err()
}

type CountLineInput struct {
	Result          string     `json:"result"`
	FoundLocationID *uuid.UUID `json:"found_location_id"`
	Note            string     `json:"note"`
}

func (s *Service) UpdateCountLine(ctx context.Context, tenantID, countID, lineID uuid.UUID, in CountLineInput) error {
	if !countResults[in.Result] {
		return bad("INVALID_RESULT", "نتیجه‌ی شمارش نامعتبر است")
	}
	if in.Result == "moved" && in.FoundLocationID == nil {
		return bad("FOUND_LOCATION_REQUIRED", "محل یافت‌شده را تعیین کنید")
	}
	tag, err := s.db.Exec(ctx, `UPDATE fa_physical_count_lines x SET result = $4, found_location_id = $5, note = NULLIF($6,'')
	      FROM fa_physical_counts c WHERE c.id = x.count_id AND c.tenant_id = $1 AND c.id = $2 AND x.id = $3 AND c.status = 'open'
	        AND ($5::uuid IS NULL OR EXISTS (SELECT 1 FROM fa_locations l WHERE l.tenant_id = $1 AND l.id = $5))`,
		tenantID, countID, lineID, in.Result, in.FoundLocationID, in.Note)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("COUNT_CLOSED", "ردیف یافت نشد یا شمارش بسته شده است", 409)
	}
	return nil
}

func (s *Service) CloseCount(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `UPDATE fa_physical_counts SET status = 'closed' WHERE tenant_id = $1 AND id = $2 AND status = 'open'`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("COUNT_CLOSED", "شمارش یافت نشد یا پیش‌تر بسته شده است", 409)
	}
	return nil
}
