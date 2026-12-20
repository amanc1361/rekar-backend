package usecase_test

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/shopspring/decimal"
	"testing"
	"time"
)

func TestCostRequestRetryDoesNotDuplicate(t *testing.T) {
	e := setup(t)
	o := e.order("1", "absorb")
	repo := mfgrepo.NewProductionCostRepo(e.db)
	in := &domain.AddProductionCostInput{ProductionOrderID: o, CostType: domain.CostTypeLabor, Amount: dec("12.34"), Description: "دستمزد دستی", RequestKey: "same-request"}
	first, err := repo.Add(e.ctx, e.tn, in)
	e.must(err)
	second, err := repo.Add(e.ctx, e.tn, in)
	e.must(err)
	if first.ID != second.ID {
		t.Fatal("duplicate cost")
	}
	in.Amount = dec("20")
	if _, err := repo.Add(e.ctx, e.tn, in); code(err) != "IDEMPOTENCY_CONFLICT" {
		t.Fatal(err)
	}
	in.RequestKey = "other-request"
	in.SourceJournalLineID = func() *uuid.UUID { id := uuid.New(); return &id }()
	if _, err := repo.Add(e.ctx, e.tn, in); code(err) != "INVALID_COST_SOURCE" {
		t.Fatal(err)
	}
}
func TestAlreadyPostedWIPCostIsOnlyAllocated(t *testing.T) {
	e := setup(t)
	o := e.order("2", "absorb")
	engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
	repo := mfgrepo.NewProductionCostRepo(e.db).WithSourcePreviewer(engine)
	var center uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `SELECT accounting_detail_id FROM cost_centers WHERE tenant_id=$1 AND center_type='production' AND is_active ORDER BY name LIMIT 1`, e.tn).Scan(&center))
	preview, err := engine.Preview(e.ctx, e.tn, &pc.Request{DocumentTypeCode: "PRODUCTION_COST", DocumentDate: date(1), Details: map[string]uuid.UUID{"COSTCENTER_TAFS": center}, Amounts: map[string]decimal.Decimal{"MFG_LABOR_AMOUNT": dec("100")}})
	e.must(err)
	var entry, line uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO journal_entries(tenant_id,fiscal_year_id,document_number,journal_number,entry_date,description,status,source,total_debit,total_credit,created_by)
 VALUES($1,$2,1001,1001,$3,'هزینه قبلاً جذب‌شده','final','manual',100,100,$4) RETURNING id`, e.tn, e.fy, date(1), e.user).Scan(&entry))
	for i, p := range preview.Lines {
		var id uuid.UUID
		e.must(e.db.QueryRow(e.ctx, `INSERT INTO journal_lines(entry_id,line_no,account_id,debit,credit)VALUES($1,$2,$3,$4,$5)RETURNING id`, entry, i+1, p.MoenID, p.Debit, p.Credit).Scan(&id))
		if p.TafsiliID != nil {
			_, err := e.db.Exec(e.ctx, `INSERT INTO journal_line_tafsilis(line_id,tafsili_id)VALUES($1,$2)`, id, p.TafsiliID)
			e.must(err)
		}
		if p.Debit.IsPositive() {
			line = id
		}
	}
	c, err := repo.Add(e.ctx, e.tn, &domain.AddProductionCostInput{ProductionOrderID: o, CostType: domain.CostTypeLabor, Amount: dec("100"), SourceJournalLineID: &line, RequestKey: "allocate-old"})
	e.must(err)
	if c.SourceJournalLineID == nil {
		t.Fatal("missing source reference")
	}
	if _, err := repo.Add(e.ctx, e.tn, &domain.AddProductionCostInput{ProductionOrderID: e.order("1", "absorb"), CostType: domain.CostTypeLabor, Amount: dec("0.01"), SourceJournalLineID: &line}); code(err) != "COST_SOURCE_EXCEEDED" {
		t.Fatal(err)
	}
	e.receipt(o, "2", "0", 2)
	var absorption int
	e.must(e.db.QueryRow(e.ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id=$1 AND source_module='MFG' AND source_document_type='ORDER_COST_ABSORPTION'`, e.tn).Scan(&absorption))
	if absorption != 0 {
		t.Fatal("previously accounted labor posted twice")
	}
	trace, err := e.flow.Trace(e.ctx, e.tn, o)
	e.must(err)
	eq(t, "allocated WIP", trace.InProcess, "0")
	eq(t, "previous labor", trace.Labor, "100")
}

func TestPostingUsesOnlyCallerConnection(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	o := e.order("1", "absorb")
	cfg := e.db.Config()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(e.ctx, cfg)
	e.must(err)
	defer pool.Close()
	engine := posting.NewEngine(accrepo.NewPostingRepo(pool))
	flow := usecase.NewCostFlow(pool, transactions.NewService(pool, engine), engine)
	issue, err := e.issues.Create(e.ctx, e.tn, usecase.CreateIssueInput{ProductionOrderID: o, Items: []usecase.CreateIssueItemInput{{ProductID: e.rawP, Quantity: dec("1"), Unit: "عدد"}}})
	e.must(err)
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Second)
	defer cancel()
	e.must(flow.PostIssue(ctx, e.tn, e.user, issue.ID))
	e.cost(o, "labor", "15")
	var receipt uuid.UUID
	e.must(e.db.QueryRow(e.ctx, `INSERT INTO production_receipts(tenant_id,production_order_id,receipt_no,receipt_date,quantity)VALUES($1,$2,'PR-ONE-CONNECTION',$3,1)RETURNING id`, e.tn, o, date(3)).Scan(&receipt))
	e.must(flow.PostReceipt(ctx, e.tn, e.user, receipt))
	trace, err := flow.Trace(ctx, e.tn, o)
	e.must(err)
	eq(t, "single-connection WIP", trace.InProcess, "0")
}
