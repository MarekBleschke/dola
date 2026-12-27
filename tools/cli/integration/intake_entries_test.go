package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

// The date that the tests change, and the seeded meal types of a new Ziva.
const (
	eatenOn   = "2026-12-05"
	breakfast = "1"
	lunch     = "2"
)

type intakeEntry struct {
	ID       int64
	Kind     string
	Name     string
	PlanName string `json:"planName"`
	Calories *float64
	Protein  *float64
	Macros   struct{ Calories float64 }
}

// intakeOn reads a date from Ziva itself, one text per entry: its meal type,
// name and what it adds.
func intakeOn(t *testing.T, ziva *testsupport.Ziva, date string) (rows []string, entries []intakeEntry) {
	t.Helper()
	return readIntake(t, ziva.Request(t, http.MethodGet, "/intake-days/"+date, nil))
}

func readIntake(t *testing.T, data []byte) (rows []string, entries []intakeEntry) {
	t.Helper()
	var day struct {
		MealTypes []struct {
			Name    string
			Entries []intakeEntry
		} `json:"mealTypes"`
	}
	if err := json.Unmarshal(data, &day); err != nil {
		t.Fatal(err)
	}
	for _, mealType := range day.MealTypes {
		for _, entry := range mealType.Entries {
			rows = append(rows, fmt.Sprintf("%s: %s %g", mealType.Name, entry.Name, entry.Macros.Calories))
			entries = append(entries, entry)
		}
	}
	return rows, entries
}

// expectDay requires that a command returned the day, and that Ziva holds it so.
func expectDay(t *testing.T, ziva *testsupport.Ziva, result testsupport.Result, want ...string) []intakeEntry {
	t.Helper()
	result.Object(t)
	returned, _ := readIntake(t, []byte(result.Stdout))
	saved, entries := intakeOn(t, ziva, eatenOn)
	if !reflect.DeepEqual(returned, want) || !reflect.DeepEqual(saved, want) {
		t.Errorf("ziva-cli %s returned %q and Ziva has %q, want %q", strings.Join(result.Args, " "), returned, saved, want)
	}
	return entries
}

func madeID(t *testing.T, data json.RawMessage) string {
	t.Helper()
	return fmt.Sprint(decodeObject(t, data)["id"])
}

var made = map[string]any{"calories": 400, "protein": 10, "carbs": 60, "fat": 8}

func createFood(t *testing.T, ziva *testsupport.Ziva) string {
	t.Helper()
	return madeID(t, ziva.Request(t, http.MethodPost, "/foods", map[string]any{
		"name": "Oats", "basis": "g", "macros": made, "portions": []map[string]any{{"name": "cup", "amount": 90}},
	}))
}

func eat(t *testing.T, ziva *testsupport.Ziva, date string, mealType int, name string, calories float64) string {
	t.Helper()
	ziva.Request(t, http.MethodPost, "/intake-days/"+date+"/entries", map[string]any{"mealTypeId": mealType, "name": name, "calories": calories, "protein": 5})
	_, entries := intakeOn(t, ziva, date)
	for _, entry := range entries {
		if entry.Name == name {
			return fmt.Sprint(entry.ID)
		}
	}
	t.Fatalf("no %s on %s", name, date)
	return ""
}

func TestIntakeAddFoodTakesAFoodOrACatalogProduct(t *testing.T) {
	ziva := testsupport.StartZivaWithCatalog(t, testsupport.CatalogFixture(t))
	oats := createFood(t, ziva)

	expectDay(t, ziva, testsupport.Run(t, ziva.BaseURL, "intake", "add-food", eatenOn, "--meal-type", breakfast, "--food", oats, "--amount", "0.5", "--unit", "cup"),
		"Breakfast: Oats 180")
	expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "add-food", eatenOn, "--meal-type", lunch, "--catalog-key", "off:5901234123457", "--amount", "20", "--unit", "g"),
		"Breakfast: Oats 180", "Lunch: Ser żółty Gouda (Mlekovita) 70")

	problem := testsupport.Run(t, ziva.BaseURL, "intake", "add-food", eatenOn, "--meal-type", breakfast, "--food", oats, "--amount", "1", "--unit", "spoon").Fails(t, 1, "validation_failed")
	if len(problem.Errors) != 1 || problem.Errors[0].Location != "unit" {
		t.Errorf("problem = %+v, want one about the unit", problem)
	}
}

func TestIntakeAddNewFoodMakesTheFoodAndTheEntryOnce(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	bar := `{"name":"Oat bar","basis":"g","macros":{"calories":400,"protein":8,"carbs":60,"fat":15},"portion":{"name":"bar","amount":40}}`
	args := []string{"intake", "add-new-food", eatenOn, "--meal-type", breakfast, "--amount", "2", "--unit", "bar"}

	expectDay(t, ziva, testsupport.RunJSON(t, ziva.LosingAnswers(t, 1), bar, args...), "Breakfast: Oat bar 320")

	testsupport.RunJSON(t, ziva.BaseURL, strings.Replace(bar, "Oat bar", "", 1), args...).Fails(t, 1, "validation_failed")
	var foods []any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/foods", nil), &foods); err != nil || len(foods) != 1 {
		t.Errorf("Ziva has the foods %v, %v; want only the bar", foods, err)
	}
}

func TestIntakeAddRecipe(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	dal := madeID(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{"name": "Dal", "macroOverride": made}))

	expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "add-recipe", eatenOn, "--meal-type", lunch, "--recipe", dal, "--servings", "1.5"),
		"Lunch: Dal 600")

	problem := testsupport.Run(t, ziva.BaseURL, "intake", "add-recipe", eatenOn, "--meal-type", lunch, "--recipe", "999", "--servings", "1").Fails(t, 1, "validation_failed")
	if len(problem.Errors) != 1 || problem.Errors[0].Location != "recipeId" {
		t.Errorf("problem = %+v, want one about the recipe", problem)
	}
}

func TestIntakeAddCaloriesCanBeRepeatedWithItsKey(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	args := []string{"intake", "add-calories", eatenOn, "--meal-type", breakfast, "--name", "Bun", "--calories", "250", "--protein", "7.5"}
	problem := testsupport.Run(t, ziva.LosingAnswers(t, 2), args...).Fails(t, 1, "outcome_unknown")
	key := fmt.Sprint(problem.Details["requestKey"])

	entries := expectDay(t, ziva, testsupport.Run(t, ziva.BaseURL, append(args, "--request-key", key)...), "Breakfast: Bun 250")
	if entry := entries[0]; entry.Protein == nil || *entry.Protein != 7.5 {
		t.Errorf("entry = %+v, want 7.5 g protein", entry)
	}
	testsupport.Run(t, ziva.BaseURL, "intake", "add-calories", "2026-12-06", "--meal-type", breakfast, "--name", "Bun", "--calories", "250", "--protein", "7.5", "--request-key", key).Fails(t, 1, "key_reused")
	testsupport.Run(t, ziva.BaseURL, "intake", "remove-entry", eatenOn, "--entry", fmt.Sprint(entries[0].ID)).Object(t)
	testsupport.Run(t, ziva.BaseURL, append(args, "--request-key", key)...).Fails(t, 1, "result_deleted")

	testsupport.Run(t, ziva.BaseURL, "intake", "add-calories", eatenOn, "--meal-type", "99", "--name", "Bun", "--calories", "250").Fails(t, 1, "validation_failed")
	if rows, _ := intakeOn(t, ziva, eatenOn); len(rows) != 0 {
		t.Errorf("the day has %q, want nothing", rows)
	}
}

func TestIntakeRecentEntriesAreListedAndAddedAgain(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	eat(t, ziva, "2026-12-01", 1, "Toast", 200)
	coffee := eat(t, ziva, "2026-12-02", 1, "Coffee", 30)

	var recent struct{ Entries []intakeEntry }
	testsupport.Run(t, ziva.BaseURL, "intake", "list-recent", "--meal-type", breakfast).Decode(t, &recent)
	if len(recent.Entries) != 2 || fmt.Sprint(recent.Entries[0].ID) != coffee || recent.Entries[1].Name != "Toast" {
		t.Fatalf("recent = %+v, want Coffee and Toast", recent.Entries)
	}

	expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "add-recent", eatenOn, "--meal-type", lunch, "--entry", coffee), "Lunch: Coffee 30")

	problem := testsupport.Run(t, ziva.BaseURL, "intake", "add-recent", eatenOn, "--meal-type", lunch, "--entry", "999").Fails(t, 1, "not_found")
	if !strings.Contains(problem.Fix, "list-recent") {
		t.Errorf("fix = %q, want it to name list-recent", problem.Fix)
	}
}

func TestIntakeDaysAndMealsAreCopied(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	eat(t, ziva, "2026-12-04", 1, "Toast", 200)
	eat(t, ziva, "2026-12-04", 2, "Soup", 300)

	expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "copy-day", eatenOn, "--from", "2026-12-04"), "Breakfast: Toast 200", "Lunch: Soup 300")
	expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "copy-meal", eatenOn, "--meal-type", breakfast, "--from", "2026-12-04", "--from-meal-type", lunch),
		"Breakfast: Toast 200", "Breakfast: Soup 300", "Lunch: Soup 300")

	testsupport.Run(t, ziva.BaseURL, "intake", "copy-day", eatenOn, "--from", "2026-12-01").Fails(t, 1, "validation_failed")
	testsupport.Run(t, ziva.BaseURL, "intake", "copy-meal", eatenOn, "--meal-type", lunch, "--from", eatenOn, "--from-meal-type", lunch).Fails(t, 1, "validation_failed")
}

func TestPlansAndPlanDaysAreCopiedIntoIntake(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	testsupport.Run(t, ziva.BaseURL, "intake", "copy-plan", eatenOn, "--plan", "current").Fails(t, 1, "no_current_plan")
	plan := madeID(t, ziva.Request(t, http.MethodPost, "/plans", map[string]any{"name": "Sample week"}))
	placeholder := func(name string) []map[string]any {
		return []map[string]any{{"mealTypeId": 1, "recipeId": nil, "placeholderName": name, "servings": 1}}
	}
	var saved struct {
		ID   int64
		Days []struct{ ID int64 }
	}
	if err := json.Unmarshal(ziva.Request(t, http.MethodPut, "/plans/"+plan, map[string]any{
		"revision": 1, "name": "Sample week", "cookOrder": []int{},
		"days": []map[string]any{{"label": "Mon", "meals": placeholder("Porridge")}, {"label": "Tue", "meals": placeholder("Eggs")}},
	}), &saved); err != nil {
		t.Fatal(err)
	}
	ziva.Request(t, http.MethodPut, "/current-plan", map[string]any{"planId": saved.ID})

	entries := expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "copy-plan", eatenOn, "--plan", "current"), "Breakfast: Porridge 0")
	if entries[0].PlanName != "Sample week" {
		t.Errorf("entry = %+v, want the plan's name", entries[0])
	}
	if next, _ := intakeOn(t, ziva, "2026-12-06"); !reflect.DeepEqual(next, []string{"Breakfast: Eggs 0"}) {
		t.Errorf("the next date has %q, want the plan's second day", next)
	}

	expectDay(t, ziva, testsupport.Run(t, ziva.LosingAnswers(t, 1), "intake", "copy-plan-day", eatenOn, "--plan", plan, "--day", fmt.Sprint(saved.Days[1].ID)),
		"Breakfast: Porridge 0", "Breakfast: Eggs 0")
	testsupport.Run(t, ziva.BaseURL, "intake", "copy-plan-day", eatenOn, "--plan", plan, "--day", "999").Fails(t, 1, "validation_failed")
}

func TestIntakeEntriesAreCorrected(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	oats := createFood(t, ziva)
	dal := madeID(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{"name": "Dal", "macroOverride": made}))
	stew := fmt.Sprint(ziva.CreateRecipe(t, "Stew").ID)
	run := func(args ...string) testsupport.Result {
		return testsupport.Run(t, ziva.BaseURL, append([]string{"intake", args[0], eatenOn}, args[1:]...)...)
	}
	run("add-food", "--meal-type", breakfast, "--food", oats, "--amount", "1", "--unit", "cup").Object(t)
	run("add-recipe", "--meal-type", breakfast, "--recipe", dal, "--servings", "1").Object(t)
	run("add-recipe", "--meal-type", breakfast, "--recipe", stew, "--servings", "2").Object(t)
	bun := eat(t, ziva, eatenOn, 1, "Bun", 200)
	_, entries := intakeOn(t, ziva, eatenOn)
	food, known, unknown := fmt.Sprint(entries[0].ID), fmt.Sprint(entries[1].ID), fmt.Sprint(entries[2].ID)

	// The unit stays unless another is given.
	expectDay(t, ziva, run("set-amount", "--entry", food, "--amount", "0.5"), "Breakfast: Oats 180", "Breakfast: Dal 400", "Breakfast: Stew 0", "Breakfast: Bun 200")
	expectDay(t, ziva, run("set-amount", "--entry", food, "--amount", "50", "--unit", "g"), "Breakfast: Oats 200", "Breakfast: Dal 400", "Breakfast: Stew 0", "Breakfast: Bun 200")
	expectDay(t, ziva, run("set-servings", "--entry", known, "--servings", "0.5"), "Breakfast: Oats 200", "Breakfast: Dal 200", "Breakfast: Stew 0", "Breakfast: Bun 200")
	expectDay(t, ziva, run("type-calories", "--entry", unknown, "--calories", "600"), "Breakfast: Oats 200", "Breakfast: Dal 200", "Breakfast: Stew 600", "Breakfast: Bun 200")
	changed := expectDay(t, ziva, run("edit-calories", "--entry", bun, "--calories", "250"), "Breakfast: Oats 200", "Breakfast: Dal 200", "Breakfast: Stew 600", "Breakfast: Bun 250")
	if last := changed[3]; last.Protein == nil || *last.Protein != 5 {
		t.Errorf("entry = %+v, want the 5 g protein kept", last)
	}
	expectDay(t, ziva, run("move-entry", "--entry", bun, "--meal-type", lunch), "Breakfast: Oats 200", "Breakfast: Dal 200", "Breakfast: Stew 600", "Lunch: Bun 250")
	expectDay(t, ziva, run("remove-entry", "--entry", unknown), "Breakfast: Oats 200", "Breakfast: Dal 200", "Lunch: Bun 250")

	// A command that doesn't fit the entry's kind names the one that does.
	for _, test := range []struct{ args, fix string }{
		{"set-servings --entry " + food + " --servings 2", "set-amount"},
		{"set-amount --entry " + known + " --amount 2", "set-servings"},
		{"type-calories --entry " + known + " --calories 2", "set-servings"},
		{"edit-calories --entry " + known + " --calories 2", "set-servings"},
		{"set-amount --entry " + bun + " --amount 2", "edit-calories"},
	} {
		if problem := run(strings.Fields(test.args)...).Fails(t, 2, "wrong_usage"); !strings.Contains(problem.Fix, test.fix) {
			t.Errorf("%s: fix = %q, want %s", test.args, problem.Fix, test.fix)
		}
	}
	for _, args := range []string{
		"set-amount --entry 999 --amount 2", "set-servings --entry 999 --servings 2", "type-calories --entry 999 --calories 2",
		"edit-calories --entry 999 --calories 2", "move-entry --entry 999 --meal-type 1", "remove-entry --entry 999",
	} {
		if problem := run(strings.Fields(args)...).Fails(t, 1, "not_found"); problem.Details["date"] != eatenOn || problem.Details["entryId"] != float64(999) {
			t.Errorf("%s: details = %v, want the date and the entry", args, problem.Details)
		}
	}
	expectDay(t, ziva, testsupport.Run(t, ziva.BaseURL, "intake", "get", eatenOn), "Breakfast: Oats 200", "Breakfast: Dal 200", "Lunch: Bun 250")
}

func TestClearingAnIntakeDayNeedsConfirmation(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	eat(t, ziva, eatenOn, 1, "Toast", 200)
	eat(t, ziva, eatenOn, 2, "Soup", 300)
	eat(t, ziva, "2026-12-06", 1, "Coffee", 30)
	record, effects := map[string]any{"type": "intake-day", "date": eatenOn}, map[string]any{"entries": float64(2)}

	refused := testsupport.Run(t, ziva.BaseURL, "intake", "clear-day", eatenOn).Fails(t, 1, "confirmation_required")
	if !reflect.DeepEqual(refused.Details["record"], record) || !reflect.DeepEqual(refused.Details["effects"], effects) {
		t.Errorf("details = %v, want %v and %v", refused.Details, record, effects)
	}
	want := map[string]any{"status": "dry_run", "record": record, "effects": effects}
	if got := testsupport.Run(t, ziva.BaseURL, "intake", "clear-day", eatenOn, "--dry-run", "--yes").Object(t); !reflect.DeepEqual(got, want) {
		t.Errorf("dry run = %v, want %v", got, want)
	}
	if rows, _ := intakeOn(t, ziva, eatenOn); len(rows) != 2 {
		t.Fatalf("the day has %q, want it unchanged", rows)
	}

	want["status"] = "deleted"
	if got := testsupport.Run(t, ziva.BaseURL, "intake", "clear-day", eatenOn, "--yes").Object(t); !reflect.DeepEqual(got, want) {
		t.Errorf("result = %v, want %v", got, want)
	}
	cleared, _ := intakeOn(t, ziva, eatenOn)
	next, _ := intakeOn(t, ziva, "2026-12-06")
	if len(cleared) != 0 || len(next) != 1 {
		t.Errorf("the dates have %q and %q, want only the next one kept", cleared, next)
	}
	testsupport.Run(t, ziva.BaseURL, "intake", "clear-day", "2026-02-30", "--yes").Fails(t, 1, "validation_failed")
}
