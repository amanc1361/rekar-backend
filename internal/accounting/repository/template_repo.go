package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type templateRepo struct{ db *pgxpool.Pool }

func NewTemplateRepo(db *pgxpool.Pool) domain.TemplateRepository {
	return &templateRepo{db: db}
}

func (r *templateRepo) Create(ctx context.Context, in *domain.CreateTemplateInput, by uuid.UUID) (*domain.EntryTemplate, error) {
	dataJSON, _ := json.Marshal(in.TemplateData)
	varsJSON, _ := json.Marshal(in.Variables)

	t := &domain.EntryTemplate{}
	err := r.db.QueryRow(ctx, `
		INSERT INTO entry_templates (tenant_id, name, description, template_data, variables, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, tenant_id, name, COALESCE(description,''), is_active, created_at, created_by, updated_at`,
		in.TenantID, in.Name, in.Description, dataJSON, varsJSON, by,
	).Scan(&t.ID, &t.TenantID, &t.Name, &t.Description, &t.IsActive, &t.CreatedAt, &t.CreatedBy, &t.UpdatedAt)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create template: %w", err))
	}
	t.TemplateData = in.TemplateData
	t.Variables = in.Variables
	return t, nil
}

func (r *templateRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.EntryTemplate, error) {
	t := &domain.EntryTemplate{}
	var dataJSON, varsJSON []byte
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, name, COALESCE(description,''), is_active,
		       template_data, variables, created_at, created_by, updated_at
		FROM entry_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID,
	).Scan(&t.ID, &t.TenantID, &t.Name, &t.Description, &t.IsActive,
		&dataJSON, &varsJSON, &t.CreatedAt, &t.CreatedBy, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("TEMPLATE_NOT_FOUND", "template not found", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	_ = json.Unmarshal(dataJSON, &t.TemplateData)
	_ = json.Unmarshal(varsJSON, &t.Variables)
	return t, nil
}

func (r *templateRepo) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.EntryTemplate, error) {
	q := `SELECT id, tenant_id, name, COALESCE(description,''), is_active,
		      template_data, variables, created_at, created_by, updated_at
		  FROM entry_templates WHERE tenant_id=$1`
	if activeOnly {
		q += ` AND is_active = true`
	}
	q += ` ORDER BY name`

	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	results := []*domain.EntryTemplate{}
	for rows.Next() {
		t := &domain.EntryTemplate{}
		var dataJSON, varsJSON []byte
		err := rows.Scan(&t.ID, &t.TenantID, &t.Name, &t.Description, &t.IsActive,
			&dataJSON, &varsJSON, &t.CreatedAt, &t.CreatedBy, &t.UpdatedAt)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		_ = json.Unmarshal(dataJSON, &t.TemplateData)
		_ = json.Unmarshal(varsJSON, &t.Variables)
		results = append(results, t)
	}
	return results, nil
}

func (r *templateRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CreateTemplateInput) (*domain.EntryTemplate, error) {
	dataJSON, _ := json.Marshal(in.TemplateData)
	varsJSON, _ := json.Marshal(in.Variables)
	_, err := r.db.Exec(ctx, `
		UPDATE entry_templates SET name=$1, description=$2,
		       template_data=$3, variables=$4, updated_at=NOW()
		WHERE id=$5 AND tenant_id=$6`,
		in.Name, in.Description, dataJSON, varsJSON, id, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetByID(ctx, tenantID, id)
}

func (r *templateRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx, `DELETE FROM entry_templates WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("TEMPLATE_NOT_FOUND", "template not found", 404)
	}
	return nil
}
