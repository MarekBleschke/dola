package command_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// targetIn returns the target amount, target month and note that a month's snapshot gives a
// skarbonka, as JSON.
func targetIn(t *testing.T, server http.Handler, month, id string) string {
	t.Helper()
	res := request(server, http.MethodGet, "/api/months/"+month+"/snapshot", "")
	requireStatus(t, res, http.StatusOK)
	var body struct {
		Entries []struct{ Item map[string]any }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, entry := range body.Entries {
		if entry.Item["id"] != id {
			continue
		}
		target := map[string]any{}
		for _, field := range []string{"targetGrosz", "targetMonth", "note"} {
			if value, given := entry.Item[field]; given {
				target[field] = value
			}
		}
		text, err := json.Marshal(target)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	t.Fatalf("no snapshot item %s in %s", id, month)
	return ""
}

func requireTarget(t *testing.T, server http.Handler, month, id, want string) {
	t.Helper()
	if got := targetIn(t, server, month, id); got != want {
		t.Fatalf("%s's target in %s = %s, want %s", id, month, got, want)
	}
}

func TestASkarbonkaCanBeAddedWithATarget(t *testing.T) {
	server := skarbonkaServer(t)
	for id, tt := range map[string]struct{ fields, want string }{
		"all":    {`,"targetGrosz":600000,"targetMonth":"2027-05","note":"  Dach z blachy "`, `{"note":"Dach z blachy","targetGrosz":600000,"targetMonth":"2027-05"}`},
		"amount": {`,"targetGrosz":1`, `{"targetGrosz":1}`},
		"month":  {`,"targetMonth":"2019-01"`, `{"targetMonth":"2019-01"}`},
		"note":   {`,"note":"Kiedyś"`, `{"note":"Kiedyś"}`},
		"none":   {``, `{}`},
	} {
		t.Run(id, func(t *testing.T) {
			body := `{"name":"Dach","kind":"fund","activeFrom":"2026-01"` + tt.fields + `}`
			putNoContent(t, server, "/api/snapshot-items/"+id, body)
			// Adding the same one again does nothing.
			putNoContent(t, server, "/api/snapshot-items/"+id, body)
			for _, month := range []string{"2026-01", "2026-09"} {
				requireTarget(t, server, month, id, tt.want)
			}
		})
	}
}

func editTarget(t *testing.T, server http.Handler, id, body string) {
	t.Helper()
	requireStatus(t, request(server, http.MethodPatch, "/api/snapshot-items/"+id+"/target", body), http.StatusNoContent)
}

func TestEachPartOfATargetIsEditedAndClearedAlone(t *testing.T) {
	server := skarbonkaServer(t)
	for _, step := range []struct{ edit, want string }{
		{`{"targetGrosz":600000}`, `{"targetGrosz":600000}`},
		{`{"targetMonth":"2027-05"}`, `{"targetGrosz":600000,"targetMonth":"2027-05"}`},
		{`{"note":" Dach "}`, `{"note":"Dach","targetGrosz":600000,"targetMonth":"2027-05"}`},
		{`{"targetGrosz":700000}`, `{"note":"Dach","targetGrosz":700000,"targetMonth":"2027-05"}`},
		{`{}`, `{"note":"Dach","targetGrosz":700000,"targetMonth":"2027-05"}`},
		{`{"targetGrosz":null}`, `{"note":"Dach","targetMonth":"2027-05"}`},
		{`{"targetMonth":null,"targetGrosz":999999999999}`, `{"note":"Dach","targetGrosz":999999999999}`},
		{`{"note":"  "}`, `{"targetGrosz":999999999999}`},
		{`{"targetGrosz":1,"targetMonth":"2019-01","note":"` + strings.Repeat("ż", 500) + ` "}`,
			`{"note":"` + strings.Repeat("ż", 500) + `","targetGrosz":1,"targetMonth":"2019-01"}`},
		{`{"targetGrosz":null,"targetMonth":null,"note":""}`, `{}`},
	} {
		editTarget(t, server, "fwn", step.edit)
		for _, month := range []string{"2026-01", "2026-09"} {
			requireTarget(t, server, month, "fwn", step.want)
		}
	}
}

func TestAWrongTargetIsRefused(t *testing.T) {
	server := skarbonkaServer(t)
	const target = `{"note":"Dach","targetGrosz":600000,"targetMonth":"2027-05"}`
	editTarget(t, server, "fwn", target)
	for name, fields := range map[string]string{
		"an amount of zero": `"targetGrosz":0`, "a negative amount": `"targetGrosz":-1`, "too large an amount": `"targetGrosz":1000000000000`,
		"month 13": `"targetMonth":"2027-13"`, "the year 0": `"targetMonth":"0000-01"`, "no month": `"targetMonth":""`,
		"a long note": `"note":"` + strings.Repeat("ż", 501) + `"`,
	} {
		t.Run(name, func(t *testing.T) {
			// Nothing of a refused edit is saved.
			requireStatus(t, request(server, http.MethodPatch, "/api/snapshot-items/fwn/target", `{"note":"Inny",`+fields+`}`), http.StatusUnprocessableEntity)
			requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/new",
				`{"name":"Nowa","kind":"fund","activeFrom":"2026-01",`+fields+`}`), http.StatusUnprocessableEntity)
		})
	}
	requireTarget(t, server, "2026-01", "fwn", target)
	requireStatus(t, request(server, http.MethodPatch, "/api/snapshot-items/missing/target", `{"note":"X"}`), http.StatusConflict)
	if names := snapshotNames(t, server, "2026-01"); len(names) != 1 {
		t.Fatalf("items = %v, want none of the refused ones", names)
	}
}

func TestOnlyASkarbonkaCanHaveATarget(t *testing.T) {
	server := skarbonkaServer(t)
	for _, kind := range []string{"account", "deposit", "cash", "asset", "investment", "liability"} {
		t.Run(kind, func(t *testing.T) {
			for _, fields := range []string{`"targetGrosz":600000`, `"targetMonth":"2027-05"`, `"note":"Dach"`} {
				requireStatus(t, request(server, http.MethodPut, "/api/snapshot-items/"+kind,
					`{"name":"Inna","kind":"`+kind+`","activeFrom":"2026-01",`+fields+`}`), http.StatusUnprocessableEntity)
			}
			putNoContent(t, server, "/api/snapshot-items/"+kind, `{"name":"Inna","kind":"`+kind+`","activeFrom":"2026-01"}`)
			for _, fields := range []string{`"targetGrosz":600000`, `"targetMonth":"2027-05"`, `"note":"Dach"`} {
				requireStatus(t, request(server, http.MethodPatch, "/api/snapshot-items/"+kind+"/target", `{`+fields+`}`), http.StatusConflict)
			}
			requireTarget(t, server, "2026-01", kind, `{}`)
		})
	}
}

func TestARepeatedTargetEditAppliesOnce(t *testing.T) {
	server := skarbonkaServer(t)
	send := func(body string) int {
		req := httptest.NewRequest(http.MethodPatch, "http://localhost/api/snapshot-items/fwn/target", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "1b67c5b6-6b95-4120-ad2e-580fd1aee4e1")
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		return res.Code
	}
	editTarget(t, server, "fwn", `{"targetGrosz":600000}`)
	if status := send(`{"targetGrosz":null}`); status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", status)
	}
	// Another device sets it again before the edit is repeated.
	editTarget(t, server, "fwn", `{"targetGrosz":700000}`)
	if status := send(`{"targetGrosz":null}`); status != http.StatusNoContent {
		t.Fatalf("repeated: status = %d, want 204", status)
	}
	requireTarget(t, server, "2026-01", "fwn", `{"targetGrosz":700000}`)
	// Clearing the amount and leaving it out are different changes.
	if status := send(`{}`); status != http.StatusConflict {
		t.Fatalf("another change under the same save: status = %d, want 409", status)
	}
}

func TestATargetChangesNothingElse(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/bank", `{"name":"Konto","kind":"account","activeFrom":"2026-01"}`)
	setAmount(t, server, janPath, "bank", 1200000)
	putNoContent(t, server, "/api/snapshot-items/roof", `{"name":"Dach","kind":"fund","activeFrom":"2026-01","holdingIds":["bank"]}`)
	setAmount(t, server, janPath, "roof", 300000)
	finishWithoutBudget(t, server, janPath)
	setAmount(t, server, febPath, "bank", 1200000)
	transact(t, server, "fwn", "repair", "2026-02-10", -150000)

	const target = `"targetGrosz":600000,"targetMonth":"2026-01","note":"Blacha"`
	read := func(month string) string {
		return request(server, http.MethodGet, month+"/snapshot", "").Body.String()
	}
	others := []string{janPath + "/status", febPath + "/status", febPath + "/budget", "/api/fwn/2026", "/api/bills"}
	var before []string
	for _, path := range others {
		before = append(before, request(server, http.MethodGet, path, "").Body.String())
	}
	january, february := read(janPath), read(febPath)
	editTarget(t, server, "roof", `{`+target+`}`) // also while January is finished
	// Only the open month suggests a contribution.
	const suggested = `,"suggestedContributionGrosz":300000,"targetStatus":"overdue"`
	if !strings.Contains(read(febPath), suggested) {
		t.Errorf("February = %s, want it with %s", read(febPath), suggested)
	}
	february = strings.Replace(february, `"startGrosz":300000,"transactions":[]`, `"startGrosz":300000,"transactions":[]`+suggested, 1)
	for month, want := range map[string]string{janPath: january, febPath: february} {
		// Balances, transactions, coverage and net worth are what they were.
		if got := strings.ReplaceAll(read(month), `,`+target, ""); got != want {
			t.Errorf("%s = %s, want only the target added to %s", month, got, want)
		}
	}
	for i, path := range others {
		if got := request(server, http.MethodGet, path, "").Body.String(); got != before[i] {
			t.Errorf("%s changed to %s", path, got)
		}
	}
	finishWithoutBudget(t, server, febPath)
	expectAmount(t, entryIn(t, server, "2026-02", "roof").AmountGrosz, 300000)
}

func requireContribution(t *testing.T, server http.Handler, month string, want int64, status string) {
	t.Helper()
	entry := entryIn(t, server, month, "fwn")
	expectAmount(t, entry.SuggestedContributionGrosz, want)
	if entry.TargetStatus != status {
		t.Fatalf("target status in %s = %q, want %q", month, entry.TargetStatus, status)
	}
}

func TestTheSuggestedContributionStaysTheSameAllMonth(t *testing.T) {
	server := skarbonkaServer(t) // 10 000 zł at the end of January
	// 6 000 zł are missing, over February–May.
	editTarget(t, server, "fwn", `{"targetGrosz":1600000,"targetMonth":"2026-05"}`)
	requireContribution(t, server, "2026-02", 150000, "")

	putNoContent(t, server, febPath+"/budget/savings", `{"name":"Wpłata","kind":"variable","defaultAmountGrosz":null}`)
	putNoContent(t, server, febPath+"/budget/savings/destination", `{"destinationId":"fwn"}`)
	putNoContent(t, server, febPath+"/budget/savings/recorded-amount", `{"recordedAmountGrosz":150000}`)
	requireContribution(t, server, "2026-02", 150000, "")
	transact(t, server, "fwn", "repair", "2026-02-10", -60000)
	transact(t, server, "fwn", "refund", "2026-02-10", 30000)
	requireContribution(t, server, "2026-02", 150000, "")

	// March counts all of them, and an amount set in February too: 4 800 zł over March–May,
	// and then 3 000 zł.
	requireContribution(t, server, "2026-03", 160000, "")
	setAmount(t, server, febPath, "fwn", 1300000)
	requireContribution(t, server, "2026-02", 150000, "")
	requireContribution(t, server, "2026-03", 100000, "")

	// The month shown decides, not today's date.
	requireContribution(t, server, "2026-05", 300000, "")
	requireContribution(t, server, "2026-06", 300000, "overdue")
	transact(t, server, "fwn", "bonus", "2026-06-10", 300000)
	requireContribution(t, server, "2026-06", 300000, "reached")
	requireContribution(t, server, "2026-07", 0, "reached")
}

func TestAFirstBalanceStartsTheSuggestedContribution(t *testing.T) {
	server := skarbonkaServer(t)
	putNoContent(t, server, "/api/snapshot-items/roof", `{"name":"Dach","kind":"fund","activeFrom":"2026-02","targetGrosz":600000,"targetMonth":"2026-07"}`)
	leaveWithoutBalance(t, server, "2026-02", "roof")
	if got := entryIn(t, server, "2026-02", "roof"); got.SuggestedContributionGrosz != nil || got.TargetStatus != "" {
		t.Fatalf("without a balance = %+v, want nothing suggested", got)
	}
	setAmount(t, server, febPath, "roof", 300000)
	expectAmount(t, entryIn(t, server, "2026-02", "roof").SuggestedContributionGrosz, 50000)
	// Without a target there is nothing to suggest.
	if got := entryIn(t, server, "2026-02", "fwn"); got.SuggestedContributionGrosz != nil || got.TargetStatus != "" {
		t.Fatalf("without a target = %+v, want nothing suggested", got)
	}
}

func TestAFinishedMonthSuggestsNoContribution(t *testing.T) {
	server := skarbonkaServer(t)
	editTarget(t, server, "fwn", `{"targetGrosz":1600000,"targetMonth":"2025-12"}`)
	requireContribution(t, server, "2026-01", 600000, "overdue")
	finishWithoutBudget(t, server, janPath)
	if got := entryIn(t, server, "2026-01", "fwn"); got.SuggestedContributionGrosz != nil || got.TargetStatus != "" {
		t.Fatalf("finished = %+v, want nothing suggested", got)
	}
}
