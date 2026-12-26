package app

import (
	"context"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
)

// BillStore is the storage port for Opłaty.
type BillStore interface {
	// Bills returns every opłata in their order, with the Salda items they link to.
	Bills(ctx context.Context) (domain.Bills, error)
	// SaldaItem returns an item of Salda, or nil when there is none with that ID.
	SaldaItem(ctx context.Context, id string) (*domain.SaldaItem, error)
	// AddBill puts an opłata after every other one, whatever its Position.
	AddBill(ctx context.Context, bill domain.Bill) error
	// SaveBill overwrites everything of an opłata but its place.
	SaveBill(ctx context.Context, bill domain.Bill) error
	DeleteBill(ctx context.Context, id string) error
	SetBillPlaces(ctx context.Context, places []domain.Place) error
}

// Bills holds the use cases of Opłaty.
type Bills struct {
	store        BillStore
	transactions Transactions
	now          func() time.Time
}

// NewBills returns the use cases of Opłaty over store. now says which month is the
// current one.
func NewBills(store BillStore, transactions Transactions, now func() time.Time) *Bills {
	return &Bills{store: store, transactions: transactions, now: now}
}

// CurrentPlan returns the opłaty as they stand in the current month.
func (b *Bills) CurrentPlan(ctx context.Context) (domain.BillsPlan, error) {
	return b.planOn(ctx, b.now())
}

// Plan returns the opłaty as they stand in a month (YYYY-MM).
func (b *Bills) Plan(ctx context.Context, month string) (domain.BillsPlan, error) {
	first, err := domain.ParseMonth(month)
	if err != nil {
		return domain.BillsPlan{}, err
	}
	return b.planOn(ctx, first)
}

func (b *Bills) planOn(ctx context.Context, day time.Time) (domain.BillsPlan, error) {
	bills, err := b.store.Bills(ctx)
	if err != nil {
		return domain.BillsPlan{}, err
	}
	return domain.PlanBills(day, bills), nil
}

// AmountDue returns what all the opłaty charge in a month.
func (b *Bills) AmountDue(ctx context.Context, month string) (int64, error) {
	plan, err := b.Plan(ctx, month)
	return plan.AmountDueGrosz, err
}

// Add adds an opłata after the others.
func (b *Bills) Add(ctx context.Context, id string, plan domain.BillPlan) error {
	return b.change(ctx, func(ctx context.Context, bills domain.Bills) error {
		linked, err := b.linkedItem(ctx, plan)
		if err != nil {
			return err
		}
		bill, err := bills.Add(id, plan, linked)
		if err != nil {
			return err
		}
		return b.store.AddBill(ctx, bill)
	})
}

// ChangePlan overwrites an opłata's plan.
func (b *Bills) ChangePlan(ctx context.Context, id string, plan domain.BillPlan) error {
	return b.change(ctx, func(ctx context.Context, bills domain.Bills) error {
		linked, err := b.linkedItem(ctx, plan)
		if err != nil {
			return err
		}
		bill, err := bills.ChangePlan(id, plan, linked)
		if err != nil {
			return err
		}
		return b.store.SaveBill(ctx, bill)
	})
}

// Delete deletes an opłata for good.
func (b *Bills) Delete(ctx context.Context, id string) error {
	return b.change(ctx, func(ctx context.Context, bills domain.Bills) error {
		if _, err := bills.Find(id); err != nil {
			return err
		}
		return b.store.DeleteBill(ctx, id)
	})
}

// Reorder puts the listed opłaty in the order of ids, within the places they hold.
func (b *Bills) Reorder(ctx context.Context, ids []string) error {
	return b.change(ctx, func(ctx context.Context, bills domain.Bills) error {
		places, err := bills.Reorder(ids)
		if err != nil {
			return err
		}
		return b.store.SetBillPlaces(ctx, places)
	})
}

func (b *Bills) linkedItem(ctx context.Context, plan domain.BillPlan) (*domain.SaldaItem, error) {
	if plan.LinkedItemID == nil {
		return nil, nil
	}
	return b.store.SaldaItem(ctx, *plan.LinkedItemID)
}

// change runs work on the opłaty in the transaction they were read in.
func (b *Bills) change(ctx context.Context, work func(ctx context.Context, bills domain.Bills) error) error {
	return b.transactions.InTransaction(ctx, func(ctx context.Context) error {
		bills, err := b.store.Bills(ctx)
		if err != nil {
			return err
		}
		return work(ctx, bills)
	})
}
