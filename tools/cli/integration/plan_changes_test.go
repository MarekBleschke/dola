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

// planShape is what these tests look at in a plan document.
type planShape struct {
	Revision, AddedID int64
	Days              []struct {
		ID    int64
		Label string
		Meals []struct {
			ID, MealTypeID  int64
			RecipeID        *int64
			PlaceholderName string
			Servings        float64
		}
	}
}

func shapeOf(t *testing.T, result testsupport.Result) planShape {
	t.Helper()
	var plan planShape
	result.Decode(t, &plan)
	return plan
}

func (p planShape) labels() string {
	labels := []string{}
	for _, day := range p.Days {
		labels = append(labels, day.Label)
	}
	return strings.Join(labels, " ")
}

// markCurrent makes the plan the one that `current` names.
func markCurrent(t *testing.T, ziva *testsupport.Ziva, id string) {
	t.Helper()
	ziva.Request(t, http.MethodPut, "/current-plan", json.RawMessage(`{"planId":`+id+`}`))
}

func mealTypeIDs(t *testing.T, ziva *testsupport.Ziva) []int64 {
	t.Helper()
	var types []struct{ ID int64 }
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/meal-types", nil), &types); err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, mealType := range types {
		ids = append(ids, mealType.ID)
	}
	return ids
}

func TestPlanDaysAreAddedRenamedAndMoved(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	markCurrent(t, ziva, id)
	soup := ziva.CreateRecipe(t, "Soup")
	mealType := firstMealType(t, ziva)

	day := fmt.Sprintf(`{"label":"Tue","meals":[{"mealTypeId":%d,"recipeId":%d,"servings":2}]}`, mealType, soup.ID)
	plan := shapeOf(t, testsupport.RunJSON(t, ziva.BaseURL, day, "plans", "add-day", "current"))
	if plan.labels() != "Mon Tue" || plan.AddedID != plan.Days[1].ID || *plan.Days[1].Meals[0].RecipeID != soup.ID {
		t.Fatalf("add-day = %+v, want Tue with soup at the end and its ID", plan)
	}
	mon, tue := fmt.Sprint(plan.Days[0].ID), fmt.Sprint(plan.Days[1].ID)
	for _, step := range []struct {
		input string
		args  []string
		want  string
	}{
		{`{"label":"First"}`, []string{"add-day", id, "--top"}, "First Mon Tue"},
		{`{"label":"Between"}`, []string{"add-day", id, "--after", mon}, "First Mon Between Tue"},
		{"", []string{"rename-day", "current", "--day", tue, "--label", "Sat"}, "First Mon Between Sat"},
		{"", []string{"move-day", id, "--day", tue, "--top"}, "Sat First Mon Between"},
		{"", []string{"move-day", "current", "--day", tue, "--after", mon}, "First Mon Sat Between"},
		{"", []string{"move-day", id, "--day", mon, "--bottom"}, "First Sat Between Mon"},
	} {
		got := shapeOf(t, testsupport.RunJSON(t, ziva.BaseURL, step.input, append([]string{"plans"}, step.args...)...))
		if got.labels() != step.want {
			t.Errorf("%v made %q, want %q", step.args, got.labels(), step.want)
		}
	}

	before := readPlan(t, ziva, id)
	missing := testsupport.Run(t, ziva.BaseURL, "plans", "move-day", id, "--day", "999", "--top").Fails(t, 1, "not_found")
	if !strings.Contains(missing.Message, "day 999") || !strings.Contains(missing.Fix, "plans get "+id) {
		t.Errorf("problem = %+v, want the day named and how to find its ID", missing)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "rename-day", id, "--day", "999", "--label", "Sun").Fails(t, 1, "not_found")
	testsupport.RunJSON(t, ziva.BaseURL, `{"label":"Sun"}`, "plans", "add-day", id, "--after", "999").Fails(t, 1, "not_found")
	invalid := testsupport.RunJSON(t, ziva.BaseURL, strings.Replace(day, `"servings":2`, `"servings":0`, 1), "plans", "add-day", id).Fails(t, 1, "validation_failed")
	if len(invalid.Errors) != 1 || invalid.Errors[0].Location != "meals[0].servings" {
		t.Errorf("problem = %+v, want one at meals[0].servings", invalid)
	}
	if !reflect.DeepEqual(readPlan(t, ziva, id), before) {
		t.Error("a refused command changed the plan")
	}
}

func TestPlansRemoveDayNeedsYesOnlyForADayWithMeals(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	markCurrent(t, ziva, id)
	plan := shapeOf(t, testsupport.RunJSON(t, ziva.BaseURL, `{"label":"Tue"}`, "plans", "add-day", id))
	mon, tue := fmt.Sprint(plan.Days[0].ID), fmt.Sprint(plan.Days[1].ID)
	record := map[string]any{"type": "plan-day", "id": float64(plan.Days[0].ID), "name": "Mon", "planId": float64(1)}
	effects := map[string]any{"meals": float64(1)}

	refused := testsupport.Run(t, ziva.BaseURL, "plans", "remove-day", "current", "--day", mon).Fails(t, 1, "confirmation_required")
	if !reflect.DeepEqual(refused.Details["record"], record) || !reflect.DeepEqual(refused.Details["effects"], effects) ||
		!strings.Contains(refused.Fix, id+" in place of current") {
		t.Errorf("problem = %+v", refused)
	}
	for _, day := range []string{mon, tue} {
		if preview := testsupport.Run(t, ziva.BaseURL, "plans", "remove-day", id, "--day", day, "--yes", "--dry-run").Object(t); preview["status"] != "dry_run" {
			t.Errorf("dry run = %v", preview)
		}
	}
	if days := shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "get", id)).labels(); days != "Mon Tue" {
		t.Errorf("the plan has the days %q before a removal, want both", days)
	}

	empty := testsupport.Run(t, ziva.BaseURL, "plans", "remove-day", id, "--day", tue).Object(t)
	if empty["status"] != "deleted" || !reflect.DeepEqual(empty["effects"], map[string]any{"meals": float64(0)}) {
		t.Errorf("removing a day without meals = %v", empty)
	}
	removed := testsupport.Run(t, ziva.BaseURL, "plans", "remove-day", "current", "--day", mon, "--yes").Object(t)
	if removed["status"] != "deleted" || !reflect.DeepEqual(removed["record"], record) || !reflect.DeepEqual(removed["effects"], effects) {
		t.Errorf("remove-day = %v", removed)
	}
	if days := shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "get", id)).labels(); days != "" {
		t.Errorf("the plan still has %q", days)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "remove-day", id, "--day", mon, "--yes").Fails(t, 1, "not_found")
}

func TestPlanMealsAreAddedEditedAndRemoved(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	markCurrent(t, ziva, id)
	soup, stew := ziva.CreateRecipe(t, "Soup"), ziva.CreateRecipe(t, "Stew")
	types := mealTypeIDs(t, ziva)
	first, second := fmt.Sprint(types[0]), fmt.Sprint(types[1])
	plan := shapeOf(t, testsupport.RunJSON(t, ziva.BaseURL, `{"label":"Tue"}`, "plans", "add-day", id))
	mon, tue, leftovers := fmt.Sprint(plan.Days[0].ID), fmt.Sprint(plan.Days[1].ID), plan.Days[0].Meals[0]

	plan = shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "add-meal", "current", "--day", mon, "--meal-type", second,
		"--recipe", fmt.Sprint(soup.ID), "--servings", "1.5"))
	added := plan.Days[0].Meals[1]
	if added.ID != plan.AddedID || *added.RecipeID != soup.ID || added.Servings != 1.5 || plan.Days[0].Meals[0] != leftovers {
		t.Fatalf("add-meal = %+v, want soup after the leftovers", plan)
	}
	mealID := fmt.Sprint(added.ID)
	out := shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "add-meal", id, "--day", tue, "--meal-type", first, "--placeholder", "Out", "--servings", "1"))
	if meals := out.Days[1].Meals; len(meals) != 1 || meals[0].PlaceholderName != "Out" || meals[0].RecipeID != nil {
		t.Errorf("add-meal = %+v, want a placeholder on Tue", out)
	}

	// Only what is given changes.
	plan = shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "edit-meal", id, "--meal", mealID, "--recipe", fmt.Sprint(stew.ID)))
	if got := plan.Days[0].Meals[1]; got.ID != added.ID || *got.RecipeID != stew.ID || got.Servings != 1.5 || got.MealTypeID != added.MealTypeID {
		t.Errorf("edit-meal = %+v, want only another recipe", got)
	}
	plan = shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "edit-meal", "current", "--meal", mealID, "--placeholder", "Buffet", "--servings", "1"))
	if got := plan.Days[0].Meals[1]; got.PlaceholderName != "Buffet" || got.RecipeID != nil || got.Servings != 1 {
		t.Errorf("edit-meal = %+v, want a placeholder", got)
	}
	plan = shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "edit-meal", id, "--meal", mealID, "--day", tue, "--meal-type", first))
	if len(plan.Days[0].Meals) != 1 || len(plan.Days[1].Meals) != 2 || plan.Days[1].Meals[1].ID != added.ID || plan.Days[1].Meals[1].MealTypeID != types[0] {
		t.Errorf("edit-meal = %+v, want the meal on Tue as the first meal type", plan)
	}

	missing := testsupport.Run(t, ziva.BaseURL, "plans", "edit-meal", id, "--meal", "999", "--servings", "2").Fails(t, 1, "not_found")
	if !strings.Contains(missing.Message, "meal 999") {
		t.Errorf("problem = %+v, want the meal named", missing)
	}
	invalid := testsupport.Run(t, ziva.BaseURL, "plans", "add-meal", id, "--day", mon, "--meal-type", first, "--recipe", "999", "--servings", "1").Fails(t, 1, "validation_failed")
	if len(invalid.Errors) != 1 || invalid.Errors[0].Location != "recipeId" {
		t.Errorf("problem = %+v, want one at recipeId", invalid)
	}

	plan = shapeOf(t, testsupport.Run(t, ziva.BaseURL, "plans", "remove-meal", "current", "--meal", mealID))
	if len(plan.Days[1].Meals) != 1 || plan.Days[1].Meals[0].PlaceholderName != "Out" || len(plan.Days[0].Meals) != 1 {
		t.Errorf("remove-meal = %+v, want the other meals left", plan)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "remove-meal", id, "--meal", mealID).Fails(t, 1, "not_found")
}

func TestAPlanDayOrMealWhoseAnswerIsLostIsAddedOnce(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id := createFilledPlan(t, ziva, "Sample week")
	markCurrent(t, ziva, id)
	plan := shapeOf(t, testsupport.RunJSON(t, ziva.LosingAnswers(t, 1), `{"label":"Tue"}`, "plans", "add-day", id))
	if plan.labels() != "Mon Tue" || plan.AddedID != plan.Days[1].ID {
		t.Fatalf("add-day = %+v, want Tue once", plan)
	}

	args := []string{"--day", fmt.Sprint(plan.Days[1].ID), "--meal-type", fmt.Sprint(firstMealType(t, ziva)), "--placeholder", "Out", "--servings", "1"}
	unknown := testsupport.Run(t, ziva.LosingAnswers(t, 2), append([]string{"plans", "add-meal", "current"}, args...)...).Fails(t, 1, "outcome_unknown")
	if fmt.Sprint(unknown.Details["planId"]) != id {
		t.Errorf("problem = %+v, want plan %s named", unknown, id)
	}
	repeat := append(append([]string{"plans", "add-meal", id}, args...), "--request-key", fmt.Sprint(unknown.Details["requestKey"]))
	plan = shapeOf(t, testsupport.Run(t, ziva.BaseURL, repeat...))
	if meals := plan.Days[1].Meals; len(meals) != 1 || meals[0].ID != plan.AddedID {
		t.Errorf("the repeat = %+v, want the meal once with its ID", plan)
	}
	testsupport.Run(t, ziva.BaseURL, "plans", "remove-meal", id, "--meal", fmt.Sprint(plan.AddedID))
	testsupport.Run(t, ziva.BaseURL, repeat...).Fails(t, 1, "result_deleted")
}
