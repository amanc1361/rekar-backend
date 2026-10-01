package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type documentLineRepo struct{ db *pgxpool.Pool }

func NewDocumentLineRepo(db *pgxpool.Pool) domain.DocumentLineRepository {
	return &documentLineRepo{db: db}
}

func (r *documentLineRepo) Create(ctx context.Context, line *domain.DocumentLine) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO inventory_document_lines
			(id, document_id, line_no, variant_id, quantity, unit_cost, total_cost, description)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''))`,
		line.ID, line.DocumentID, line.LineNo, line.VariantID,
		line.Quantity, line.UnitCost, line.TotalCost, line.Description)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *documentLineRepo) UpdateCost(
	ctx context.Context,
	lineID uuid.UUID,
	unitCost, totalCost decimal.Decimal,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE inventory_document_lines
		SET unit_cost = $1, total_cost = $2
		WHERE id = $3`,
		unitCost, totalCost, lineID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *documentLineRepo) ListByDocument(ctx context.Context, documentID uuid.UUID) ([]*domain.DocumentLine, error) {
	rows, err := r.db.Query(ctx, `
		SELECT l.id, l.document_id, l.line_no, l.variant_id, l.quantity, l.unit_cost, l.total_cost,
			COALESCE(l.description, ''), COALESCE(c.code, ''), COALESCE(c.display_name, ''), COALESCE(c.base_unit, '')
		FROM inventory_document_lines l LEFT JOIN variant_catalog c ON c.variant_id = l.variant_id
		WHERE l.document_id = $1
		ORDER BY l.line_no`, documentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*domain.DocumentLine{}
	for rows.Next() {
		line := &domain.DocumentLine{}
		err := rows.Scan(&line.ID, &line.DocumentID, &line.LineNo,
			&line.VariantID, &line.Quantity, &line.UnitCost, &line.TotalCost, &line.Description,
			&line.ProductCode, &line.ProductName, &line.BaseUnit)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, line)
	}
	return result, nil
}

func (r *documentLineRepo) DeleteByDocument(ctx context.Context, documentID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM inventory_document_lines WHERE document_id = $1`, documentID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
