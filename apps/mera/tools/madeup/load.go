package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// errNotEmpty refuses a Mera that already holds data, which could be real.
var errNotEmpty = errors.New("this Mera already holds data: made-up data loads only into an empty one")

// load fills the empty Mera at baseURL with made-up data, through its HTTP API.
//
// Every name and amount is invented. Never copy one from the live app or from
// export-data/. Dates follow from the current month, so the data never goes stale:
// the month before it is finished, and the current one is half filled in.
func load(ctx context.Context, baseURL string) error {
	client := &client{ctx: ctx, baseURL: baseURL}
	current := client.currentMonth()
	client.requireEmpty(current)
	client.addBalances(current)
	client.addBills(current)
	client.addBudget(current)
	client.finish(current.AddDate(0, -1, 0))
	client.fillCurrentMonth(current)
	client.addFWN(current)
	return client.err
}

// client calls the API until a call fails. Later calls then do nothing, so that a
// list of calls needs one check at its end.
type client struct {
	ctx     context.Context
	baseURL string
	err     error
}

type object map[string]any

func (c *client) call(method, path string, body, answer any) {
	if c.err != nil {
		return
	}
	if err := c.send(method, path, body, answer); err != nil {
		c.err = fmt.Errorf("%s %s: %w", method, path, err)
	}
}

func (c *client) send(method, path string, body, answer any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(c.ctx, method, c.baseURL+path, payload)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		return fmt.Errorf("%s: %s", response.Status, bytes.TrimSpace(content))
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(content, answer)
}

func (c *client) get(path string, answer any) { c.call(http.MethodGet, path, nil, answer) }
func (c *client) put(path string, body any)   { c.call(http.MethodPut, path, body, nil) }

func monthName(month time.Time) string { return month.Format("2006-01") }

func monthPath(month time.Time) string { return "/api/months/" + monthName(month) }

// currentMonth is the month the server calls current, whatever this machine's clock says.
func (c *client) currentMonth() time.Time {
	var plan struct{ Month string }
	c.get("/api/bills", &plan)
	month, err := time.Parse("2006-01", plan.Month)
	if c.err == nil {
		c.err = err
	}
	return month
}

func (c *client) requireEmpty(current time.Time) {
	var bills struct{ Bills []object }
	c.get("/api/bills", &bills)
	var budget struct{ Entries []object }
	c.get(monthPath(current)+"/budget", &budget)
	var balances struct{ Entries []object }
	c.get(monthPath(current)+"/snapshot", &balances)
	held := len(bills.Bills) + len(balances.Entries)
	for _, entry := range budget.Entries {
		if entry["id"] != "monthly-amount" && entry["fromBills"] != true { // which every new database has
			held++
		}
	}
	for year := current.Year() - 1; year <= current.Year()+1; year++ {
		var plan struct{ RecurringExpenses, OneOffExpenses []object }
		c.get(fmt.Sprintf("/api/fwn/%d", year), &plan)
		held += len(plan.RecurringExpenses) + len(plan.OneOffExpenses)
	}
	if c.err == nil && held > 0 {
		c.err = errNotEmpty
	}
}

// zl is an amount in grosz, written as złoty and grosz. A negative one has a minus on both.
func zl(zloty, grosz int64) *int64 { return new(zloty*100 + grosz) }

// balances are Salda's items, with the balance they start with in the month before the
// finished one, and those of the finished month and of the current one. A nil balance is
// left as it follows from the month before.
var balances = []struct {
	id, name, kind            string
	holdings                  []string
	earlier, finished, latest *int64
}{
	{"konto-wspolne", "Konto wspólne do codziennych wydatków, zakupów i opłat domowych", "account", nil,
		zl(7_905, 18), zl(8_412, 37), zl(6_120, 55)},
	{"konto-oszczednosciowe", "Konto oszczędnościowe", "account", nil,
		zl(61_150, 0), zl(64_300, 0), zl(41_250, 0)},
	{"konto-walutowe", "Konto walutowe w przeliczeniu na złote", "account", nil,
		zl(4_290, 10), zl(4_318, 90), nil},
	{"lokata", "Lokata terminowa w Banku Przykładowym", "deposit", nil,
		zl(50_000, 0), zl(50_000, 0), zl(50_000, 0)},
	// The skarbonki fit in their accounts in the finished month and no longer do in the
	// current one. FWN's current balance follows from its transactions.
	{"skarbonka-fwn", "Skarbonka FWN", "fund", []string{"konto-oszczednosciowe"},
		zl(12_350, 0), zl(14_200, 0), nil},
	{"kuchnia", "Remont kuchni", "fund", []string{"konto-oszczednosciowe", "lokata"},
		zl(56_550, 0), zl(58_900, 0), zl(60_900, 0)},
	{"poduszka", "Poduszka bezpieczeństwa na sześć miesięcy życia całej rodziny", "fund",
		[]string{"konto-oszczednosciowe", "lokata"}, zl(31_271, 74), zl(38_000, 0), zl(40_000, 0)},
	{"pralka", "Pralka", "fund", []string{"konto-oszczednosciowe"}, zl(2_450, 0), zl(2_450, 0), zl(2_450, 0)},
	{"gotowka", "Gotówka w domu", "cash", nil, zl(1_100, 0), zl(1_240, 0), zl(860, 0)},
	{"ike", "IKE: fundusz indeksowy akcji globalnych", "investment", nil,
		zl(146_210, 5), zl(148_932, 18), zl(153_407, 64)},
	{"obligacje", "Obligacje skarbowe", "investment", nil, zl(30_000, 0), zl(30_145, 50), nil},
	{"mieszkanie", "Mieszkanie przy ulicy Zmyślonej", "asset", nil,
		zl(1_284_650, 0), zl(1_284_650, 0), nil},
	{"samochod", "Samochód rodzinny", "asset", nil, zl(48_000, 0), zl(47_500, 0), nil},
	{"kredyt", "Kredyt hipoteczny", "liability", nil, zl(613_705, 4), zl(612_345, 67), zl(610_981, 20)},
	{"karta", "Karta kredytowa", "liability", nil, zl(1_904, 12), zl(2_318, 44), zl(0, 0)},
}

// targets are what the skarbonki are saved for: one on its way, one past its target month
// and one that has its amount.
var targets = map[string]struct {
	amount *int64
	months *int // from the current one to the target month, if it has one
	note   string
}{
	"kuchnia": {zl(148_000, 0), new(16),
		"Wycena obejmuje meble, blat kamienny, montaż i nową instalację elektryczną. Bez okapu i oświetlenia."},
	"pralka":   {zl(3_200, 0), new(-2), "Stara jeszcze działa. Czekamy na wyprzedaż."},
	"poduszka": {zl(40_000, 0), nil, ""},
}

func (c *client) addBalances(current time.Time) {
	earlier := current.AddDate(0, -2, 0)
	for _, item := range balances {
		body := object{"name": item.name, "kind": item.kind, "activeFrom": monthName(earlier), "balanceGrosz": item.earlier}
		if item.holdings != nil {
			body["holdingIds"] = item.holdings
		}
		if target, ok := targets[item.id]; ok {
			body["targetGrosz"], body["note"] = target.amount, target.note
			if target.months != nil {
				body["targetMonth"] = monthName(current.AddDate(0, *target.months, 0))
			}
		}
		c.put("/api/snapshot-items/"+item.id, body)
	}
}

// setAmount sets an item's balance in a month. What is missing becomes a transaction.
func (c *client) setAmount(month time.Time, id string, amount *int64, description string) {
	if amount != nil {
		c.put(monthPath(month)+"/snapshot/"+id+"/set-amount", object{"transactionId": id + "-" + monthName(month),
			"balanceGrosz": amount, "day": day(month, 5), "description": description})
	}
}

func day(month time.Time, number int) string {
	return month.AddDate(0, 0, number-1).Format(time.DateOnly)
}

// budget holds Budżet's entries, with the amounts recorded in the finished month and
// in the current one. A nil amount is missing.
var budget = []struct {
	id, name, direction, kind string
	plan                      *int64 // a fixed entry's default
	payday                    string // makes the default weekly
	destination               string
	finished, latest          *int64
}{
	{"pensja-1", "Wynagrodzenie: Fikcyjna Spółka z ograniczoną odpowiedzialnością", "income", "fixed",
		zl(14_850, 0), "", "", zl(14_850, 0), zl(14_850, 0)},
	{"pensja-2", "Wynagrodzenie: Biblioteka Wymyślona", "income", "fixed",
		zl(8_320, 50), "", "", zl(8_320, 50), nil},
	{"zlecenia", "Zlecenia i premie", "income", "variable", nil, "", "", zl(1_200, 0), nil},
	{"rata", "Rata kredytu hipotecznego", "expense", "fixed", zl(4_386, 12), "", "", zl(4_386, 12), zl(4_386, 12)},
	{"kieszonkowe", "Kieszonkowe", "expense", "fixed", zl(65, 0), "friday", "", zl(260, 0), zl(130, 0)},
	{"zajecia", "Zajęcia dodatkowe: basen, angielski, szachy i szkoła muzyczna pierwszego stopnia", "expense", "fixed",
		zl(1_265, 0), "", "", zl(1_265, 0), zl(1_265, 0)},
	{"na-fwn", "Odkładanie na FWN", "expense", "fixed", zl(1_850, 0), "", "skarbonka-fwn", zl(1_850, 0), zl(1_850, 0)},
	{"na-kuchnie", "Odkładanie na remont kuchni", "expense", "fixed", zl(2_350, 0), "", "kuchnia", zl(2_350, 0), zl(2_350, 0)},
	{"jedzenie", "Jedzenie i chemia domowa", "expense", "variable", nil, "", "", zl(3_412, 87), zl(1_876, 40)},
	{"transport", "Paliwo i bilety", "expense", "variable", nil, "", "", zl(684, 30), zl(212, 75)},
	{"restauracje", "Restauracje i wyjścia", "expense", "variable", nil, "", "", zl(529, 0), nil},
	{"zdrowie", "Zdrowie i apteka", "expense", "variable", nil, "", "", zl(318, 75), zl(0, 0)},
	{"ubrania", "Ubrania", "expense", "variable", nil, "", "", zl(446, 20), zl(-129, -99)}, // a refund
	{"na-poduszke", "Odkładanie na poduszkę bezpieczeństwa", "expense", "variable", nil, "", "poduszka", zl(6_728, 26), nil},
}

func (c *client) addBudget(current time.Time) {
	month := current.AddDate(0, -1, 0)
	for _, entry := range budget {
		path := monthPath(month) + "/budget/" + entry.id
		body := object{"name": entry.name, "direction": entry.direction, "kind": entry.kind, "defaultAmountGrosz": entry.plan}
		if entry.payday != "" {
			body["cadence"], body["payday"] = "weekly", entry.payday
		}
		c.put(path, body)
		if entry.destination != "" {
			c.put(path+"/destination", object{"destinationId": entry.destination})
		}
	}
	for _, entry := range budget {
		c.recordAmount(month, entry.id, entry.finished)
	}
}

func (c *client) recordAmount(month time.Time, id string, amount *int64) {
	if amount != nil {
		c.put(monthPath(month)+"/budget/"+id+"/recorded-amount", object{"recordedAmountGrosz": amount})
	}
}

// finish sets the month's balances and finishes it.
func (c *client) finish(month time.Time) {
	for _, item := range balances {
		c.setAmount(month, item.id, item.finished, "")
	}
	c.put(monthPath(month)+"/status", object{"status": "finished"})
}

func (c *client) fillCurrentMonth(current time.Time) {
	for _, entry := range budget {
		c.recordAmount(current, entry.id, entry.latest)
	}
	c.put(monthPath(current)+"/budget/zajecia/planned-amount", object{"plannedAmountGrosz": zl(1_480, 0)})
	descriptions := map[string]string{"kuchnia": "Zaliczka dla stolarza zapłacona ze skarbonki, rozliczenie w przyszłym miesiącu."}
	for _, item := range balances {
		c.setAmount(current, item.id, item.latest, descriptions[item.id])
	}
	const transactions = "/api/snapshot-items/skarbonka-fwn/transactions/"
	c.put(transactions+"warsztat", object{"day": day(current, 8), "amountGrosz": zl(-1_500, 0),
		"description": "Wymiana rozrządu i klocków hamulcowych w warsztacie samochodowym"})
	c.put(transactions+"zwrot", object{"day": day(current, 12), "amountGrosz": zl(230, 40)})
	c.addItemWithoutBalance(current)
}

// addItemWithoutBalance adds an item that keeps the month from being finished.
func (c *client) addItemWithoutBalance(month time.Time) {
	const id = "dolary"
	c.put("/api/snapshot-items/"+id, object{"name": "Dolary w kopercie", "kind": "cash", "activeFrom": monthName(month)})
	var read struct {
		Entries []struct {
			Item         struct{ ID string }
			Transactions []struct{ ID string }
		}
	}
	c.get(monthPath(month)+"/snapshot", &read)
	for _, entry := range read.Entries {
		if entry.Item.ID == id {
			c.call(http.MethodDelete, "/api/snapshot-items/"+id+"/transactions/"+entry.Transactions[0].ID, nil, nil)
		}
	}
}

type fwnExpense struct {
	id, kind, name string
	amount         *int64
}

func (c *client) addFWN(current time.Time) {
	earlier, year := current.Year()-1, current.Year()
	c.addFWNExpenses(earlier, []fwnExpense{
		{"ubezpieczenie-auta", "recurring", "Ubezpieczenie samochodu OC, AC i assistance na terenie całej Europy", zl(2_940, 0)},
		{"przeglad", "recurring", "Przegląd i serwis samochodu", zl(1_350, 0)},
		{"wakacje", "recurring", "Wakacje", zl(9_800, 0)},
		{"swieta", "recurring", "Święta i prezenty", zl(3_200, 0)},
		{"szkola", "recurring", "Wyprawka szkolna", zl(1_480, 50)},
		{"ubezpieczenie-domu", "recurring", "Ubezpieczenie mieszkania", zl(612, 0)},
		{"dentysta", "recurring", "Dentysta", zl(1_600, 0)},
		{"rower", "one-off", "Naprawa roweru", zl(385, 90)},
		{"wesele", "one-off", "Wesele kuzynki", zl(1_500, 0)},
	})
	c.call(http.MethodPost, fmt.Sprintf("/api/fwn/%d/copy-recurring/%d", year, earlier), nil, nil)
	c.put(fmt.Sprintf("/api/fwn/%d/expenses/wakacje/amount", year), object{"amountGrosz": zl(11_500, 0)})
	c.addFWNExpenses(year, []fwnExpense{
		{"obozy", "recurring", "Obozy i półkolonie", zl(4_300, 0)},
		{"okulary", "one-off", "Okulary", zl(1_120, 0)},
		{"notariusz", "one-off", "Opłaty notarialne i sądowe związane z wpisem do księgi wieczystej", zl(2_764, 35)},
		{"malowanie", "one-off", "Malowanie salonu", zl(0, 0)},
	})
}

func (c *client) addFWNExpenses(year int, expenses []fwnExpense) {
	for _, expense := range expenses {
		c.put(fmt.Sprintf("/api/fwn/%d/expenses/%s", year, expense.id),
			object{"kind": expense.kind, "name": expense.name, "amountGrosz": expense.amount})
	}
}

func (c *client) addBills(current time.Time) {
	// every gives a charge each step months, the first one offset months from the current one.
	every := func(step, offset int, amount *int64) []object {
		var charges []object
		for ahead := offset; ahead < offset+12; ahead += step {
			charges = append(charges, object{"month": int(current.AddDate(0, ahead, 0).Month()), "amountGrosz": amount})
		}
		return charges
	}
	for _, bill := range []struct {
		id, name, method, linked string
		charges                  []object
		day                      int // of the month, when it is known
		weekly                   object
	}{
		{id: "czynsz", name: "Czynsz do wspólnoty mieszkaniowej", method: "manual", linked: "konto-wspolne",
			charges: every(1, 0, zl(892, 40)), day: 10},
		{id: "prad", name: "Prąd", method: "manual", linked: "konto-wspolne", charges: every(2, 0, zl(386, 15))},
		{id: "gaz", name: "Gaz", method: "manual", charges: every(2, 1, zl(214, 0))},
		{id: "internet", name: "Internet światłowodowy z telewizją i pakietem filmowym dla całej rodziny", method: "automatic",
			linked: "konto-wspolne", charges: every(1, 0, zl(119, 99))},
		{id: "telefony", name: "Telefony", method: "automatic", charges: every(1, 0, zl(95, 0))},
		{id: "smieci", name: "Wywóz śmieci", method: "manual", charges: every(3, 0, zl(264, 0))},
		{id: "ubezpieczenie", name: "Ubezpieczenie na życie", method: "automatic", linked: "skarbonka-fwn",
			charges: every(12, 2, zl(1_740, 0)), day: 31},
		{id: "chmura", name: "Miejsce na zdjęcia w chmurze", method: "automatic", charges: every(12, 5, zl(479, 88))},
		{id: "angielski", name: "Lekcje angielskiego", method: "manual",
			weekly: object{"weekday": "saturday", "amountGrosz": zl(50, 0), "months": monthsWithout(current.AddDate(0, 3, 0).Month())}},
	} {
		body := object{"id": bill.id, "name": bill.name, "paymentMethod": bill.method}
		if bill.weekly != nil {
			body["weekly"] = bill.weekly
		} else {
			body["charges"] = bill.charges
		}
		if bill.day > 0 {
			body["paymentDay"] = bill.day
		}
		if bill.linked != "" {
			body["linkedItemId"] = bill.linked
		}
		c.call(http.MethodPost, "/api/bills", body, nil)
	}
}

// monthsWithout returns every calendar month but one.
func monthsWithout(pause time.Month) (months []int) {
	for month := time.January; month <= time.December; month++ {
		if month != pause {
			months = append(months, int(month))
		}
	}
	return months
}
