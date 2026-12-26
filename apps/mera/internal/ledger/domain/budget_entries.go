package domain

import (
	"maps"
	"slices"
	"time"
)

const (
	ErrEntryRepeated      Invalid = "Each entry may appear only once"
	ErrSuggestionRepeated Invalid = "Each budget entry can be confirmed only once per request"

	ErrEntryUnknown Conflict = "Unknown budget entry"
	// ErrEntryConflict refuses what an entry can't take in a month.
	ErrEntryConflict     Conflict = "The budget entry or amount conflicts with the current budget"
	ErrRuleMonthFinished Conflict = "The rule would change a finished month"
	ErrBillsEntry        Conflict = "The opłaty entry follows Opłaty and can't be changed"
)

// BudgetEntry is a budget entry over all months. Entry is the same one in one month.
type BudgetEntry struct {
	ID         string
	Name       string
	Direction  Direction
	ActiveFrom string
	// RetiredFrom is the first month without the entry.
	RetiredFrom *string
	// Imported entries come from the Excel history. Their rules and destinations count
	// only in the very month they are dated, and not in later ones.
	Imported bool
	// Rules and Destinations are dated by the month they start in, first to last.
	Rules        []DatedRule
	Destinations []DatedDestination
	// Position orders the entries.
	Position int64
}

// DatedRule is a rule that applies from a month on.
type DatedRule struct {
	From string
	Rule
}

// DatedDestination is the Salda item that an entry's amounts go to from a month on, or nil
// for none.
type DatedDestination struct {
	From   string
	ItemID *string
}

// EntryAmounts is what is stored for an entry in one month. Entry says what each is.
type EntryAmounts struct {
	PlannedOverrideGrosz  *int64
	RecordedAmountGrosz   *int64
	RecordedDestinationID *string
}

// ruleFrom returns the rule that starts in a month, or nil.
func (e BudgetEntry) ruleFrom(month string) *Rule {
	for _, rule := range e.Rules {
		if rule.From == month {
			return &rule.Rule
		}
	}
	return nil
}

// ruleIn returns the rule that applies in a month, or nil when the entry isn't in its budget.
func (e BudgetEntry) ruleIn(month string) *Rule {
	if e.retiredBy(month) {
		return nil
	}
	if e.Imported {
		return e.ruleFrom(month)
	}
	var applies *Rule
	for _, rule := range e.Rules {
		if rule.From <= month {
			applies = &rule.Rule
		}
	}
	return applies
}

// destinationIn returns the item that amounts recorded in a month for the first time go to.
func (e BudgetEntry) destinationIn(month string) *string {
	var applies *string
	for _, destination := range e.Destinations {
		if destination.From == month || destination.From < month && !e.Imported {
			applies = destination.ItemID
		}
	}
	return applies
}

// nextDestination returns the first month after month that a destination starts in, or forever.
func (e BudgetEntry) nextDestination(month string) string {
	for _, destination := range e.Destinations {
		if destination.From > month {
			return destination.From
		}
	}
	return forever
}

// goesTo returns the item that the entry's amount of a month goes to. A recorded one stays
// where it went, whatever the entry says now.
func (e BudgetEntry) goesTo(month string, stored EntryAmounts) *string {
	if stored.RecordedAmountGrosz != nil {
		return stored.RecordedDestinationID
	}
	return e.destinationIn(month)
}

func (e BudgetEntry) retiredBy(month string) bool {
	return e.RetiredFrom != nil && *e.RetiredFrom <= month
}

// BudgetEntries are all budget entries, in their order.
type BudgetEntries []BudgetEntry

// In returns the entries of a month's budget, with their amounts. items name where they go.
func (b BudgetEntries) In(month string, amounts map[string]EntryAmounts, items SaldaItems) []Entry {
	var entries []Entry
	for _, entry := range b {
		rule := entry.ruleIn(month)
		if rule == nil {
			continue
		}
		stored := amounts[entry.ID]
		row := Entry{
			ID: entry.ID, Name: entry.Name, Direction: entry.Direction, Rule: *rule, Imported: entry.Imported,
			PlannedOverrideGrosz: stored.PlannedOverrideGrosz, RecordedAmountGrosz: stored.RecordedAmountGrosz,
		}
		if itemID := entry.goesTo(month, stored); itemID != nil {
			item, _ := items.find(*itemID)
			row.Destination = &Destination{ID: *itemID, Name: item.Name}
		}
		entries = append(entries, row)
	}
	return entries
}

// WithAmountDue plans the opłaty entry of an open month, given the month's stored amounts by
// entry ID and what the opłaty charge in it.
func WithAmountDue(amounts map[string]EntryAmounts, dueGrosz int64) map[string]EntryAmounts {
	amounts = maps.Clone(amounts)
	entry := amounts[BillsEntryID]
	entry.PlannedOverrideGrosz = &dueGrosz
	amounts[BillsEntryID] = entry
	return amounts
}

// find returns the entry with this ID, or an empty one, which is in no month's budget.
func (b BudgetEntries) find(id string) (entry BudgetEntry, found bool) {
	at := b.index(id)
	if at < 0 {
		return BudgetEntry{ID: id}, false
	}
	return b[at], true
}

// findEditable is find for a change of the entry or of its amounts, which the opłaty
// entry refuses: only its place can change.
func (b BudgetEntries) findEditable(id string) (entry BudgetEntry, found bool, err error) {
	if id == BillsEntryID {
		return BudgetEntry{}, false, ErrBillsEntry
	}
	entry, found = b.find(id)
	return entry, found, nil
}

func (b BudgetEntries) index(id string) int {
	return slices.IndexFunc(b, func(entry BudgetEntry) bool { return entry.ID == id })
}

// Add returns an entry to add from a month on, with its destination. The entry comes from
// NewEntry. It returns nil when the same entry was already added.
func (b BudgetEntries) Add(month string, entry Entry, items SaldaItems, finished FinishedMonths) (*BudgetEntry, error) {
	var itemID *string
	if entry.Destination != nil {
		itemID = &entry.Destination.ID
	}
	existing, found := b.find(entry.ID)
	if existing.ruleWouldChange(month, entry.Rule, finished) {
		return nil, ErrRuleMonthFinished
	}
	if found {
		rule := existing.ruleFrom(month)
		if existing.Name != entry.Name || existing.ActiveFrom != month || existing.Direction != entry.Direction ||
			rule == nil || !rule.same(entry.Rule) || !same(existing.destinationIn(month), itemID) {
			return nil, ErrEntryConflict
		}
		return nil, nil
	}
	added := BudgetEntry{
		ID: entry.ID, Name: entry.Name, Direction: entry.Direction, ActiveFrom: month,
		Rules: []DatedRule{{From: month, Rule: entry.Rule}},
	}
	if itemID != nil {
		with := append(slices.Clone(b), added)
		if err := with.CheckDestination(entry.ID, month, itemID, items, finished); err != nil {
			return nil, err
		}
		added.Destinations = []DatedDestination{{From: month, ItemID: itemID}}
	}
	return &added, nil
}

// ChangeRule refuses a rule that an entry can't follow from a month on.
func (b BudgetEntries) ChangeRule(id, month string, rule Rule, finished FinishedMonths) error {
	entry, found, err := b.findEditable(id)
	if err != nil {
		return err
	}
	if entry.ruleWouldChange(month, rule, finished) {
		return ErrRuleMonthFinished
	}
	switch {
	case !found || entry.ActiveFrom > month || entry.retiredBy(month),
		entry.Imported && (entry.ruleFrom(month) == nil || rule.Payday != nil):
		return ErrEntryConflict
	}
	return nil
}

// ruleWouldChange reports whether a new rule from a month on would apply in a finished month.
func (e BudgetEntry) ruleWouldChange(month string, rule Rule, finished FinishedMonths) bool {
	if current := e.ruleFrom(month); current != nil && current.same(rule) {
		return false
	}
	if e.Imported {
		return finished.Has(month)
	}
	until := forever
	for _, later := range e.Rules {
		if later.From > month {
			until = later.From
			break
		}
	}
	return finished.anyIn(month, until)
}

func (r Rule) same(other Rule) bool {
	return r.Kind == other.Kind && same(r.DefaultAmountGrosz, other.DefaultAmountGrosz) && same(r.Payday, other.Payday)
}

// Retire refuses to retire an entry from a month on. amountsAfter says that a later month
// has an amount for it.
func (b BudgetEntries) Retire(id, month string, amountsAfter bool, finished FinishedMonths) error {
	entry, found, err := b.findEditable(id)
	if err != nil {
		return err
	}
	if !found || entry.Imported || entry.ActiveFrom > month || entry.RetiredFrom != nil && *entry.RetiredFrom != month {
		return ErrEntryConflict
	}
	if err := finished.CheckBalances(month); err != nil {
		return err
	}
	if amountsAfter {
		return ErrEntryConflict
	}
	return nil
}

// CheckOverride refuses to override the planned amount of a month. Only fixed and imported
// entries can have an override.
func (b BudgetEntries) CheckOverride(id, month string, finished FinishedMonths) error {
	entry, _, err := b.findEditable(id)
	if err != nil {
		return err
	}
	rule := entry.ruleIn(month)
	if rule == nil || rule.Kind != Fixed && !entry.Imported {
		return ErrEntryConflict
	}
	return finished.CheckOpen(month)
}

// CheckRecording refuses to record an amount. amounts are the month's, by entry ID.
func (b BudgetEntries) CheckRecording(id, month string, amounts map[string]EntryAmounts, finished FinishedMonths) error {
	entry, _, err := b.findEditable(id)
	if err != nil {
		return err
	}
	if entry.ruleIn(month) == nil {
		return ErrEntryConflict
	}
	return b.checkContribution(id, month, amounts, finished)
}

// checkContribution refuses to change what an entry has recorded in a month that is
// finished. When it is a transaction of an item, no later month may be finished either.
func (b BudgetEntries) checkContribution(id, month string, amounts map[string]EntryAmounts, finished FinishedMonths) error {
	if b.Contribution(id, month, nil, amounts).ItemID != nil {
		return finished.CheckBalances(month)
	}
	return finished.CheckOpen(month)
}

// Contribution returns what recording an amount for an entry in a month changes, or clearing
// it without one. An amount that was recorded already stays where it went.
func (b BudgetEntries) Contribution(id, month string, amountGrosz *int64, amounts map[string]EntryAmounts) ContributionChange {
	entry, _ := b.find(id)
	return ContributionChange{EntryID: id, AmountGrosz: amountGrosz, ItemID: entry.goesTo(month, amounts[id])}
}

// CheckMoving refuses to move what an entry has recorded in a month to another item, or to
// none, when that changes a balance that can't change.
func (b BudgetEntries) CheckMoving(id, month string, itemID *string, amounts map[string]EntryAmounts, finished FinishedMonths) error {
	stored := amounts[id]
	if stored.RecordedAmountGrosz == nil || same(stored.RecordedDestinationID, itemID) {
		return nil
	}
	return finished.CheckBalances(month)
}

// Recording says which item a recorded amount becomes a transaction of, if any, and on
// which day.
type Recording struct {
	ItemID *string
	Day    string
}

// Recording returns where an amount that an entry records in a month for the first time goes.
func (b BudgetEntries) Recording(id, month string, today time.Time) Recording {
	entry, _ := b.find(id)
	return Recording{ItemID: entry.destinationIn(month), Day: DefaultDay(month, today)}
}

// ConfirmedAmount is a suggestion that the owner confirmed, as it was or edited.
type ConfirmedAmount struct {
	EntryID     string
	AmountGrosz int64
}

// CheckConfirmed refuses suggestions that would replace another recorded amount. amounts are
// the month's, by entry ID.
func (b BudgetEntries) CheckConfirmed(month string, confirmed []ConfirmedAmount, amounts map[string]EntryAmounts, finished FinishedMonths) error {
	ids := make([]string, 0, len(confirmed))
	for _, suggestion := range confirmed {
		ids = append(ids, suggestion.EntryID)
	}
	if repeats(ids) {
		return ErrSuggestionRepeated
	}
	if err := finished.CheckOpen(month); err != nil {
		return err
	}
	for _, suggestion := range confirmed {
		entry, _, err := b.findEditable(suggestion.EntryID)
		if err != nil {
			return err
		}
		rule, recorded := entry.ruleIn(month), amounts[entry.ID].RecordedAmountGrosz
		if rule == nil || recorded != nil && *recorded != suggestion.AmountGrosz {
			return ErrEntryConflict
		}
		if recorded == nil {
			if err := b.checkContribution(entry.ID, month, amounts, finished); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckDestination refuses an item that an entry's amounts can't go to from a month on. No
// item is always fine for an expense.
func (b BudgetEntries) CheckDestination(id, month string, itemID *string, items SaldaItems, finished FinishedMonths) error {
	entry, found, err := b.findEditable(id)
	if err != nil {
		return err
	}
	if !found || entry.Direction != Expense || entry.ActiveFrom > month || entry.retiredBy(month) ||
		entry.Imported && entry.ruleFrom(month) == nil {
		return ErrEntryConflict
	}
	if err := finished.CheckOpen(month); err != nil {
		return err
	}
	if itemID == nil {
		return nil
	}
	// The item has to last until the entry's next destination.
	until := entry.nextDestination(month)
	item, found := items.find(*itemID)
	if !found || item.Kind == Liability ||
		!item.activeThrough(month, until) && !(entry.Imported && item.activeIn(month)) {
		return ErrEntryConflict
	}
	return nil
}

// CheckFinishedDestinations refuses a destination from a month on that a finished month would
// follow, because the entry has nothing recorded there. recorded are the months that have.
func (b BudgetEntries) CheckFinishedDestinations(id, month string, itemID *string, recorded []string, finished FinishedMonths) error {
	entry, _ := b.find(id)
	if entry.Imported || same(entry.destinationIn(month), itemID) {
		return nil
	}
	until := entry.nextDestination(month)
	for _, at := range finished {
		if at >= month && at < until && entry.ruleIn(at) != nil && !slices.Contains(recorded, at) {
			return finished.refusal()
		}
	}
	return nil
}

// Rename returns an entry's new name as it is stored.
func (b BudgetEntries) Rename(id, name string) (string, error) {
	_, found, err := b.findEditable(id)
	if err != nil {
		return "", err
	}
	name, err = checkName(name)
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrEntryUnknown
	}
	return name, nil
}

// Reorder returns the places that put the listed entries in the order of ids, within the
// places they hold.
func (b BudgetEntries) Reorder(ids []string) ([]Place, error) {
	places := make([]Place, 0, len(b))
	for _, entry := range b {
		places = append(places, Place{ID: entry.ID, Position: entry.Position})
	}
	return reorder(places, ids, ErrEntryRepeated, ErrEntryUnknown)
}
