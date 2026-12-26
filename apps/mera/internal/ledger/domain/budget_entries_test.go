package domain_test

import (
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

var (
	variable = domain.Rule{Kind: domain.Variable}
)

func from(month string, rule domain.Rule) domain.DatedRule {
	return domain.DatedRule{From: month, Rule: rule}
}

// dated is an expense that is active from its first rule on.
func dated(id string, rules ...domain.DatedRule) domain.BudgetEntry {
	return domain.BudgetEntry{ID: id, Name: "Entry " + id, Direction: domain.Expense, ActiveFrom: rules[0].From, Rules: rules}
}

func imported(entry domain.BudgetEntry) domain.BudgetEntry {
	entry.Imported = true
	return entry
}

func retired(entry domain.BudgetEntry, month string) domain.BudgetEntry {
	entry.RetiredFrom = &month
	return entry
}

func TestAMonthsBudgetHasTheRuleAndDestinationInForce(t *testing.T) {
	fwn, fwd := "fwn", "fwd"
	rent := dated("rent", from("2026-01", fixed(5)), from("2026-03", variable))
	rent.Destinations = []domain.DatedDestination{{From: "2026-01", ItemID: &fwn}, {From: "2026-03", ItemID: &fwd}}
	old := imported(dated("old", from("2026-01", fixed(6)), from("2026-03", variable)))
	old.Destinations = []domain.DatedDestination{{From: "2026-01", ItemID: &fwn}}
	entries := domain.BudgetEntries{rent, old, retired(dated("fees", from("2026-01", variable)), "2026-02")}
	items := domain.SaldaItems{{ID: fwn, Name: "FWN"}, {ID: fwd, Name: "FWD"}}

	row := func(entry domain.BudgetEntry, rule domain.Rule, destination *domain.Destination) domain.Entry {
		return domain.Entry{ID: entry.ID, Name: entry.Name, Direction: domain.Expense, Rule: rule, Imported: entry.Imported, Destination: destination}
	}
	toFWN, toFWD := &domain.Destination{ID: fwn, Name: "FWN"}, &domain.Destination{ID: fwd, Name: "FWD"}
	for month, want := range map[string][]domain.Entry{
		"2025-12": nil,
		"2026-01": {row(rent, fixed(5), toFWN), row(old, fixed(6), toFWN), row(entries[2], variable, nil)},
		"2026-02": {row(rent, fixed(5), toFWN)},
		// An imported destination counts only in its own month, like the rule.
		"2026-03": {row(rent, variable, toFWD), row(old, variable, nil)},
		"2026-04": {row(rent, variable, toFWD)},
	} {
		t.Run(month, func(t *testing.T) { requireEqual(t, entries.In(month, nil, items), want) })
	}
}

func TestAnEntrysTypeFollowsWhereItsAmountGoes(t *testing.T) {
	fwn, fwd := "fwn", "fwd"
	income, plain, linked := dated("income", from("2026-01", variable)), dated("plain", from("2026-01", variable)), dated("linked", from("2026-01", variable))
	income.Direction = domain.Income
	linked.Destinations = []domain.DatedDestination{{From: "2026-02", ItemID: &fwn}}
	went := func(itemID *string) domain.EntryAmounts {
		return domain.EntryAmounts{RecordedAmountGrosz: grosz(0), RecordedDestinationID: itemID}
	}
	to := func(itemID string) *domain.Destination { return &domain.Destination{ID: itemID} }
	for name, tt := range map[string]struct {
		entry       domain.BudgetEntry
		month       string
		amounts     domain.EntryAmounts
		want        domain.EntryType
		destination *domain.Destination
	}{
		"income":                              {income, "2026-02", domain.EntryAmounts{}, domain.IncomeEntry, nil},
		"linked to nothing":                   {plain, "2026-02", domain.EntryAmounts{}, domain.ExpenseEntry, nil},
		"linked, with nothing recorded":       {linked, "2026-02", domain.EntryAmounts{}, domain.ContributionEntry, to(fwn)},
		"linked, with only a plan":            {linked, "2026-02", domain.EntryAmounts{PlannedOverrideGrosz: grosz(5)}, domain.ContributionEntry, to(fwn)},
		"before it is linked":                 {linked, "2026-01", domain.EntryAmounts{}, domain.ExpenseEntry, nil},
		"recorded for another item":           {linked, "2026-02", went(&fwd), domain.ContributionEntry, to(fwd)},
		"recorded for none, and linked":       {linked, "2026-02", went(nil), domain.ExpenseEntry, nil},
		"recorded for one, linked to nothing": {plain, "2026-02", went(&fwd), domain.ContributionEntry, to(fwd)},
	} {
		t.Run(name, func(t *testing.T) {
			got := domain.BudgetEntries{tt.entry}.In(tt.month, map[string]domain.EntryAmounts{tt.entry.ID: tt.amounts}, nil)[0]
			requireEqual(t, got.Type(), tt.want)
			requireEqual(t, got.Destination, tt.destination)
		})
	}
}

func TestAddingAnEntryIsRepeatableAndLeavesFinishedMonthsAlone(t *testing.T) {
	entry := domain.Entry{ID: "rent", Name: "Entry rent", Direction: domain.Expense, Rule: fixed(5)}
	stored := domain.BudgetEntries{dated("rent", from("2026-02", fixed(5)))}
	finished := domain.FinishedMonths{"2026-03"}

	added, err := domain.BudgetEntries{}.Add("2026-04", entry, nil, finished)
	requireEqual(t, err, nil)
	want := dated("rent", from("2026-04", fixed(5)))
	requireEqual(t, added, &want)
	added, err = stored.Add("2026-02", entry, nil, finished)
	requireEqual(t, err, nil)
	requireEqual(t, added, (*domain.BudgetEntry)(nil))

	renamed, income, dearer := entry, entry, entry
	renamed.Name, income.Direction, dearer.Rule = "X", domain.Income, fixed(6)
	requireRefusals(t, map[string]struct{ got, want error }{
		"into a finished month":   {refusal(domain.BudgetEntries{}.Add("2026-03", entry, nil, finished)), domain.ErrRuleMonthFinished},
		"before a finished month": {refusal(domain.BudgetEntries{}.Add("2026-01", entry, nil, finished)), domain.ErrRuleMonthFinished},
		"under another name":      {refusal(stored.Add("2026-02", renamed, nil, finished)), domain.ErrEntryConflict},
		"in another direction":    {refusal(stored.Add("2026-02", income, nil, finished)), domain.ErrEntryConflict},
		"with another rule":       {refusal(stored.Add("2026-02", dearer, nil, nil)), domain.ErrEntryConflict},
		"from another month":      {refusal(stored.Add("2026-04", entry, nil, finished)), domain.ErrEntryConflict},
	})
}

func TestAnEntryIsAddedWithItsDestination(t *testing.T) {
	fwn, debt, later, retiring, may := "fwn", "debt", "later", "until-may", "2026-05"
	items := domain.SaldaItems{
		{ID: fwn, Kind: domain.Skarbonka, ActiveFrom: "2026-01"},
		{ID: debt, Kind: domain.Liability, ActiveFrom: "2026-01"},
		{ID: later, Kind: domain.Skarbonka, ActiveFrom: "2026-03"},
		{ID: retiring, Kind: domain.Skarbonka, ActiveFrom: "2026-01", RetiredFrom: &may},
	}
	entry := func(direction domain.Direction, item *string) domain.Entry {
		added := domain.Entry{ID: "rent", Name: "Entry rent", Direction: direction, Rule: variable}
		if item != nil {
			added.Destination = &domain.Destination{ID: *item}
		}
		return added
	}
	want := dated("rent", from("2026-02", variable))
	want.Destinations = []domain.DatedDestination{{From: "2026-02", ItemID: &fwn}}
	added, err := domain.BudgetEntries{}.Add("2026-02", entry(domain.Expense, &fwn), items, nil)
	requireEqual(t, err, nil)
	requireEqual(t, added, &want)

	stored := domain.BudgetEntries{want}
	added, err = stored.Add("2026-02", entry(domain.Expense, &fwn), items, nil)
	requireEqual(t, err, nil)
	requireEqual(t, added, (*domain.BudgetEntry)(nil))

	add := func(entries domain.BudgetEntries, direction domain.Direction, item *string) error {
		return refusal(entries.Add("2026-02", entry(direction, item), items, nil))
	}
	unknown := "nope"
	const no = domain.ErrEntryConflict
	requireRefusals(t, map[string]struct{ got, want error }{
		"income":                        {add(nil, domain.Income, &fwn), no},
		"to a debt":                     {add(nil, domain.Expense, &debt), no},
		"to nothing known":              {add(nil, domain.Expense, &unknown), no},
		"to an item that starts later":  {add(nil, domain.Expense, &later), no},
		"to an item that retires later": {add(nil, domain.Expense, &retiring), no},
		"again, to another item":        {add(stored, domain.Expense, &later), no},
		"again, to none":                {add(stored, domain.Expense, nil), no},
	})
}

func TestARuleChangesOnlyOpenMonths(t *testing.T) {
	entries := domain.BudgetEntries{
		dated("rent", from("2026-01", fixed(5)), from("2026-03", fixed(6))),
		imported(dated("old", from("2026-01", variable))),
	}
	change := func(id, month string, rule domain.Rule, finished ...string) error {
		return entries.ChangeRule(id, month, rule, finished)
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"replaced before the finished month": {change("rent", "2026-02", fixed(9), "2026-03"), nil},
		"in force in the finished month":     {change("rent", "2026-01", fixed(9), "2026-02"), domain.ErrRuleMonthFinished},
		"the last one":                       {change("rent", "2026-04", fixed(9), "2027-01"), domain.ErrRuleMonthFinished},
		"after the finished month":           {change("rent", "2026-04", fixed(9), "2026-03"), nil},
		"the same one again":                 {change("rent", "2026-03", fixed(6), "2026-03"), nil},
		"imported, in its month":             {change("old", "2026-01", fixed(9), "2026-01"), domain.ErrRuleMonthFinished},
		"imported, with a later one":         {change("old", "2026-01", fixed(9), "2026-02"), nil},
	})
}

func TestARuleNeedsAnEntryThatCanFollowIt(t *testing.T) {
	entries := domain.BudgetEntries{
		retired(dated("fees", from("2026-01", variable)), "2026-03"),
		imported(dated("old", from("2026-01", variable))),
	}
	change := func(id, month string, rule domain.Rule) error { return entries.ChangeRule(id, month, rule, nil) }
	requireRefusals(t, map[string]struct{ got, want error }{
		"before retiring":            {change("fees", "2026-02", fixed(1)), nil},
		"once retired":               {change("fees", "2026-03", fixed(1)), domain.ErrEntryConflict},
		"before it is active":        {change("fees", "2025-12", fixed(1)), domain.ErrEntryConflict},
		"unknown":                    {change("nope", "2026-01", fixed(1)), domain.ErrEntryConflict},
		"imported":                   {change("old", "2026-01", fixed(1)), nil},
		"imported, in no mapped one": {change("old", "2026-02", fixed(1)), domain.ErrEntryConflict},
		"imported, recurring weekly": {change("old", "2026-01", weekly(1, "friday")), domain.ErrEntryConflict},
	})
}

func TestRetiringAnEntryNeedsNothingAfterIt(t *testing.T) {
	entries := domain.BudgetEntries{dated("fees", from("2026-02", variable)), imported(dated("old", from("2026-02", variable))),
		retired(dated("gone", from("2026-02", variable)), "2026-04")}
	requireRefusals(t, map[string]struct{ got, want error }{
		"unused":                     {entries.Retire("fees", "2026-03", false, domain.FinishedMonths{"2026-02"}), nil},
		"again":                      {entries.Retire("gone", "2026-04", false, nil), nil},
		"again, from another month":  {entries.Retire("gone", "2026-03", false, nil), domain.ErrEntryConflict},
		"with later amounts":         {entries.Retire("fees", "2026-03", true, nil), domain.ErrEntryConflict},
		"in a finished month":        {entries.Retire("fees", "2026-03", false, domain.FinishedMonths{"2026-03"}), lockedBy("2026-03")},
		"before a finished month":    {entries.Retire("fees", "2026-03", false, domain.FinishedMonths{"2026-04", "2026-09"}), lockedBy("2026-09")},
		"with amounts in a finished": {entries.Retire("fees", "2026-03", true, domain.FinishedMonths{"2026-04"}), lockedBy("2026-04")},
		"before it is active":        {entries.Retire("fees", "2026-01", false, nil), domain.ErrEntryConflict},
		"imported":                   {entries.Retire("old", "2026-02", false, nil), domain.ErrEntryConflict},
		"unknown":                    {entries.Retire("nope", "2026-02", false, nil), domain.ErrEntryConflict},
	})
}

func TestWhichAmountsAnEntryTakes(t *testing.T) {
	entries := domain.BudgetEntries{
		dated("fixed", from("2026-02", fixed(1))), dated("variable", from("2026-02", variable)),
		retired(dated("gone", from("2026-02", fixed(1))), "2026-03"), imported(dated("old", from("2026-02", variable))),
	}
	const no = domain.ErrEntryConflict
	for name, tt := range map[string]struct {
		id, month           string
		override, recording error
	}{
		"fixed":                   {"fixed", "2026-03", nil, nil},
		"variable":                {"variable", "2026-03", no, nil},
		"not active yet":          {"fixed", "2026-01", no, no},
		"finished":                {"fixed", "2026-05", lockedBy("2026-05"), lockedBy("2026-05")},
		"retired":                 {"gone", "2026-03", no, no},
		"unknown":                 {"nope", "2026-03", no, no},
		"imported variable":       {"old", "2026-02", nil, nil},
		"imported, another month": {"old", "2026-03", no, no},
	} {
		if got := entries.CheckOverride(tt.id, tt.month, domain.FinishedMonths{"2026-05"}); got != tt.override {
			t.Errorf("%s: override %v, want %v", name, got, tt.override)
		}
		if got := entries.CheckRecording(tt.id, tt.month, nil, domain.FinishedMonths{"2026-05"}); got != tt.recording {
			t.Errorf("%s: recording %v, want %v", name, got, tt.recording)
		}
	}
}

func TestConfirmedSuggestionsKeepWhatIsRecorded(t *testing.T) {
	entries := domain.BudgetEntries{dated("a", from("2026-02", fixed(1))), dated("b", from("2026-02", variable))}
	amounts := map[string]domain.EntryAmounts{"b": {RecordedAmountGrosz: grosz(7)}}
	confirm := func(month string, confirmed ...domain.ConfirmedAmount) error {
		return entries.CheckConfirmed(month, confirmed, amounts, domain.FinishedMonths{"2026-03"})
	}
	a, same, other := domain.ConfirmedAmount{EntryID: "a", AmountGrosz: 5}, domain.ConfirmedAmount{EntryID: "b", AmountGrosz: 7}, domain.ConfirmedAmount{EntryID: "b", AmountGrosz: 0}
	requireRefusals(t, map[string]struct{ got, want error }{
		"blank and unchanged": {confirm("2026-02", a, same), nil},
		"another amount":      {confirm("2026-02", a, other), domain.ErrEntryConflict},
		"twice":               {confirm("2026-02", a, a), domain.ErrSuggestionRepeated},
		"unknown":             {confirm("2026-02", domain.ConfirmedAmount{EntryID: "nope"}), domain.ErrEntryConflict},
		"finished":            {confirm("2026-03", a), lockedBy("2026-03")},
	})
}

func TestADestinationLastsUntilTheNextOne(t *testing.T) {
	income := dated("income", from("2026-01", variable))
	income.Direction = domain.Income
	relinked := dated("relinked", from("2026-01", variable))
	relinked.Destinations = []domain.DatedDestination{{From: "2026-03"}}
	entries := domain.BudgetEntries{dated("savings", from("2026-01", variable)), relinked, income,
		imported(dated("old", from("2026-01", variable))), retired(dated("gone", from("2026-01", variable)), "2026-02")}
	april := "2026-04"
	items := domain.SaldaItems{
		{ID: "fwn", Kind: domain.Skarbonka, ActiveFrom: "2026-01"},
		{ID: "until-april", Kind: domain.Account, ActiveFrom: "2026-01", RetiredFrom: &april},
		{ID: "later", Kind: domain.Skarbonka, ActiveFrom: "2026-03"},
		{ID: "debt", Kind: domain.Liability, ActiveFrom: "2026-01"},
	}
	link := func(entry, month, item string) error {
		return entries.CheckDestination(entry, month, &item, items, domain.FinishedMonths{"2026-06"})
	}
	const no = domain.ErrEntryConflict
	requireRefusals(t, map[string]struct{ got, want error }{
		"a skarbonka":                    {link("savings", "2026-02", "fwn"), nil},
		"none":                           {entries.CheckDestination("savings", "2026-02", nil, items, nil), nil},
		"a debt":                         {link("savings", "2026-02", "debt"), no},
		"unknown":                        {link("savings", "2026-02", "nope"), no},
		"an item that starts later":      {link("savings", "2026-02", "later"), no},
		"an item that is retired later":  {link("savings", "2026-02", "until-april"), no},
		"retired after the next one":     {link("relinked", "2026-02", "until-april"), nil},
		"imported, to a retired item":    {link("old", "2026-01", "until-april"), nil},
		"imported, in no mapped month":   {link("old", "2026-02", "fwn"), no},
		"income":                         {link("income", "2026-02", "fwn"), no},
		"a retired entry":                {link("gone", "2026-02", "fwn"), no},
		"in a finished month":            {link("savings", "2026-06", "fwn"), lockedBy("2026-06")},
		"before a finished month":        {link("savings", "2026-05", "fwn"), nil},
		"an entry that isn't active yet": {link("savings", "2025-12", "fwn"), no},
		"an unknown entry":               {link("nope", "2026-02", "fwn"), no},
	})
}

func TestAContributionIsRecordedOnlyBeforeNoFinishedMonth(t *testing.T) {
	fwn := "fwn"
	linked := dated("linked", from("2026-01", variable))
	linked.Destinations = []domain.DatedDestination{{From: "2026-02", ItemID: &fwn}}
	entries := domain.BudgetEntries{linked, dated("plain", from("2026-01", variable))}
	went := func(itemID *string) map[string]domain.EntryAmounts {
		amounts := domain.EntryAmounts{RecordedAmountGrosz: grosz(5), RecordedDestinationID: itemID}
		return map[string]domain.EntryAmounts{"linked": amounts, "plain": amounts}
	}
	record := func(id, month string, amounts map[string]domain.EntryAmounts) error {
		return entries.CheckRecording(id, month, amounts, domain.FinishedMonths{"2026-03", "2026-04"})
	}
	move := func(itemID *string, month string, amounts map[string]domain.EntryAmounts) error {
		return entries.CheckMoving("linked", month, itemID, amounts, domain.FinishedMonths{"2026-03"})
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"new, to an item":          {record("linked", "2026-02", nil), lockedBy("2026-04")},
		"new, before the link":     {record("linked", "2026-01", nil), nil},
		"new, to none":             {record("plain", "2026-02", nil), nil},
		"stored for an item":       {record("plain", "2026-02", went(&fwn)), lockedBy("2026-04")},
		"stored for none":          {record("linked", "2026-02", went(nil)), nil},
		"after the finished ones":  {record("linked", "2026-05", nil), nil},
		"confirmed, to an item":    {entries.CheckConfirmed("2026-02", []domain.ConfirmedAmount{{EntryID: "linked"}}, nil, domain.FinishedMonths{"2026-03"}), lockedBy("2026-03")},
		"moved to an item":         {move(&fwn, "2026-02", went(nil)), lockedBy("2026-03")},
		"moved away from it":       {move(nil, "2026-02", went(&fwn)), lockedBy("2026-03")},
		"moved nowhere":            {move(&fwn, "2026-02", went(&fwn)), nil},
		"nothing to move":          {move(&fwn, "2026-02", nil), nil},
		"moved after the finished": {move(&fwn, "2026-04", went(nil)), nil},
	})
	requireEqual(t, entries.Recording("linked", "2026-02", time.Date(2026, time.March, 9, 0, 0, 0, 0, time.Local)),
		domain.Recording{ItemID: &fwn, Day: "2026-02-28"})
}

func TestADestinationReachesNoFinishedMonthThatHasNothingRecorded(t *testing.T) {
	fwn, fwd := "fwn", "fwd"
	linked := dated("linked", from("2026-01", variable))
	linked.Destinations = []domain.DatedDestination{{From: "2026-01", ItemID: &fwn}, {From: "2026-05", ItemID: &fwd}}
	entries := domain.BudgetEntries{linked, retired(dated("gone", from("2026-01", variable)), "2026-03"),
		imported(dated("old", from("2026-01", variable)))}
	check := func(id string, itemID *string, recorded []string, finished ...string) error {
		return entries.CheckFinishedDestinations(id, "2026-02", itemID, recorded, finished)
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"to none":                   {check("linked", nil, nil, "2026-03"), lockedBy("2026-03")},
		"to another item":           {check("linked", &fwd, nil, "2026-03"), lockedBy("2026-03")},
		"one of two recorded":       {check("linked", nil, []string{"2026-03"}, "2026-03", "2026-04"), lockedBy("2026-04")},
		"to the same item":          {check("linked", &fwn, nil, "2026-03"), nil},
		"recorded":                  {check("linked", nil, []string{"2026-03"}, "2026-03"), nil},
		"finished before":           {check("linked", nil, nil, "2026-01"), nil},
		"after the next one starts": {check("linked", nil, nil, "2026-05"), nil},
		"after the entry retires":   {check("gone", &fwn, nil, "2026-03"), nil},
		"imported":                  {check("old", &fwn, nil, "2026-03"), nil},
	})
}

func TestNamesAndOrderApplyInEveryMonth(t *testing.T) {
	entries := domain.BudgetEntries{{ID: "a", Position: 1}, {ID: "b", Position: 4}, {ID: "c", Position: 4}, {ID: "d", Position: 9}}
	places, err := entries.Reorder([]string{"c", "a", "b"})
	requireEqual(t, err, nil)
	requireEqual(t, places, []domain.Place{{ID: "c", Position: 1}, {ID: "a", Position: 4}, {ID: "b", Position: 5}})
	name, err := entries.Rename("a", " Czynsz ")
	requireEqual(t, err, nil)
	requireEqual(t, name, "Czynsz")

	items := domain.SaldaItems{{ID: "a", Position: 1}, {ID: "b", Position: 2}}
	places, err = items.Reorder([]string{"b", "a"})
	requireEqual(t, err, nil)
	requireEqual(t, places, []domain.Place{{ID: "b", Position: 1}, {ID: "a", Position: 2}})
	requireRefusals(t, map[string]struct{ got, want error }{
		"entry listed twice": {refusal(entries.Reorder([]string{"a", "a"})), domain.ErrEntryRepeated},
		"unknown entry":      {refusal(entries.Reorder([]string{"a", "x"})), domain.ErrEntryUnknown},
		"entry without name": {refusal(entries.Rename("a", " ")), domain.ErrName},
		"renaming nothing":   {refusal(entries.Rename("x", "X")), domain.ErrEntryUnknown},
		"item listed twice":  {refusal(items.Reorder([]string{"a", "a"})), domain.ErrItemRepeated},
		"unknown item":       {refusal(items.Reorder([]string{"x"})), domain.ErrItemUnknown},
		"item without name":  {refusal(items.Rename("a", "")), domain.ErrName},
		"renaming no item":   {refusal(items.Rename("x", "X")), domain.ErrItemUnknown},
	})
}
