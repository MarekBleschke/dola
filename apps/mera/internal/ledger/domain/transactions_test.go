package domain_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/mera/internal/ledger/domain"
)

func opening(itemID, day string, amount int64) domain.Transaction {
	return domain.Transaction{ID: itemID + "-opening", ItemID: itemID, Day: day, AmountGrosz: amount, IsOpening: true}
}

func moved(id, itemID, day string, amount int64) domain.Transaction {
	return domain.Transaction{ID: id, ItemID: itemID, Day: day, AmountGrosz: amount}
}

func contributed(itemID, day string, amount int64) domain.Transaction {
	return domain.Transaction{ID: "savings", ItemID: itemID, Day: day, AmountGrosz: amount,
		Contribution: &domain.Contribution{EntryID: "savings", EntryName: "Wpłata"}}
}

func lockedBy(month string) error { return domain.Refused{Reason: domain.MonthFinished, Month: month} }

// household has an account and a debt from January, a skarbonka that got a contribution
// before its opening transaction, and an item without a balance.
func household(finished ...string) domain.Book {
	return domain.Book{
		Items: domain.SaldaItems{
			salda("bank", domain.Account, "2026-01"), salda("loan", domain.Liability, "2026-01"), salda("fwn", domain.Skarbonka, "2026-01"),
			salda("empty", domain.Cash, "2026-01"), retiredItem(salda("closed", domain.Cash, "2026-01"), "2026-03"),
		},
		Transactions: domain.Transactions{
			contributed("fwn", "2026-02-28", 100),
			opening("bank", "2026-01-01", 1000), moved("salary", "bank", "2026-02-10", 500), moved("rent", "bank", "2026-04-01", -200),
			opening("loan", "2026-01-01", 300), moved("instalment", "loan", "2026-03-05", -250),
			opening("fwn", "2026-03-01", 40), opening("closed", "2026-01-01", 0),
		},
		Finished: finished,
	}
}

func TestATransactionIsCheckedAndItsDescriptionTrimmed(t *testing.T) {
	const largest = 999_999_999_999
	longest := strings.Repeat("ż", 500)
	add := func(day string, amount int64, description string) error {
		made := moved("new", "bank", day, amount)
		made.Description = description
		_, err := household().Add(made)
		return err
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"largest deposit":      {add("2026-02-28", largest, longest), nil},
		"largest withdrawal":   {add("2026-02-01", -largest, ""), nil},
		"zero":                 {add("2026-02-01", 0, ""), domain.ErrTransactionAmount},
		"too large":            {add("2026-02-01", largest+1, ""), domain.ErrTransactionAmount},
		"too large withdrawal": {add("2026-02-01", -largest-1, ""), domain.ErrTransactionAmount},
		"too long":             {add("2026-02-01", 1, longest+"ż"), domain.ErrTransactionDescription},
		"no such day":          {add("2026-02-29", 1, ""), domain.ErrTransactionDay},
		"year 0":               {add("0000-02-01", 1, ""), domain.ErrTransactionDay},
	})
	made := moved("new", "bank", "2026-02-01", -5)
	made.Description = " " + longest + "\n"
	got, err := household().Add(made)
	requireEqual(t, err, nil)
	requireEqual(t, got[0].Description, longest)
}

func TestATransactionNeedsAnActiveItemWithABalanceAndOpenMonths(t *testing.T) {
	add := func(itemID, day string, amount int64, finished ...string) error {
		_, err := household(finished...).Add(moved("new", itemID, day, amount))
		return err
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"in a later month":             {add("bank", "2027-01-01", -5000), nil},
		"after the finished month":     {add("bank", "2026-02-01", 1, "2026-01"), nil},
		"in a finished month":          {add("bank", "2026-01-31", 1, "2026-01"), lockedBy("2026-01")},
		"before finished ones":         {add("bank", "2026-01-31", 1, "2026-02", "2026-03"), lockedBy("2026-03")},
		"retired":                      {add("closed", "2026-03-01", 1), domain.ErrItemInactive},
		"not active yet":               {add("bank", "2025-12-31", 1), domain.ErrItemInactive},
		"unknown":                      {add("nope", "2026-02-01", 1), domain.ErrItemInactive},
		"without a balance":            {add("empty", "2026-02-01", 1), domain.Refused{Reason: domain.NoBalance}},
		"before the opening one":       {add("fwn", "2026-02-28", 1), domain.Refused{Reason: domain.BeforeOpening, Month: "2026-03"}},
		"repaying the whole debt":      {add("loan", "2026-04-01", -50), nil},
		"more than the debt":           {add("loan", "2026-04-01", -51), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-04"}},
		"so that it is too much later": {add("loan", "2026-02-01", -60), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-03"}},
		"a larger debt":                {add("loan", "2026-02-01", 60), nil},
	})
}

func TestAddingTheSameTransactionAgainDoesNothing(t *testing.T) {
	added, err := household().Add(moved("salary", "bank", "2026-02-10", 500))
	requireEqual(t, err, nil)
	requireEqual(t, len(added), 0)
	requireRefusals(t, map[string]struct{ got, want error }{
		"another amount":            {refusal(household().Add(moved("salary", "bank", "2026-02-10", 501))), domain.ErrTransactionExists},
		"another item":              {refusal(household().Add(moved("salary", "loan", "2026-02-10", 500))), domain.ErrTransactionExists},
		"the ID of a budget entry":  {refusal(household().Add(moved("savings", "bank", "2026-02-10", 500))), nil},
		"the ID of an opening one":  {refusal(household().Add(moved("loan-opening", "loan", "2026-01-01", 300))), domain.ErrTransactionExists},
		"an amount set with the ID": {refusal(household().SetAmount("2026-02", 7, moved("salary", "bank", "2026-02-10", 0))), domain.ErrTransactionExists},
	})
}

func TestSettingAnAmountRecordsTheDifferenceOfTheMonth(t *testing.T) {
	for name, tt := range map[string]struct {
		month   string
		balance int64
		set     domain.Transaction
		want    *domain.Transaction
	}{
		"more": {"2026-02", 1700, moved("new", "bank", "2026-02-15", 0), new(moved("new", "bank", "2026-02-15", 200))},
		"less": {"2026-04", 0, moved("new", "bank", "2026-04-30", 0), new(moved("new", "bank", "2026-04-30", -1300))},
		// March's balance is 1 500, whatever is recorded in April.
		"on a day of an earlier month": {"2026-03", 1501, moved("new", "bank", "2026-01-09", 0), new(moved("new", "bank", "2026-01-09", 1))},
		"the balance it has":           {"2026-02", 1500, moved("new", "bank", "2026-02-15", 0), nil},
		"a debt":                       {"2026-03", 0, moved("new", "loan", "2026-03-31", 0), new(moved("new", "loan", "2026-03-31", -50))},
		"a first balance": {"2026-02", 7, moved("new", "empty", "2026-02-15", 0),
			&domain.Transaction{ID: "new", ItemID: "empty", Day: "2026-02-15", AmountGrosz: 7, IsOpening: true}},
		"a first balance of zero": {"2026-02", 0, moved("new", "empty", "2026-02-15", 0),
			&domain.Transaction{ID: "new", ItemID: "empty", Day: "2026-02-15", IsOpening: true}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := household().SetAmount(tt.month, tt.balance, tt.set)
			requireEqual(t, err, nil)
			requireEqual(t, got, tt.want)
		})
	}

	// What Budżet contributed before is a part of the first balance.
	book := household()
	book.Transactions = domain.Transactions{contributed("empty", "2026-01-31", 100)}
	got, err := book.SetAmount("2026-02", 250, moved("new", "empty", "2026-02-15", 0))
	requireEqual(t, err, nil)
	requireEqual(t, got.AmountGrosz, int64(150))

	set := func(itemID, month, day string, balance int64, finished ...string) error {
		_, err := household(finished...).SetAmount(month, balance, moved("new", itemID, day, 0))
		return err
	}
	requireRefusals(t, map[string]struct{ got, want error }{
		"a negative debt":             {set("loan", "2026-02", "2026-02-01", -1), domain.ErrLiabilityNegative},
		"a debt repaid twice":         {set("loan", "2026-02", "2026-02-01", 200), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-03"}},
		"on a day after the month":    {set("bank", "2026-02", "2026-03-01", 1), domain.ErrSetAmountDay},
		"on no such day":              {set("bank", "2026-02", "2026-02-30", 1), domain.ErrTransactionDay},
		"in a finished month":         {set("bank", "2026-02", "2026-02-01", 1500, "2026-02"), lockedBy("2026-02")},
		"on a finished month's day":   {set("bank", "2026-03", "2026-02-01", 1, "2026-02"), lockedBy("2026-02")},
		"before the opening one":      {set("fwn", "2026-02", "2026-02-01", 1), domain.Refused{Reason: domain.BeforeOpening, Month: "2026-03"}},
		"on a day before it":          {set("fwn", "2026-03", "2026-02-01", 1), domain.Refused{Reason: domain.BeforeOpening, Month: "2026-03"}},
		"of an item that isn't there": {set("closed", "2026-03", "2026-02-01", 1), domain.ErrItemInactive},
	})
}

func TestEditingATransactionKeepsWhatIsLeftOut(t *testing.T) {
	book := household()
	book.Transactions[2].Description = "Premia"
	salary := book.Transactions[2]
	with := func(change func(*domain.Transaction)) domain.Transaction {
		edited := salary
		change(&edited)
		return edited
	}
	for name, tt := range map[string]struct {
		edit domain.TransactionEdit
		want domain.Transaction
	}{
		"nothing":     {domain.TransactionEdit{}, salary},
		"amount":      {domain.TransactionEdit{AmountGrosz: grosz(-70)}, with(func(made *domain.Transaction) { made.AmountGrosz = -70 })},
		"day":         {domain.TransactionEdit{Day: new("2026-05-31")}, with(func(made *domain.Transaction) { made.Day = "2026-05-31" })},
		"description": {domain.TransactionEdit{Description: new(" ")}, with(func(made *domain.Transaction) { made.Description = "" })},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := book.Edit("bank", "salary", tt.edit)
			requireEqual(t, err, nil)
			requireEqual(t, got, domain.Transactions{tt.want})
		})
	}
}

func TestAnEditHasToFitBothMonthsAndTheOpeningTransaction(t *testing.T) {
	edit := func(itemID, id string, edit domain.TransactionEdit, finished ...string) error {
		return refusal(household(finished...).Edit(itemID, id, edit))
	}
	to := func(day string) domain.TransactionEdit { return domain.TransactionEdit{Day: &day} }
	amount := func(amount int64) domain.TransactionEdit { return domain.TransactionEdit{AmountGrosz: &amount} }
	requireRefusals(t, map[string]struct{ got, want error }{
		"zero":                             {edit("bank", "salary", amount(0)), domain.ErrTransactionAmount},
		"an opening one of zero":           {edit("bank", "bank-opening", amount(0)), nil},
		"out of a finished month":          {edit("bank", "salary", to("2026-03-01"), "2026-02"), lockedBy("2026-02")},
		"into a finished month":            {edit("bank", "rent", to("2026-02-01"), "2026-02"), lockedBy("2026-02")},
		"between open months":              {edit("bank", "rent", to("2026-05-01"), "2026-02", "2026-03"), nil},
		"to before the item":               {edit("bank", "rent", to("2025-12-01")), domain.ErrItemInactive},
		"a repayment that is too large":    {edit("loan", "instalment", amount(-301)), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-03"}},
		"a debt that is too small":         {edit("loan", "loan-opening", amount(200)), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-03"}},
		"a contribution":                   {edit("fwn", "savings", amount(1)), domain.ErrNoTransaction},
		"another item's":                   {edit("loan", "salary", amount(1)), domain.ErrNoTransaction},
		"an opening one within its month":  {edit("bank", "bank-opening", to("2026-01-31")), nil},
		"an opening one, to an earlier":    {edit("fwn", "fwn-opening", to("2026-01-01")), nil},
		"an opening one, up to the next":   {edit("bank", "bank-opening", to("2026-02-28")), nil},
		"an opening one, past the next":    {edit("bank", "bank-opening", to("2026-03-01")), domain.Refused{Reason: domain.OpeningNeeded, Month: "2026-02"}},
		"another one, to before the first": {edit("closed", "closed-opening", to("2026-03-01")), domain.ErrItemInactive},
	})

	// The conversion of typed balances left changes from before the first one.
	book := household()
	book.Transactions = append(book.Transactions, moved("early", "fwn", "2026-01-31", -30), moved("late", "fwn", "2026-03-31", 1))
	requireRefusals(t, map[string]struct{ got, want error }{
		"corrected where it is": {refusal(book.Edit("fwn", "early", amount(-20))), nil},
		"deleted":               {refusal(book.Delete("fwn", "early")), nil},
		"another moved there":   {refusal(book.Edit("fwn", "late", to("2026-01-31"))), domain.Refused{Reason: domain.BeforeOpening, Month: "2026-03"}},
	})
}

func TestAnEditedContributionStaysInItsMonth(t *testing.T) {
	book := household()
	book.Transactions[0].Description = "Premia"
	saved := book.Transactions[0]
	with := func(change func(*domain.Transaction)) domain.Transaction {
		edited := saved
		change(&edited)
		return edited
	}
	for name, tt := range map[string]struct {
		edit domain.TransactionEdit
		want domain.Transaction
	}{
		"nothing":     {domain.TransactionEdit{}, saved},
		"amount":      {domain.TransactionEdit{AmountGrosz: grosz(250)}, with(func(made *domain.Transaction) { made.AmountGrosz = 250 })},
		"zero":        {domain.TransactionEdit{AmountGrosz: grosz(0)}, with(func(made *domain.Transaction) { made.AmountGrosz = 0 })},
		"below zero":  {domain.TransactionEdit{AmountGrosz: grosz(-5)}, with(func(made *domain.Transaction) { made.AmountGrosz = -5 })},
		"day":         {domain.TransactionEdit{Day: new("2026-02-01")}, with(func(made *domain.Transaction) { made.Day = "2026-02-01" })},
		"description": {domain.TransactionEdit{Description: new(" Zwrot ")}, with(func(made *domain.Transaction) { made.Description = "Zwrot" })},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := book.EditContribution("2026-02", "fwn", "savings", tt.edit)
			requireEqual(t, err, nil)
			requireEqual(t, got, tt.want)
		})
	}

	edit := func(month, itemID, entryID string, edit domain.TransactionEdit, finished ...string) error {
		return refusal(household(finished...).EditContribution(month, itemID, entryID, edit))
	}
	to := func(day string) domain.TransactionEdit { return domain.TransactionEdit{Day: &day} }
	requireRefusals(t, map[string]struct{ got, want error }{
		"too large":               {edit("2026-02", "fwn", "savings", domain.TransactionEdit{AmountGrosz: grosz(1_000_000_000_000)}), domain.ErrTransactionAmount},
		"no such day":             {edit("2026-02", "fwn", "savings", to("2026-02-30")), domain.ErrTransactionDay},
		"a later month":           {edit("2026-02", "fwn", "savings", to("2026-03-01")), domain.ErrContributionDay},
		"an earlier month":        {edit("2026-02", "fwn", "savings", to("2026-01-31")), domain.ErrContributionDay},
		"in a finished month":     {edit("2026-02", "fwn", "savings", to("2026-02-01"), "2026-02"), lockedBy("2026-02")},
		"before a finished month": {edit("2026-02", "fwn", "savings", to("2026-02-01"), "2026-03"), lockedBy("2026-03")},
		"recorded in no month":    {edit("2026-03", "fwn", "savings", to("2026-03-01")), domain.ErrNoTransaction},
		"of another item":         {edit("2026-02", "bank", "savings", to("2026-02-01")), domain.ErrNoTransaction},
		"another transaction":     {edit("2026-02", "bank", "salary", to("2026-02-01")), domain.ErrNoTransaction},
	})
}

func TestDeletingATransactionLeavesABalanceForTheOthers(t *testing.T) {
	requireRefusals(t, map[string]struct{ got, want error }{
		"deposit":             {refusal(household("2026-01").Delete("bank", "salary")), nil},
		"in a finished month": {refusal(household("2026-02").Delete("bank", "salary")), lockedBy("2026-02")},
		"before a finished":   {refusal(household("2026-01", "2026-02", "2026-03").Delete("bank", "salary")), lockedBy("2026-03")},
		"missing":             {refusal(household().Delete("bank", "nope")), domain.ErrNoTransaction},
		"a contribution":      {refusal(household().Delete("fwn", "savings")), domain.ErrNoTransaction},
		"the opening one":     {refusal(household().Delete("bank", "bank-opening")), domain.Refused{Reason: domain.OpeningNeeded, Month: "2026-02"}},
		"the only one":        {refusal(household().Delete("closed", "closed-opening")), nil},
		"a debt's enlargement": {func() error {
			book := household()
			book.Transactions = append(book.Transactions, moved("more", "loan", "2026-02-01", 10), moved("repaid", "loan", "2026-04-01", -60))
			return refusal(book.Delete("loan", "more"))
		}(), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-04"}},
	})
}

func TestTheDayOfATransactionIsAsCloseToTodayAsItsMonthAllows(t *testing.T) {
	today := time.Date(2026, time.February, 15, 23, 59, 0, 0, time.Local)
	for month, want := range map[string]string{"2026-02": "2026-02-15", "2026-01": "2026-01-31", "2024-02": "2024-02-29", "2026-03": "2026-03-01"} {
		if got := domain.DefaultDay(month, today); got != want {
			t.Errorf("%s: %s, want %s", month, got, want)
		}
	}
}

func TestMonthsAreFinishedInOrderAndOnlyTheLatestReopened(t *testing.T) {
	first, err := domain.ParseMonth("2026-02")
	requireEqual(t, err, nil)
	requireEqual(t, first, february)
	finished := domain.FinishedMonths{"2025-12", "2026-01"}
	requireRefusals(t, map[string]struct{ got, want error }{
		"year 0":                  {refusal(domain.ParseMonth("0000-02")), domain.ErrMonth},
		"no month":                {refusal(domain.ParseMonth("2026-13")), domain.ErrMonth},
		"finished":                {finished.CheckOpen("2025-12"), lockedBy("2026-01")},
		"open":                    {finished.CheckOpen("2025-11"), nil},
		"balances of an open one": {finished.CheckBalances("2025-11"), lockedBy("2026-01")},
		"balances after them":     {finished.CheckBalances("2026-02"), nil},
		"balances of the first":   {domain.FinishedMonths{}.CheckBalances("2026-02"), nil},
	})
	requireEqual(t, domain.CheckReopening("2026-01", finished).Ready(), true)
	requireEqual(t, domain.CheckReopening("2025-12", finished),
		domain.Completion{Blockers: []domain.Blocker{{Kind: domain.LaterMonthFinished, ID: "2026-01", Name: "2026-01"}}})

	finish := func(month string, finished ...string) domain.Completion {
		first, err := domain.ParseMonth(month)
		requireEqual(t, err, nil)
		return domain.CheckCompletion(domain.Budget{}, domain.NewSnapshot(first, domain.SnapshotRecords{}), finished, domain.Review{})
	}
	requireEqual(t, finish("2026-02").Ready(), true)
	requireEqual(t, finish("2026-02", finished...).Ready(), true)
	requireEqual(t, finish("2025-11", finished...).Ready(), true)
	requireEqual(t, finish("2026-04", finished...),
		domain.Completion{Blockers: []domain.Blocker{{Kind: domain.EarlierMonthOpen, ID: "2026-02", Name: "2026-02"}}})
}

// linked has two accounts, a deposit, a debt, and skarbonki: two that the bank backs, the
// first one the deposit too from March on, and two that nothing backs.
func linked(finished ...string) domain.Book {
	book := domain.Book{Finished: finished, Holdings: domain.HoldingPeriods{
		{SkarbonkaID: "fwn", From: "2026-01", Until: "2026-03", HoldingIDs: []string{"bank"}},
		{SkarbonkaID: "fwn", From: "2026-03", Until: "9999-13", HoldingIDs: []string{"bank", "deposit"}},
		{SkarbonkaID: "fwd", From: "2026-01", Until: "9999-13", HoldingIDs: []string{"bank"}},
		{SkarbonkaID: "tin", From: "2026-01", Until: "9999-13"},
		{SkarbonkaID: "jar", From: "2026-01", Until: "2026-04"},
		{SkarbonkaID: "jar", From: "2026-04", Until: "9999-13", HoldingIDs: []string{"bank"}},
	}}
	for id, kind := range map[string]domain.ItemKind{
		"bank": domain.Account, "deposit": domain.Deposit, "cash": domain.Cash, "shares": domain.Investment, "home": domain.Asset,
		"loan": domain.Liability, "card": domain.Liability,
		"fwn": domain.Skarbonka, "fwd": domain.Skarbonka, "tin": domain.Skarbonka, "jar": domain.Skarbonka,
	} {
		book.Items = append(book.Items, salda(id, kind, "2026-01"))
		book.Transactions = append(book.Transactions, opening(id, "2026-01-01", 1000))
	}
	book.Items = append(book.Items, salda("empty", domain.Cash, "2026-01"), salda("late", domain.Cash, "2026-03"))
	book.Transactions = append(book.Transactions, opening("late", "2026-03-01", 0))
	return book
}

func paired(id, itemID, day string, amount int64, otherID, otherItemID string) domain.Transaction {
	made := moved(id, itemID, day, amount)
	made.Pair = domain.Pair{ID: otherID, ItemID: otherItemID}
	return made
}

// with is the book once the changes are stored.
func with(book domain.Book, changes domain.Transactions) domain.Book {
	for _, change := range changes {
		if at := slices.IndexFunc(book.Transactions, func(each domain.Transaction) bool { return each.ID == change.ID }); at >= 0 {
			book.Transactions[at] = change
		} else {
			book.Transactions = append(book.Transactions, change)
		}
	}
	return book
}

func netWorth(t *testing.T, book domain.Book, month string) int64 {
	t.Helper()
	first, err := domain.ParseMonth(month)
	requireEqual(t, err, nil)
	var items []domain.Item
	for _, item := range book.Items {
		row := domain.Item{ID: item.ID, Kind: item.Kind}
		for _, period := range book.Holdings {
			if period.SkarbonkaID == item.ID && period.From <= month && month < period.Until {
				row.HoldingIDs = period.HoldingIDs
			}
		}
		items = append(items, row)
	}
	return domain.NewSnapshot(first, domain.SnapshotRecords{Items: items, Transactions: book.Transactions}).NetWorthGrosz
}

func TestATransferMovesMoneyBetweenItemsAndKeepsNetWorth(t *testing.T) {
	for name, tt := range map[string]struct {
		from, to     string
		amount, want int64
	}{
		"between accounts":            {"bank", "cash", -70, 70},
		"the other way":               {"bank", "deposit", 70, -70},
		"to a debt":                   {"bank", "loan", -70, -70},
		"from a debt":                 {"loan", "bank", 70, 70},
		"between debts":               {"loan", "card", -70, 70},
		"between backed skarbonki":    {"fwn", "fwd", -70, 70},
		"from a skarbonka of its own": {"tin", "bank", -70, 70},
		"to an investment":            {"tin", "shares", -70, 70},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := linked().Add(paired("new", tt.from, "2026-02-10", tt.amount, "other", tt.to))
			requireEqual(t, err, nil)
			first, second := paired("new", tt.from, "2026-02-10", tt.amount, "other", tt.to), paired("other", tt.to, "2026-02-10", tt.want, "new", tt.from)
			first.Pair.AmountGrosz, second.Pair.AmountGrosz = tt.want, tt.amount
			requireEqual(t, got, domain.Transactions{first, second})
			requireEqual(t, netWorth(t, with(linked(), got), "2026-02"), netWorth(t, linked(), "2026-02"))
		})
	}
}

func TestASkarbonkasTransactionIsAlsoRecordedOnWhatBacksIt(t *testing.T) {
	for _, amount := range []int64{50, -50} {
		got, err := linked().Add(paired("new", "fwn", "2026-03-10", amount, "other", "deposit"))
		requireEqual(t, err, nil)
		requireEqual(t, len(got), 2)
		requireEqual(t, got[1].ItemID, "deposit")
		requireEqual(t, got[1].AmountGrosz, amount)
	}
}

func TestOnlySomeItemsMakeAPair(t *testing.T) {
	add := func(itemID, day string, amount int64, otherItemID string, finished ...string) error {
		return refusal(linked(finished...).Add(paired("new", itemID, day, amount, "other", otherItemID)))
	}
	notAllowed := domain.Refused{Reason: domain.PairNotAllowed, Month: "2026-02"}
	requireRefusals(t, map[string]struct{ got, want error }{
		"itself":                           {add("bank", "2026-02-10", -1, "bank"), domain.ErrPairItself},
		"an unknown one":                   {add("bank", "2026-02-10", -1, "nope"), notAllowed},
		"one that isn't there yet":         {add("bank", "2026-02-10", -1, "late"), notAllowed},
		"an account to what it backs":      {add("bank", "2026-02-10", -1, "fwn"), notAllowed},
		"what doesn't back it yet":         {add("fwn", "2026-02-10", -1, "deposit"), notAllowed},
		"cash with a backed one":           {add("fwn", "2026-02-10", -1, "cash"), notAllowed},
		"a debt with a backed one":         {add("fwn", "2026-02-10", -1, "loan"), notAllowed},
		"a backed one with one that isn't": {add("fwn", "2026-02-10", -1, "tin"), notAllowed},
		"one without a balance":            {add("bank", "2026-02-10", -1, "empty"), domain.Refused{Reason: domain.NoBalance, Item: "Item empty"}},
		"more than the other debt":         {add("bank", "2026-02-10", -1001, "loan"), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-02", Item: "Item loan"}},
		"more than its own debt":           {add("loan", "2026-02-10", -1001, "card"), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-02"}},
		"in a finished month":              {add("bank", "2026-02-10", -1, "cash", "2026-02"), lockedBy("2026-02")},
		"zero":                             {add("bank", "2026-02-10", 0, "cash"), domain.ErrTransactionAmount},
	})
}

func TestAddingTheSamePairAgainDoesNothing(t *testing.T) {
	added, err := linked().Add(paired("new", "bank", "2026-02-10", -70, "other", "cash"))
	requireEqual(t, err, nil)
	book := with(linked(), added)
	again, err := book.Add(paired("new", "bank", "2026-02-10", -70, "another", "cash"))
	requireEqual(t, err, nil)
	requireEqual(t, len(again), 0)
	requireRefusals(t, map[string]struct{ got, want error }{
		"with another item": {refusal(book.Add(paired("new", "bank", "2026-02-10", -70, "another", "deposit"))), domain.ErrTransactionExists},
		"alone":             {refusal(book.Add(moved("new", "bank", "2026-02-10", -70))), domain.ErrTransactionExists},
	})
}

func TestAPairIsEditedAndDeletedTogetherFromEitherItem(t *testing.T) {
	added := func(book domain.Book, made domain.Transaction) domain.Book {
		t.Helper()
		changes, err := book.Add(made)
		requireEqual(t, err, nil)
		return with(book, changes)
	}
	amount := func(amount int64) domain.TransactionEdit { return domain.TransactionEdit{AmountGrosz: &amount} }
	day := func(day string) domain.TransactionEdit { return domain.TransactionEdit{Day: &day} }
	transfer := added(linked(), paired("a", "bank", "2026-02-10", -70, "b", "cash"))
	repayment := added(linked(), paired("a", "bank", "2026-02-10", -70, "b", "loan"))
	for name, tt := range map[string]struct {
		book         domain.Book
		itemID, id   string
		first, other int64
	}{
		"a transfer":              {transfer, "bank", "a", -90, 90},
		"a transfer, from the to": {transfer, "cash", "b", 90, -90},
		"a repayment":             {repayment, "loan", "b", -90, -90},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tt.book.Edit(tt.itemID, tt.id, domain.TransactionEdit{AmountGrosz: &tt.first, Day: new("2026-03-31"), Description: new(" Raz ")})
			requireEqual(t, err, nil)
			requireEqual(t, len(got), 2)
			requireEqual(t, []int64{got[0].AmountGrosz, got[1].AmountGrosz}, []int64{tt.first, tt.other})
			requireEqual(t, []int64{got[0].Pair.AmountGrosz, got[1].Pair.AmountGrosz}, []int64{tt.other, tt.first})
			for _, each := range got {
				requireEqual(t, each.Day+each.Description, "2026-03-31Raz")
			}
			deleted, err := tt.book.Delete(tt.itemID, tt.id)
			requireEqual(t, err, nil)
			requireEqual(t, len(deleted), 2)
		})
	}

	backed := added(linked(), paired("a", "fwn", "2026-03-10", -70, "b", "deposit"))
	unbacked := added(linked(), paired("a", "jar", "2026-02-10", -70, "b", "bank"))
	repaid := with(repayment, domain.Transactions{moved("more", "loan", "2026-02-11", -930)})
	enlarged := with(added(linked(), paired("a", "bank", "2026-02-10", 70, "b", "loan")), domain.Transactions{moved("all", "loan", "2026-03-01", -1070)})
	debt := domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-02", Item: "Item loan"}
	requireRefusals(t, map[string]struct{ got, want error }{
		"within months that back it":      {refusal(backed.Edit("deposit", "b", day("2026-05-01"))), nil},
		"to a month that doesn't back it": {refusal(backed.Edit("deposit", "b", day("2026-02-01"))), domain.Refused{Reason: domain.PairNotAllowed, Month: "2026-02"}},
		"where it would be no transfer":   {refusal(unbacked.Edit("jar", "a", day("2026-04-01"))), domain.Refused{Reason: domain.PairNotAllowed, Month: "2026-04"}},
		"more than the other debt":        {refusal(repaid.Edit("bank", "a", amount(-71))), debt},
		"what the other debt needs":       {refusal(enlarged.Delete("bank", "a")), domain.Refused{Reason: domain.DebtBelowZero, Month: "2026-03", Item: "Item loan"}},
	})
}

// closed has an account that is deleted from March on, once it was emptied, another one that the
// conversion left deleted with 100, one deleted without a balance, and an account that stays.
func closed(finished ...string) domain.Book {
	return domain.Book{
		Items: domain.SaldaItems{
			retiredItem(salda("emptied", domain.Account, "2026-01"), "2026-03"), retiredItem(salda("left", domain.Account, "2026-01"), "2026-03"),
			retiredItem(salda("blank", domain.Cash, "2026-01"), "2026-03"), salda("bank", domain.Account, "2026-01"),
		},
		Transactions: domain.Transactions{
			{ID: "savings", ItemID: "emptied", Day: "2026-01-31", AmountGrosz: 20, Contribution: &domain.Contribution{EntryID: "savings"}},
			{ID: "extra", ItemID: "left", Day: "2026-02-28", AmountGrosz: 60, Contribution: &domain.Contribution{EntryID: "extra"}},
			opening("emptied", "2026-01-01", 500), moved("out", "emptied", "2026-02-10", -520),
			opening("left", "2026-01-01", 40), opening("bank", "2026-01-01", 1000),
		},
		Finished: finished,
	}
}

func TestADeletedItemKeepsNoBalance(t *testing.T) {
	amount := func(amount int64) domain.TransactionEdit { return domain.TransactionEdit{AmountGrosz: &amount} }
	left := domain.Refused{Reason: domain.DeletedWithBalance, Month: "2026-03"}
	other := left
	other.Item = "Item emptied"
	add := func(itemID string, amount int64) error {
		return refusal(closed().Add(moved("new", itemID, "2026-02-11", amount)))
	}
	set := func(itemID, month string, balance int64) error {
		return refusal(closed().SetAmount(month, balance, moved("new", itemID, month+"-01", 0)))
	}
	transfer, err := closed().Add(paired("a", "bank", "2026-02-11", -7, "b", "left"))
	requireEqual(t, err, error(domain.Refused{Reason: domain.DeletedWithBalance, Month: "2026-03", Item: "Item left"}))
	requireEqual(t, len(transfer), 0)
	transfer, err = closed().Add(paired("a", "bank", "2026-02-11", 7, "b", "left"))
	requireEqual(t, err, nil)
	taken := with(closed(), transfer)

	requireRefusals(t, map[string]struct{ got, want error }{
		"a deposit":                      {add("emptied", 4), left},
		"a withdrawal":                   {add("emptied", -4), left},
		"a transfer to it":               {refusal(closed().Add(paired("a", "bank", "2026-02-11", -4, "b", "emptied"))), other},
		"a transfer from it":             {refusal(closed().Add(paired("a", "emptied", "2026-02-11", -4, "b", "bank"))), left},
		"a set amount":                   {set("emptied", "2026-02", 4), left},
		"one of an earlier month":        {set("emptied", "2026-01", 4), left},
		"the amount it has":              {set("emptied", "2026-02", 0), nil},
		"a first balance":                {set("blank", "2026-01", 4), left},
		"a first balance of zero":        {set("blank", "2026-01", 0), nil},
		"another amount":                 {refusal(closed().Edit("emptied", "out", amount(-500))), left},
		"another opening one":            {refusal(closed().Edit("emptied", "emptied-opening", amount(0))), left},
		"another day":                    {refusal(closed().Edit("emptied", "out", domain.TransactionEdit{Day: new("2026-01-31")})), nil},
		"a deletion":                     {refusal(closed().Delete("emptied", "out")), left},
		"a contribution":                 {refusal(closed().EditContribution("2026-01", "emptied", "savings", amount(21))), left},
		"its day":                        {refusal(closed().EditContribution("2026-01", "emptied", "savings", domain.TransactionEdit{Day: new("2026-01-01")})), nil},
		"left with more":                 {add("left", 1), left},
		"left with less":                 {add("left", -1), nil},
		"left with nothing":              {add("left", -100), nil},
		"left with less than nothing":    {add("left", -101), left},
		"left with the same":             {refusal(closed().Edit("left", "left-opening", domain.TransactionEdit{Description: new("Start")})), nil},
		"left with less from Budżet":     {refusal(closed().EditContribution("2026-02", "left", "extra", amount(0))), nil},
		"left with more from Budżet":     {refusal(closed().EditContribution("2026-02", "left", "extra", amount(61))), left},
		"less taken from it, on another": {refusal(taken.Edit("bank", "a", amount(6))), domain.Refused{Reason: domain.DeletedWithBalance, Month: "2026-03", Item: "Item left"}},
		"nothing taken from it":          {refusal(taken.Delete("bank", "a")), domain.Refused{Reason: domain.DeletedWithBalance, Month: "2026-03", Item: "Item left"}},
		"more taken from it":             {refusal(taken.Edit("bank", "a", amount(8))), nil},
		"once the month is finished":     {refusal(closed("2026-02").Add(moved("new", "emptied", "2026-02-11", 4))), lockedBy("2026-02")},
	})
}

func TestBudzetRecordsOnlyWhatItsItemsCanTake(t *testing.T) {
	record := func(book domain.Book, month, entryID string, amount *int64, itemID *string) error {
		return book.CheckContributions(month, []domain.ContributionChange{{EntryID: entryID, AmountGrosz: amount, ItemID: itemID}})
	}
	tooEarly := domain.Refused{Reason: domain.ContributionBeforeOpening, Month: "2026-03", Item: "Item fwn"}
	left := domain.Refused{Reason: domain.DeletedWithBalance, Month: "2026-03", Item: "Item emptied"}
	requireRefusals(t, map[string]struct{ got, want error }{
		"new, before the opening one":    {record(household(), "2026-01", "savings", grosz(5), new("fwn")), tooEarly},
		"another one beside a converted": {record(household(), "2026-02", "other", grosz(5), new("fwn")), tooEarly},
		"moved from a deleted item":      {record(closed(), "2026-01", "savings", grosz(20), new("bank")), left},
		"new, in the month of it":        {record(household(), "2026-03", "savings", grosz(5), new("fwn")), nil},
		"another amount of a converted":  {record(household(), "2026-02", "savings", grosz(5), new("fwn")), nil},
		"a converted one, cleared":       {record(household(), "2026-02", "savings", nil, new("fwn")), nil},
		"to an item without a balance":   {record(household(), "2026-02", "other", grosz(5), new("empty")), nil},
		"to no item":                     {record(household(), "2026-02", "other", grosz(5), nil), nil},
		"to a deleted item":              {record(closed(), "2026-02", "other", grosz(5), new("emptied")), left},
		"cleared, of a deleted item":     {record(closed(), "2026-01", "savings", nil, nil), left},
		"the same, of a deleted item":    {record(closed(), "2026-01", "savings", grosz(20), new("emptied")), nil},
		"to one without a balance":       {record(closed(), "2026-02", "other", grosz(5), new("blank")), nil},
		"less, of one left with some":    {record(closed(), "2026-02", "extra", nil, nil), nil},
		"all at once": {closed().CheckContributions("2026-02", []domain.ContributionChange{
			{EntryID: "one", AmountGrosz: grosz(5), ItemID: new("emptied")}, {EntryID: "two", AmountGrosz: grosz(-5), ItemID: new("emptied")},
		}), nil},
	})
	book := household()
	book.Transactions = append(book.Transactions, contributed("bank", "2026-01-31", 1))
	requireEqual(t, record(book, "2026-01", "savings", grosz(1), new("fwn")), error(tooEarly))
}
