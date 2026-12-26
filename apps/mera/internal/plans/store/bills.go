package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/plans/domain"
	"github.com/MarekBleschke/dola/apps/mera/internal/platform/database"
)

// Bills keeps the opłaty. It reads the Salda items they link to from Salda's own table.
type Bills struct {
	db *sql.DB
}

// NewBills returns the store of the opłaty over db.
func NewBills(db *sql.DB) *Bills {
	return &Bills{db: db}
}

// billCharge is a charge as the charges column holds it.
type billCharge struct {
	Month       int   `json:"month"`
	AmountGrosz int64 `json:"amountGrosz"`
}

// weeklySchedule is a weekly schedule as the weekly column holds it.
type weeklySchedule struct {
	Weekday     domain.Weekday `json:"weekday"`
	AmountGrosz int64          `json:"amountGrosz"`
	Months      []time.Month   `json:"months"`
}

// Bills returns every opłata in their order, with the Salda items they link to.
func (s *Bills) Bills(ctx context.Context) (domain.Bills, error) {
	return database.QueryAll(ctx, s.db, "opłaty", scanBill, `
		SELECT bill.id, bill.name, bill.charges, bill.payment_day, bill.weekly, bill.linked_item_id, bill.payment_method, bill.position,
			item.id, item.name, item.kind, item.retired_from
		FROM plans_bills bill LEFT JOIN ledger_snapshot_items item ON item.id = bill.linked_item_id
		ORDER BY bill.position, bill.rowid`)
}

func scanBill(rows *sql.Rows) (bill domain.Bill, err error) {
	var charges string
	var weekly *string
	var itemID, itemName, itemKind, itemRetiredFrom *string
	if err := rows.Scan(&bill.ID, &bill.Name, &charges, &bill.PaymentDay, &weekly, &bill.LinkedItemID, &bill.PaymentMethod,
		&bill.Position, &itemID, &itemName, &itemKind, &itemRetiredFrom); err != nil {
		return bill, err
	}
	var stored []billCharge
	if err := json.Unmarshal([]byte(charges), &stored); err != nil {
		return bill, err
	}
	for _, charge := range stored {
		bill.Charges = append(bill.Charges, domain.BillCharge{Month: time.Month(charge.Month), AmountGrosz: charge.AmountGrosz})
	}
	if weekly != nil {
		var stored weeklySchedule
		if err := json.Unmarshal([]byte(*weekly), &stored); err != nil {
			return bill, err
		}
		bill.Weekly = new(domain.WeeklySchedule(stored))
	}
	if itemID != nil {
		bill.LinkedItem = &domain.SaldaItem{ID: *itemID, Name: *itemName, Kind: *itemKind, RetiredFrom: itemRetiredFrom}
	}
	return bill, nil
}

// SaldaItem returns an item of Salda, or nil when there is none with that ID.
func (s *Bills) SaldaItem(ctx context.Context, id string) (*domain.SaldaItem, error) {
	item := &domain.SaldaItem{ID: id}
	err := database.Connection(ctx, s.db).QueryRowContext(ctx, `SELECT name, kind, retired_from FROM ledger_snapshot_items WHERE id = ?`, id).
		Scan(&item.Name, &item.Kind, &item.RetiredFrom)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the Salda item of an opłata: %w", err)
	}
	return item, nil
}

// AddBill puts an opłata after every other one.
func (s *Bills) AddBill(ctx context.Context, bill domain.Bill) error {
	charges, weekly, err := encodeSchedule(bill.BillPlan)
	if err != nil {
		return err
	}
	return database.Exec(ctx, s.db, "adding an opłata", `
		INSERT INTO plans_bills (id, name, charges, payment_day, weekly, linked_item_id, payment_method, position)
		VALUES (?, ?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM plans_bills))`,
		bill.ID, bill.Name, charges, bill.PaymentDay, weekly, bill.LinkedItemID, bill.PaymentMethod)
}

// SaveBill overwrites everything of an opłata but its place.
func (s *Bills) SaveBill(ctx context.Context, bill domain.Bill) error {
	charges, weekly, err := encodeSchedule(bill.BillPlan)
	if err != nil {
		return err
	}
	return database.Exec(ctx, s.db, "saving an opłata", `
		UPDATE plans_bills SET name = ?, charges = ?, payment_day = ?, weekly = ?, linked_item_id = ?, payment_method = ? WHERE id = ?`,
		bill.Name, charges, bill.PaymentDay, weekly, bill.LinkedItemID, bill.PaymentMethod, bill.ID)
}

// encodeSchedule returns the charges and weekly columns. A monthly opłata has no weekly, and a
// weekly one has an empty list of charges.
func encodeSchedule(plan domain.BillPlan) (charges string, weekly *string, err error) {
	stored := make([]billCharge, 0, len(plan.Charges))
	for _, charge := range plan.Charges {
		stored = append(stored, billCharge{Month: int(charge.Month), AmountGrosz: charge.AmountGrosz})
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return "", nil, fmt.Errorf("encoding the charges of an opłata: %w", err)
	}
	if plan.Weekly == nil {
		return string(encoded), nil, nil
	}
	encodedWeekly, err := json.Marshal(weeklySchedule(*plan.Weekly))
	if err != nil {
		return "", nil, fmt.Errorf("encoding the weekly schedule of an opłata: %w", err)
	}
	return string(encoded), new(string(encodedWeekly)), nil
}

// DeleteBill deletes an opłata.
func (s *Bills) DeleteBill(ctx context.Context, id string) error {
	return database.Exec(ctx, s.db, "deleting an opłata", `DELETE FROM plans_bills WHERE id = ?`, id)
}

// SetBillPlaces moves opłaty to their places.
func (s *Bills) SetBillPlaces(ctx context.Context, places []domain.Place) error {
	return database.SetPlaces(ctx, s.db, places, "ordering opłaty", `UPDATE plans_bills SET position = ? WHERE id = ?`)
}
