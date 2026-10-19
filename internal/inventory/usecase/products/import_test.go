package products

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type importProductsFake struct {
	domain.ProductRepository
	existing  map[string]*domain.Product
	created   []*domain.CreateProductInput
	updated   map[uuid.UUID]*uuid.UUID
	lookupErr error
}

func (f *importProductsFake) GetByCode(_ context.Context, _ uuid.UUID, code string) (*domain.Product, error) {
	if f.lookupErr != nil {
		return nil, f.lookupErr
	}
	if p := f.existing[code]; p != nil {
		return p, nil
	}
	return nil, apperror.New("PRODUCT_NOT_FOUND", "missing", 404)
}
func (f *importProductsFake) Create(_ context.Context, in *domain.CreateProductInput) (*domain.Product, error) {
	f.created = append(f.created, in)
	return &domain.Product{ID: uuid.New()}, nil
}
func (f *importProductsFake) UpdateCategory(_ context.Context, _ uuid.UUID, id uuid.UUID, category *uuid.UUID) error {
	if f.updated == nil {
		f.updated = map[uuid.UUID]*uuid.UUID{}
	}
	f.updated[id] = category
	return nil
}

type importCategoriesFake struct {
	domain.CategoryRepository
	items   []*domain.ProductCategory
	created []*domain.CreateCategoryInput
}

func (f *importCategoriesFake) List(context.Context, uuid.UUID) ([]*domain.ProductCategory, error) {
	return f.items, nil
}
func (f *importCategoriesFake) Create(_ context.Context, in *domain.CreateCategoryInput) (*domain.ProductCategory, error) {
	f.created = append(f.created, in)
	c := &domain.ProductCategory{ID: uuid.New(), ParentID: in.ParentID, Name: in.Name, IsActive: true}
	f.items = append(f.items, c)
	return c, nil
}
func TestImportCategoryHierarchy(t *testing.T) {
	for _, dry := range []bool{true, false} {
		t.Run(map[bool]string{true: "preview", false: "final"}[dry], func(t *testing.T) {
			p := &importProductsFake{}
			c := &importCategoriesFake{}
			rows := []ProductRow{{Code: "1", Name: "Bolt", Category: "Tools", Subcategory: "Parts"}, {Code: "2", Name: "Nut", Category: "Tools", Subcategory: "Parts"}, {Code: "3", Name: "Other", Category: "Other", Subcategory: "Parts"}}
			r, err := NewImportUseCase(p, c).Import(context.Background(), uuid.New(), rows, dry, ImportOptions{CreateCategories: true})
			if err != nil || r.Created != 3 || r.Failed != 0 || len(r.CategoriesCreated) != 4 {
				t.Fatalf("result=%+v err=%v", r, err)
			}
			if dry {
				if len(c.created) != 0 || len(p.created) != 0 {
					t.Fatal("preview wrote data")
				}
				return
			}
			if len(c.created) != 4 || len(p.created) != 3 {
				t.Fatal("incorrect number of writes")
			}
			if *p.created[0].CategoryID != *p.created[1].CategoryID || *p.created[0].CategoryID == *p.created[2].CategoryID {
				t.Fatal("parent scope lost")
			}
		})
	}
}
func TestImportUpdatesOnlyClassification(t *testing.T) {
	for _, dry := range []bool{true, false} {
		for _, update := range []bool{true, false} {
			root := uuid.New()
			sub := uuid.New()
			id := uuid.New()
			p := &importProductsFake{existing: map[string]*domain.Product{"1": {ID: id}}}
			c := &importCategoriesFake{items: []*domain.ProductCategory{{ID: root, Name: "ابزار", IsActive: true}, {ID: sub, ParentID: &root, Name: "پیچ", IsActive: true}}}
			rows := []ProductRow{{Code: "1", Name: "Ignored new name", Category: " ابزار ", Subcategory: "پیچ"}}
			r, err := NewImportUseCase(p, c).Import(context.Background(), uuid.New(), rows, dry, ImportOptions{UpdateCategories: update})
			if err != nil || r.Failed != 0 || r.Created != 0 || len(p.created) != 0 {
				t.Fatalf("%+v %v", r, err)
			}
			if update {
				if r.Updated != 1 {
					t.Fatal("missing update")
				}
			} else if r.Skipped != 1 {
				t.Fatal("missing skip")
			}
			if dry || !update {
				if len(p.updated) != 0 {
					t.Fatal("unexpected update")
				}
			} else if *p.updated[id] != sub {
				t.Fatal("wrong category")
			}
		}
	}
}
func TestImportCategoryValidationAndCompatibility(t *testing.T) {
	root := uuid.New()
	cases := []struct {
		name       string
		row        ProductRow
		categories []*domain.ProductCategory
		failed     int
	}{
		{"legacy", ProductRow{Code: "1", Name: "Item"}, nil, 0},
		{"missing parent", ProductRow{Code: "1", Name: "Item", Subcategory: "Parts"}, nil, 1},
		{"unknown", ProductRow{Code: "1", Name: "Item", Category: "Unknown"}, nil, 1},
		{"group only", ProductRow{Code: "1", Name: "Item", Category: "Tools"}, []*domain.ProductCategory{{ID: root, Name: "Tools", IsActive: true}}, 0},
		{"ambiguous", ProductRow{Code: "1", Name: "Item", Category: "Tools"}, []*domain.ProductCategory{{ID: root, Name: "Tools", IsActive: true}, {ID: uuid.New(), Name: "Tools", IsActive: true}}, 1},
		{"inactive", ProductRow{Code: "1", Name: "Item", Category: "Tools"}, []*domain.ProductCategory{{ID: root, Name: "Tools"}}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &importProductsFake{}
			c := &importCategoriesFake{items: tc.categories}
			r, err := NewImportUseCase(p, c).Import(context.Background(), uuid.New(), []ProductRow{tc.row}, false, ImportOptions{})
			if err != nil || r.Failed != tc.failed {
				t.Fatalf("%+v %v", r, err)
			}
			if tc.failed > 0 && (len(c.created) > 0 || len(p.created) > 0) {
				t.Fatal("invalid row wrote data")
			}
			if tc.name == "group only" && *p.created[0].CategoryID != root {
				t.Fatal("missing root assignment")
			}
		})
	}
}
func TestImportPreservesExistingCategoryOnEmptyCells(t *testing.T) {
	category := uuid.New()
	p := &importProductsFake{existing: map[string]*domain.Product{"1": {ID: uuid.New(), CategoryID: &category}}}
	r, err := NewImportUseCase(p, &importCategoriesFake{}).Import(context.Background(), uuid.New(), []ProductRow{{Code: "1", Name: "Item"}}, false, ImportOptions{UpdateCategories: true})
	if err != nil || r.Skipped != 1 || len(p.updated) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
func TestImportLookupFailureDoesNotCreate(t *testing.T) {
	p := &importProductsFake{lookupErr: errors.New("database unavailable")}
	r, err := NewImportUseCase(p, &importCategoriesFake{}).Import(context.Background(), uuid.New(), []ProductRow{{Code: "1", Name: "Item"}}, false, ImportOptions{})
	if err != nil || r.Failed != 1 || len(p.created) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
