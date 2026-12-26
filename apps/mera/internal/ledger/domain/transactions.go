package domain

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	ErrTransactionDay         Invalid = "Invalid day"
	ErrTransactionAmount      Invalid = "The amount of a transaction can't be zero or too large"
	ErrTransactionDescription Invalid = "The description can have up to 500 characters"
	// ErrSetAmountDay refuses a set amount whose transaction wouldn't count in the month.
	ErrSetAmountDay    Invalid = "The transaction can't be later than the month whose balance it sets"
	ErrContributionDay Invalid = "The day of a contribution has to stay in its month"
	ErrPairItself      Invalid = "An item can't be paired with itself"

	ErrTransactionExists Conflict = "Another transaction already has this ID"
	ErrNoTransaction     Conflict = "The transaction no longer exists"
)

// maxTransactionDescription leaves room for every note about a difference that the typed
// balances had.
const maxTransactionDescription = 500

// Transaction raises or lowers the balance of an item on a day.
type Transaction struct {
	ID     string
	ItemID string
	// Day is a date, as YYYY-MM-DD.
	Day string
	// AmountGrosz lowers the balance when negative. For a debt that is a repayment.
	AmountGrosz int64
	// Description may be empty.
	Description string
	// IsOpening marks the item's first transaction, which holds the balance it starts with.
	// Only it and a contribution can be zero.
	IsOpening bool
	// Contribution is given when the transaction is an amount recorded in Budżet. It is
	// edited in both places, and removed only there.
	Contribution *Contribution
	// Pair is empty for a transaction on its own.
	Pair Pair
}

// Pair is the other one of two transactions that are one change: a transfer, or a
// skarbonka's transaction that is recorded on what backs it too. They have the same day and
// description, and are changed and deleted together.
type Pair struct {
	ID          string
	ItemID      string
	AmountGrosz int64
}

// Contribution is the budget entry behind a transaction.
type Contribution struct {
	EntryID   string
	EntryName string
}

// Month returns the month of the transaction's day.
func (t Transaction) Month() string { return t.Day[:len("2006-01")] }

// checked returns the transaction with its description trimmed, or refuses it.
func (t Transaction) checked() (Transaction, error) {
	if t.AmountGrosz == 0 && !t.IsOpening && t.Contribution == nil || t.AmountGrosz < -maxAmountGrosz || t.AmountGrosz > maxAmountGrosz {
		return Transaction{}, ErrTransactionAmount
	}
	return t.described()
}

// described is checked for a transaction whose amount Mera works out.
func (t Transaction) described() (Transaction, error) {
	if _, err := time.Parse(time.DateOnly, t.Day); err != nil || !hasYear(t.Day) {
		return Transaction{}, ErrTransactionDay
	}
	t.Description = strings.TrimSpace(t.Description)
	if utf8.RuneCountInString(t.Description) > maxTransactionDescription {
		return Transaction{}, ErrTransactionDescription
	}
	return t, nil
}

// DefaultDay returns the day of a transaction that is recorded in month without choosing
// one: today, or the day of the month that is closest to it.
func DefaultDay(month string, today time.Time) string {
	first, _ := ParseMonth(month)
	switch now := today.Format("2006-01"); {
	case month < now:
		return first.AddDate(0, 1, -1).Format(time.DateOnly)
	case month > now:
		return first.Format(time.DateOnly)
	default:
		return today.Format(time.DateOnly)
	}
}

// Transactions are the contributions, and then the others in the order they were added.
type Transactions []Transaction

// of returns the transactions of one item.
func (t Transactions) of(itemID string) Transactions {
	return t.where(func(each Transaction) bool { return each.ItemID == itemID })
}

func (t Transactions) where(matches func(Transaction) bool) Transactions {
	var found Transactions
	for _, each := range t {
		if matches(each) {
			found = append(found, each)
		}
	}
	return found
}

// opening returns an item's opening transaction, or nil.
func (t Transactions) opening() *Transaction {
	at := slices.IndexFunc(t, func(each Transaction) bool { return each.IsOpening })
	if at < 0 {
		return nil
	}
	return &t[at]
}

// sum returns what an item's transactions through the end of a month add up to.
func (t Transactions) sum(month string) int64 {
	var sum int64
	for _, each := range t {
		if each.Month() <= month {
			sum += each.AmountGrosz
		}
	}
	return sum
}

// balance returns an item's balance at the end of a month, or nil before its opening
// transaction.
func (t Transactions) balance(month string) *int64 {
	if opening := t.opening(); opening == nil || opening.Month() > month {
		return nil
	}
	return new(t.sum(month))
}

// in returns an item's transactions of a month by day, the opening one first.
func (t Transactions) in(month string) Transactions {
	found := t.where(func(each Transaction) bool { return each.Month() == month })
	slices.SortStableFunc(found, func(a, b Transaction) int {
		if a.IsOpening != b.IsOpening {
			if a.IsOpening {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Day, b.Day)
	})
	return found
}

// first returns the month of the earliest transaction, or nil.
func (t Transactions) first() *string {
	if len(t) == 0 {
		return nil
	}
	return new(slices.MinFunc(t, func(a, b Transaction) int { return cmp.Compare(a.Day, b.Day) }).Month())
}

// with returns the transactions with one put in place of the one with its ID, or added.
func (t Transactions) with(changed Transaction) Transactions {
	next := slices.Clone(t)
	if at := next.index(changed.ID); at >= 0 {
		next[at] = changed
		return next
	}
	return append(next, changed)
}

// index finds a transaction that isn't a contribution, whose ID is that of its entry.
func (t Transactions) index(id string) int {
	return slices.IndexFunc(t, func(each Transaction) bool { return each.ID == id && each.Contribution == nil })
}

// contribution finds what an entry contributed in a month.
func (t Transactions) contribution(entryID, month string) int {
	return slices.IndexFunc(t, func(each Transaction) bool {
		return each.Contribution != nil && each.Contribution.EntryID == entryID && each.Month() == month
	})
}

// Book is what a change of an item's transactions has to fit.
type Book struct {
	Items        SaldaItems
	Holdings     HoldingPeriods
	Transactions Transactions
	Finished     FinishedMonths
}

// Add returns a deposit or a withdrawal to store, and the other one of its pair, if any.
// The ID and the item of the pair say which one that is to be. It returns nothing when the
// same one was already added.
func (b Book) Add(added Transaction) (Transactions, error) {
	added, err := added.checked()
	if err != nil {
		return nil, err
	}
	if at := b.Transactions.index(added.ID); at >= 0 {
		before := b.Transactions[at]
		before.Pair = Pair{ID: added.Pair.ID, ItemID: before.Pair.ItemID}
		if before != added {
			return nil, ErrTransactionExists
		}
		return nil, nil
	}
	if added.Pair == (Pair{}) {
		fitting, err := b.fit(added)
		if err != nil {
			return nil, err
		}
		return Transactions{*fitting}, nil
	}
	return b.addPair(added)
}

// addPair works out the other transaction of a new pair.
func (b Book) addPair(added Transaction) (Transactions, error) {
	if added.Pair.ItemID == added.ItemID {
		return nil, ErrPairItself
	}
	item, err := b.Items.ActiveIn(added.ItemID, added.Month())
	if err != nil {
		return nil, err
	}
	link, err := b.link(added.ItemID, added.Pair.ItemID, added.Month())
	if err != nil {
		return nil, err
	}
	if link == backing && item.Kind != Skarbonka {
		// It would look like a transfer to the skarbonka, which this isn't.
		return nil, Refused{Reason: PairNotAllowed, Month: added.Month()}
	}
	added.Pair.AmountGrosz = added.AmountGrosz
	if link == opposite {
		added.Pair.AmountGrosz = -added.AmountGrosz
	}
	both := Transactions{added, added.other()}
	for _, each := range both {
		of := b.Transactions.of(each.ItemID)
		if err := b.check(each.ItemID, of, of.with(each), each.Month(), each.Month()); err != nil {
			return nil, b.about(each.ItemID, added.ItemID, err)
		}
	}
	return both, nil
}

// other returns the other transaction of a pair.
func (t Transaction) other() Transaction {
	return Transaction{
		ID: t.Pair.ID, ItemID: t.Pair.ItemID, Day: t.Day, AmountGrosz: t.Pair.AmountGrosz, Description: t.Description,
		Pair: Pair{ID: t.ID, ItemID: t.ItemID, AmountGrosz: t.AmountGrosz},
	}
}

// pairLink says how a pair moves the balances of its two items.
type pairLink int

const (
	// opposite is a transfer that raises one balance and lowers the other.
	opposite pairLink = iota
	// repaying is a transfer between a debt and something owned, which moves both the same way.
	repaying
	// backing is a skarbonka's transaction on what backs it, which moves both the same way.
	backing
)

// link returns how a pair joins two items in a month, or refuses items that none can join.
// A transfer needs two items that count in net worth, or two skarbonki that don't.
func (b Book) link(itemID, otherID, month string) (pairLink, error) {
	refused := Refused{Reason: PairNotAllowed, Month: month}
	item, err := b.Items.ActiveIn(itemID, month)
	if err != nil {
		return 0, refused
	}
	other, err := b.Items.ActiveIn(otherID, month)
	if err != nil {
		return 0, refused
	}
	itemPeriod, _ := b.Holdings.in(itemID, month)
	otherPeriod, _ := b.Holdings.in(otherID, month)
	switch {
	case slices.Contains(itemPeriod.HoldingIDs, otherID), slices.Contains(otherPeriod.HoldingIDs, itemID):
		return backing, nil
	case (len(itemPeriod.HoldingIDs) == 0) != (len(otherPeriod.HoldingIDs) == 0):
		return 0, refused
	case (item.Kind == Liability) != (other.Kind == Liability):
		return repaying, nil
	}
	return opposite, nil
}

// about names the item in a refusal when it isn't the one that the owner is changing.
func (b Book) about(itemID, changedID string, err error) error {
	var refused Refused
	if itemID == changedID || !errors.As(err, &refused) || refused.Reason == MonthFinished {
		return err
	}
	item, _ := b.Items.find(itemID)
	refused.Item = item.Name
	return refused
}

// fit returns a new transaction once it fits its item.
func (b Book) fit(added Transaction) (*Transaction, error) {
	of := b.Transactions.of(added.ItemID)
	if err := b.check(added.ItemID, of, of.with(added), added.Month(), added.Month()); err != nil {
		return nil, err
	}
	return &added, nil
}

// SetAmount returns the transaction that makes an item's balance at the end of month the
// given one, whatever its day: the difference, or the opening transaction of an item
// without a balance. It returns nil when the item already has that balance.
func (b Book) SetAmount(month string, balanceGrosz int64, set Transaction) (*Transaction, error) {
	if err := CheckMonth(month); err != nil {
		return nil, err
	}
	item, err := b.Items.ActiveIn(set.ItemID, month)
	if err != nil {
		return nil, err
	}
	if err := item.Kind.CheckAmount(balanceGrosz); err != nil {
		return nil, err
	}
	if set, err = set.described(); err != nil {
		return nil, err
	}
	if set.Month() > month {
		return nil, ErrSetAmountDay
	}
	if err := b.Finished.CheckBalances(set.Month()); err != nil {
		return nil, err
	}
	of := b.Transactions.of(set.ItemID)
	opening := of.opening()
	set.IsOpening = opening == nil
	set.AmountGrosz = balanceGrosz - of.sum(month)
	switch {
	case opening != nil && opening.Month() > month:
		return nil, Refused{Reason: BeforeOpening, Month: opening.Month()}
	case opening != nil && set.AmountGrosz == 0:
		return nil, nil
	case b.Transactions.index(set.ID) >= 0:
		return nil, ErrTransactionExists
	}
	return b.fit(set)
}

// TransactionEdit is what to change in a transaction. What is nil stays as it is, so that
// an edit never undoes another one that it knows nothing about.
type TransactionEdit struct {
	AmountGrosz *int64
	Day         *string
	Description *string
}

// of returns the transaction with the edit made, or refuses it.
func (e TransactionEdit) of(edited Transaction) (Transaction, error) {
	if e.AmountGrosz != nil {
		edited.AmountGrosz = *e.AmountGrosz
	}
	if e.Day != nil {
		edited.Day = *e.Day
	}
	if e.Description != nil {
		edited.Description = *e.Description
	}
	return edited.checked()
}

// Edit returns a transaction with the edit made, and the other one of its pair, if any.
func (b Book) Edit(itemID, id string, edit TransactionEdit) (Transactions, error) {
	of := b.Transactions.of(itemID)
	at := of.index(id)
	if at < 0 {
		return nil, ErrNoTransaction
	}
	before := of[at]
	edited, err := edit.of(before)
	if err != nil {
		return nil, err
	}
	if err := b.check(itemID, of, of.with(edited), before.Month(), edited.Month()); err != nil {
		return nil, err
	}
	if before.Pair == (Pair{}) {
		return Transactions{edited}, nil
	}
	edited.Pair.AmountGrosz = edited.AmountGrosz
	if before.Pair.AmountGrosz != before.AmountGrosz {
		edited.Pair.AmountGrosz = -edited.AmountGrosz
	}
	other := edited.other()
	if edited.Month() != before.Month() {
		// What backs a skarbonka can differ there, and with it what the pair would mean.
		link, err := b.link(itemID, other.ItemID, edited.Month())
		if err != nil {
			return nil, err
		}
		if (link == opposite) != (edited.AmountGrosz != other.AmountGrosz) {
			return nil, Refused{Reason: PairNotAllowed, Month: edited.Month()}
		}
	}
	of = b.Transactions.of(other.ItemID)
	if err := b.check(other.ItemID, of, of.with(other), before.Month(), edited.Month()); err != nil {
		return nil, b.about(other.ItemID, itemID, err)
	}
	return Transactions{edited, other}, nil
}

// EditContribution returns what an entry contributed to an item in a month with the edit
// made. Budżet limits its amount too: see BudgetEntries.CheckRecording.
func (b Book) EditContribution(month, itemID, entryID string, edit TransactionEdit) (Transaction, error) {
	at := b.Transactions.contribution(entryID, month)
	if at < 0 || b.Transactions[at].ItemID != itemID {
		return Transaction{}, ErrNoTransaction
	}
	edited, err := edit.of(b.Transactions[at])
	if err != nil {
		return Transaction{}, err
	}
	if edited.Month() != month {
		return Transaction{}, ErrContributionDay
	}
	if err := b.Finished.CheckBalances(month); err != nil {
		return Transaction{}, err
	}
	after := slices.Clone(b.Transactions)
	after[at] = edited
	return edited, b.checkDeleted(itemID, b.Transactions.of(itemID), after.of(itemID))
}

// ContributionChange is an amount that Budżet is to record for an entry in a month, in place
// of the one that it has recorded, if any.
type ContributionChange struct {
	EntryID string
	// AmountGrosz is nil when the recorded amount is cleared.
	AmountGrosz *int64
	// ItemID is nil when the amount goes to no item.
	ItemID *string
}

// CheckContributions refuses amounts that Budżet is to record in a month when their items
// can't take all of them. The conversion of typed balances left contributions from before an
// opening transaction, which can still change.
func (b Book) CheckContributions(month string, changes []ContributionChange) error {
	after := slices.Clone(b.Transactions)
	var itemIDs []string
	for _, change := range changes {
		before := ""
		if at := after.contribution(change.EntryID, month); at >= 0 {
			before = after[at].ItemID
			itemIDs = append(itemIDs, before)
			after = slices.Delete(after, at, at+1)
		}
		if change.AmountGrosz == nil || change.ItemID == nil {
			continue
		}
		itemID := *change.ItemID
		if opening := b.Transactions.of(itemID).opening(); itemID != before && opening != nil && month < opening.Month() {
			return b.about(itemID, "", Refused{Reason: ContributionBeforeOpening, Month: opening.Month()})
		}
		itemIDs = append(itemIDs, itemID)
		after = append(after, Transaction{
			ID: change.EntryID, ItemID: itemID, Day: month + "-01", AmountGrosz: *change.AmountGrosz, Contribution: &Contribution{EntryID: change.EntryID},
		})
	}
	for _, itemID := range itemIDs {
		if err := b.checkDeleted(itemID, b.Transactions.of(itemID), after.of(itemID)); err != nil {
			return b.about(itemID, "", err)
		}
	}
	return nil
}

// Delete returns a transaction to delete, and the other one of its pair, if any. It refuses
// when something still needs one of them.
func (b Book) Delete(itemID, id string) (Transactions, error) {
	at := b.Transactions.of(itemID).index(id)
	if at < 0 {
		return nil, ErrNoTransaction
	}
	deleted := Transactions{b.Transactions.of(itemID)[at]}
	if deleted[0].Pair != (Pair{}) {
		deleted = append(deleted, deleted[0].other())
	}
	for _, each := range deleted {
		of := b.Transactions.of(each.ItemID)
		at := of.index(each.ID)
		if err := b.check(each.ItemID, of, slices.Delete(slices.Clone(of), at, at+1), each.Month(), each.Month()); err != nil {
			return nil, b.about(each.ItemID, itemID, err)
		}
	}
	return deleted, nil
}

// check refuses a change of an item's transactions from before to after. The changed one
// leaves the month from and goes to the month to.
func (b Book) check(itemID string, before, after Transactions, from, to string) error {
	if err := b.Finished.CheckBalances(min(from, to)); err != nil {
		return err
	}
	item, err := b.Items.ActiveIn(itemID, to)
	if err != nil {
		return err
	}
	if err := checkOpening(before, after, to); err != nil {
		return err
	}
	if item.Kind == Liability {
		if err := after.checkDebt(min(from, to)); err != nil {
			return err
		}
	}
	return b.checkDeleted(itemID, before, after)
}

// checkDeleted refuses a change of an item's transactions that leaves a balance in an item
// that is deleted by then, where nothing shows it any more. One that the conversion of typed
// balances left there can stay, or come closer to zero.
func (b Book) checkDeleted(itemID string, before, after Transactions) error {
	item, _ := b.Items.find(itemID)
	if item.RetiredFrom == nil {
		return nil
	}
	var was, left int64
	last := monthBefore(*item.RetiredFrom)
	if balance := before.balance(last); balance != nil {
		was = *balance
	}
	if balance := after.balance(last); balance != nil {
		left = *balance
	}
	if left < min(was, 0) || left > max(was, 0) {
		return Refused{Reason: DeletedWithBalance, Month: *item.RetiredFrom}
	}
	return nil
}

// checkOpening refuses a change that would leave a transaction without a balance to change.
func checkOpening(before, after Transactions, to string) error {
	was, is := before.opening(), after.opening()
	if was == nil {
		if is == nil && len(after) > len(before) {
			return Refused{Reason: NoBalance}
		}
		return nil
	}
	others := after.where(func(each Transaction) bool { return !each.IsOpening })
	if is == nil {
		if needed := others.first(); needed != nil {
			return Refused{Reason: OpeningNeeded, Month: *needed}
		}
		return nil
	}
	if was.Month() == is.Month() {
		// The conversion of typed balances left some before the opening one, which can stay.
		if to < is.Month() && len(after.in(to)) > len(before.in(to)) {
			return Refused{Reason: BeforeOpening, Month: is.Month()}
		}
		return nil
	}
	without := others.where(func(each Transaction) bool { return each.Month() >= was.Month() && each.Month() < is.Month() })
	if needed := without.first(); needed != nil {
		return Refused{Reason: OpeningNeeded, Month: *needed}
	}
	return nil
}

// checkDebt refuses a debt whose balance goes below zero in a month from from on.
func (t Transactions) checkDebt(from string) error {
	months := []string{from}
	for _, each := range t {
		if each.Month() > from {
			months = append(months, each.Month())
		}
	}
	slices.Sort(months)
	for _, month := range months {
		if balance := t.balance(month); balance != nil && *balance < 0 {
			return Refused{Reason: DebtBelowZero, Month: month}
		}
	}
	return nil
}
