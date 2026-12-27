package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
)

// These tests change one day or meal of a plan in a real database. The database
// starts with the meal types Breakfast, Lunch and Dinner, among others.

type changedPlan struct {
	ID, Revision, AddedID int64
	Days                  []changedDay
	CookOrder             []int64
}

type changedDay struct {
	ID    int64
	Label string
	Meals []changedMeal
}

type changedMeal struct {
	ID, MealTypeID  int64
	RecipeID        *int64
	PlaceholderName string
	Servings        float64
}

type samplePlan struct {
	*keyedLibrary
	changedPlan
	breakfast, lunch, dinner int64
	soup, stew               int64
}

// serveSamplePlan stores a plan with Mon, which has soup for lunch and stew for
// dinner, and Tue, which has leftovers for lunch. Stew is cooked before soup.
func serveSamplePlan(t *testing.T) *samplePlan {
	t.Helper()
	library := serveKeyedLibrary(t)
	sample := &samplePlan{keyedLibrary: library}
	var types []struct {
		ID   int64
		Name string
	}
	if err := json.Unmarshal(library.Get("/meal-types").Body.Bytes(), &types); err != nil {
		t.Fatal(err)
	}
	for _, mealType := range types {
		switch mealType.Name {
		case "Breakfast":
			sample.breakfast = mealType.ID
		case "Lunch":
			sample.lunch = mealType.ID
		case "Dinner":
			sample.dinner = mealType.ID
		}
	}
	sample.soup = int64(library.send("", "/recipes", map[string]any{"name": "Soup"}, http.StatusCreated)["id"].(float64))
	sample.stew = int64(library.send("", "/recipes", map[string]any{"name": "Stew"}, http.StatusCreated)["id"].(float64))
	library.send("", "/plans", map[string]any{"name": "Sample week"}, http.StatusCreated)
	sample.changedPlan = sample.answer(library.Put("/plans/1", map[string]any{
		"revision": 1, "name": "Sample week", "cookOrder": []int64{sample.stew, sample.soup},
		"days": []map[string]any{
			{"label": "Mon", "meals": []map[string]any{meal(sample.lunch, sample.soup, 2), meal(sample.dinner, sample.stew, 1)}},
			{"label": "Tue", "meals": []map[string]any{placeholder(sample.lunch, "Leftovers")}},
		},
	}), http.StatusOK)
	return sample
}

func meal(mealType, recipe int64, servings float64) map[string]any {
	return map[string]any{"mealTypeId": mealType, "recipeId": recipe, "servings": servings}
}

func placeholder(mealType int64, name string) map[string]any {
	return map[string]any{"mealTypeId": mealType, "recipeId": nil, "placeholderName": name, "servings": 1}
}

func (s *samplePlan) answer(response *httptest.ResponseRecorder, status int) changedPlan {
	s.t.Helper()
	if response.Code != status {
		s.t.Fatalf("answered %d, want %d: %s", response.Code, status, response.Body)
	}
	var plan changedPlan
	if err := json.Unmarshal(response.Body.Bytes(), &plan); err != nil {
		s.t.Fatal(err)
	}
	return plan
}

func (s *samplePlan) stored() changedPlan {
	s.t.Helper()
	return s.answer(s.Get("/plans/1"), http.StatusOK)
}

func (s *samplePlan) day(index int) string { return fmt.Sprintf("/plans/1/days/%d", s.Days[index].ID) }

func (s *samplePlan) meal(day, index int) string {
	return fmt.Sprintf("/plans/1/meals/%d", s.Days[day].Meals[index].ID)
}

// became checks an answer: the next revision, these days, and the plan as it is
// stored. It ignores addedId, which only the answer to an add has.
func (s *samplePlan) became(got changedPlan, days []changedDay) {
	s.t.Helper()
	got.AddedID = 0
	if got.Revision != s.Revision+1 || !reflect.DeepEqual(got.Days, days) {
		s.t.Errorf("the plan became %+v, want revision %d with the days %+v", got, s.Revision+1, days)
	}
	if stored := s.stored(); !reflect.DeepEqual(stored, got) {
		s.t.Errorf("answered %+v, but the plan is %+v", got, stored)
	}
}

func labels(plan changedPlan) string {
	names := []string{}
	for _, day := range plan.Days {
		names = append(names, day.Label)
	}
	return strings.Join(names, " ")
}

func TestADayIsAddedWithItsMealsInMealTypeOrder(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Post("/plans/1/days", map[string]any{"label": "Wed", "meals": []map[string]any{
		meal(plan.dinner, plan.stew, 1), placeholder(plan.lunch, " Out "),
	}}), http.StatusCreated)

	added := got.Days[2]
	if got.AddedID != added.ID || added.ID == 0 || added.Label != "Wed" || len(added.Meals) != 2 ||
		added.Meals[0].PlaceholderName != "Out" || *added.Meals[1].RecipeID != plan.stew {
		t.Fatalf("the plan became %+v, want Wed last with lunch before dinner and its ID in addedId", got)
	}
	plan.became(got, append(plan.Days, added))
}

func TestADayIsAddedWhereAsked(t *testing.T) {
	for want, place := range map[string]map[string]any{
		"New Mon Tue": {"place": "top"},
		"Mon Tue New": {"place": "bottom"},
		"Mon New Tue": {"place": "after", "after": 1},
	} {
		plan := serveSamplePlan(t)
		place["label"] = "New"
		got := plan.answer(plan.Post("/plans/1/days", place), http.StatusCreated)
		if labels(got) != want || got.Days[strings.Count(want[:strings.Index(want, "New")], " ")].ID != got.AddedID {
			t.Errorf("%v made %+v, want %s", place, got, want)
		}
	}
}

func TestADayIsRenamedAndNothingElseChanges(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Patch(plan.day(0), map[string]any{"label": "Sat"}), http.StatusOK)
	plan.Days[0].Label = "Sat"
	plan.became(got, plan.Days)
}

func TestADayMoves(t *testing.T) {
	plan := serveSamplePlan(t)
	wed := plan.answer(plan.Post("/plans/1/days", map[string]any{"label": "Wed"}), http.StatusCreated)
	for _, step := range []struct {
		day   int
		place map[string]any
		want  string
	}{
		{0, map[string]any{"place": "bottom"}, "Tue Wed Mon"},
		{2, map[string]any{"place": "top"}, "Wed Tue Mon"},
		{0, map[string]any{"place": "after", "after": wed.Days[2].ID}, "Wed Mon Tue"},
		{2, map[string]any{"place": "after", "after": wed.Days[0].ID}, "Mon Wed Tue"},
	} {
		got := plan.answer(plan.Post(fmt.Sprintf("/plans/1/days/%d/move", wed.Days[step.day].ID), step.place), http.StatusOK)
		if labels(got) != step.want {
			t.Errorf("moving %s with %v made %s, want %s", wed.Days[step.day].Label, step.place, labels(got), step.want)
		}
		for _, day := range got.Days {
			if day.Label == "Mon" && !reflect.DeepEqual(day, plan.Days[0]) {
				t.Errorf("Mon became %+v, want %+v", day, plan.Days[0])
			}
		}
	}
}

func TestADayIsRemovedWithItsMealsAndItsRecipesLeaveTheCookOrder(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Delete(plan.day(0)), http.StatusOK)
	plan.became(got, plan.Days[1:])
	if len(got.CookOrder) != 0 {
		t.Errorf("the cook order is %v, want it empty", got.CookOrder)
	}
}

func TestAMealIsAddedInMealTypeOrder(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Post(plan.day(0)+"/meals", meal(plan.lunch, plan.stew, 0.5)), http.StatusCreated)

	mon := plan.Days[0].Meals
	added := changedMeal{ID: got.AddedID, MealTypeID: plan.lunch, RecipeID: &plan.stew, Servings: 0.5}
	if added.ID == 0 {
		t.Error("the answer lacks the meal's ID in addedId")
	}
	plan.Days[0].Meals = []changedMeal{mon[0], added, mon[1]}
	plan.became(got, plan.Days)
}

func TestAMealChangesOnlyInTheFieldsGiven(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*samplePlan) map[string]any
		want   func(*samplePlan, *changedMeal)
	}{
		"servings": {
			func(*samplePlan) map[string]any { return map[string]any{"servings": 3} },
			func(_ *samplePlan, meal *changedMeal) { meal.Servings = 3 },
		},
		"another recipe": {
			func(p *samplePlan) map[string]any { return map[string]any{"recipeId": p.stew} },
			func(p *samplePlan, meal *changedMeal) { meal.RecipeID = &p.stew },
		},
		"a placeholder in place of the recipe": {
			func(*samplePlan) map[string]any { return map[string]any{"placeholderName": "Out"} },
			func(_ *samplePlan, meal *changedMeal) { meal.RecipeID, meal.PlaceholderName = nil, "Out" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			plan := serveSamplePlan(t)
			got := plan.answer(plan.Patch(plan.meal(0, 0), test.change(plan)), http.StatusOK)
			test.want(plan, &plan.Days[0].Meals[0])
			plan.became(got, plan.Days)
		})
	}
}

func TestARecipeTakesAPlaceholdersPlace(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Patch(plan.meal(1, 0), map[string]any{"recipeId": plan.soup}), http.StatusOK)
	plan.Days[1].Meals[0].RecipeID, plan.Days[1].Meals[0].PlaceholderName = &plan.soup, ""
	plan.became(got, plan.Days)
}

func TestAMealMovesToAnotherMealTypeOrDay(t *testing.T) {
	plan := serveSamplePlan(t)
	mon, tue := plan.Days[0].Meals, plan.Days[1].Meals

	got := plan.answer(plan.Patch(plan.meal(0, 1), map[string]any{"mealTypeId": plan.breakfast}), http.StatusOK)
	stew := mon[1]
	stew.MealTypeID = plan.breakfast
	plan.Days[0].Meals = []changedMeal{stew, mon[0]}
	plan.became(got, plan.Days)

	plan.Revision = got.Revision
	got = plan.answer(plan.Patch(fmt.Sprintf("/plans/1/meals/%d", stew.ID), map[string]any{"dayId": plan.Days[1].ID}), http.StatusOK)
	plan.Days[0].Meals, plan.Days[1].Meals = mon[:1], []changedMeal{stew, tue[0]}
	plan.became(got, plan.Days)
}

func TestSwappingADishKeepsTheCookOrderOfTheRest(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Patch(plan.meal(0, 1), map[string]any{"placeholderName": "Out"}), http.StatusOK)
	if !reflect.DeepEqual(got.CookOrder, []int64{plan.soup}) {
		t.Errorf("the cook order is %v, want only the soup %d", got.CookOrder, plan.soup)
	}
}

func TestAMealIsRemoved(t *testing.T) {
	plan := serveSamplePlan(t)
	got := plan.answer(plan.Delete(plan.meal(0, 0)), http.StatusOK)
	plan.Days[0].Meals = plan.Days[0].Meals[1:]
	plan.became(got, plan.Days)
}

func TestAnIDThatIsNotInTheNamedPlanIsNotFound(t *testing.T) {
	plan := serveSamplePlan(t)
	plan.send("", "/plans", map[string]any{"name": "Other week"}, http.StatusCreated)
	other := plan.answer(plan.Post("/plans/2/days", map[string]any{"label": "Mon", "meals": []any{placeholder(plan.lunch, "Out")}}), http.StatusCreated)
	day, theirMeal := other.Days[0].ID, other.Days[0].Meals[0].ID
	before := plan.stored()

	for name, response := range map[string]*httptest.ResponseRecorder{
		"day to rename":    plan.Patch(fmt.Sprintf("/plans/1/days/%d", day), map[string]any{"label": "Tue"}),
		"day to move":      plan.Post(fmt.Sprintf("/plans/1/days/%d/move", day), map[string]any{"place": "top"}),
		"day to go after":  plan.Post(plan.day(0)+"/move", map[string]any{"place": "after", "after": day}),
		"day to add after": plan.Post("/plans/1/days", map[string]any{"label": "Wed", "place": "after", "after": day}),
		"day to remove":    plan.Delete(fmt.Sprintf("/plans/1/days/%d", day)),
		"day to add to":    plan.Post(fmt.Sprintf("/plans/1/days/%d/meals", day), placeholder(plan.lunch, "Out")),
		"meal to change":   plan.Patch(fmt.Sprintf("/plans/1/meals/%d", theirMeal), map[string]any{"servings": 2}),
		"day to move to":   plan.Patch(plan.meal(0, 0), map[string]any{"dayId": day}),
		"meal to remove":   plan.Delete(fmt.Sprintf("/plans/1/meals/%d", theirMeal)),
		"plan":             plan.Delete(fmt.Sprintf("/plans/9/meals/%d", theirMeal)),
	} {
		id, noun := day, "day"
		if strings.HasPrefix(name, "meal") {
			id, noun = theirMeal, "meal"
		}
		want := fmt.Sprintf("this plan has no %s %d", noun, id)
		if name == "plan" {
			want = "this plan doesn't exist"
		}
		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), want) {
			t.Errorf("%s: answered %d %s, want 404 saying %q", name, response.Code, response.Body, want)
		}
	}
	if after := plan.stored(); !reflect.DeepEqual(after, before) {
		t.Errorf("the plan became %+v, want %+v", after, before)
	}
}

func TestARefusedChangeOfADayOrMealNamesTheFieldsAndChangesNothing(t *testing.T) {
	plan := serveSamplePlan(t)
	for _, test := range []struct {
		name     string
		response *httptest.ResponseRecorder
		at       []string
	}{
		{"a new day's meal", plan.Post("/plans/1/days", map[string]any{"label": "Wed", "meals": []any{placeholder(plan.lunch, "Out"), meal(99, 98, 0)}}),
			[]string{"meals[1].mealTypeId", "meals[1].recipeId", "meals[1].servings"}},
		{"a new meal", plan.Post(plan.day(0)+"/meals", placeholder(plan.lunch, " ")), []string{"placeholderName"}},
		{"a meal with both", plan.Patch(plan.meal(0, 0), map[string]any{"recipeId": plan.stew, "placeholderName": "Out"}), []string{"placeholderName"}},
		{"a meal's fields", plan.Patch(plan.meal(0, 0), map[string]any{"mealTypeId": 99, "servings": -1}), []string{"mealTypeId", "servings"}},
		{"no day to go after", plan.Post(plan.day(0)+"/move", map[string]any{"place": "after"}), []string{"after"}},
		{"after without its place", plan.Post("/plans/1/days", map[string]any{"label": "Wed", "after": plan.Days[0].ID}), []string{"after"}},
		{"after itself", plan.Post(plan.day(0)+"/move", map[string]any{"place": "after", "after": plan.Days[0].ID}), []string{"after"}},
	} {
		var problem struct{ Errors []struct{ Location string } }
		_ = json.Unmarshal(test.response.Body.Bytes(), &problem)
		at := map[string]bool{}
		for _, found := range problem.Errors {
			at[found.Location] = true
		}
		for _, location := range test.at {
			if !at[location] {
				t.Errorf("%s: %s doesn't name %s", test.name, test.response.Body, location)
			}
		}
		if test.response.Code != http.StatusUnprocessableEntity || len(at) != len(test.at) {
			t.Errorf("%s: answered %d %s, want 422 at %v", test.name, test.response.Code, test.response.Body, test.at)
		}
	}
	if stored := plan.stored(); !reflect.DeepEqual(stored, plan.changedPlan) {
		t.Errorf("the plan became %+v, want %+v", stored, plan.changedPlan)
	}
}

func TestAWholeSaveOfThePlanBeforeASmallChangeIsRefused(t *testing.T) {
	plan := serveSamplePlan(t)
	var document map[string]any
	if err := json.Unmarshal(plan.Get("/plans/1").Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	plan.answer(plan.Patch(plan.meal(0, 0), map[string]any{"servings": 3}), http.StatusOK)
	if response := plan.Put("/plans/1", document); response.Code != http.StatusConflict {
		t.Errorf("answered %d, want 409", response.Code)
	}
}

// The answer to an add has more than a document read, and can still be sent back.
func TestTheAnswerToAnAddCanBeSavedAsAWhole(t *testing.T) {
	plan := serveSamplePlan(t)
	document := plan.send("", "/plans/1/days", map[string]any{"label": "Wed"}, http.StatusCreated)
	document["name"] = "Other week"
	if got := plan.answer(plan.Put("/plans/1", document), http.StatusOK); got.AddedID != 0 || labels(got) != "Mon Tue Wed" {
		t.Errorf("the save answered %+v", got)
	}
}

// Every change reads the plan and saves it whole, so two at once must not work
// from the same reading.
func TestSmallChangesAtOnceAllCount(t *testing.T) {
	plan := serveSamplePlan(t)
	const each = 4
	statuses := make(chan string, 4*each)
	var running sync.WaitGroup
	at := func(change func() *httptest.ResponseRecorder, allowed ...int) {
		running.Go(func() {
			response := change()
			for _, status := range allowed {
				if response.Code == status {
					statuses <- ""
					return
				}
			}
			statuses <- fmt.Sprintf("%d %s", response.Code, response.Body)
		})
	}
	for n := range each {
		at(func() *httptest.ResponseRecorder {
			return plan.Post(plan.day(0)+"/meals", "Request-Key: "+fmt.Sprint("meal ", n), placeholder(plan.lunch, fmt.Sprint("Meal ", n)))
		}, http.StatusCreated)
		at(func() *httptest.ResponseRecorder {
			return plan.Post("/plans/1/days", map[string]any{"label": fmt.Sprint("Day ", n)})
		}, http.StatusCreated)
		at(func() *httptest.ResponseRecorder {
			return plan.Post(plan.day(1)+"/move", map[string]any{"place": "top"})
		}, http.StatusOK)
		// A whole save may find its revision old, and must then change nothing.
		at(func() *httptest.ResponseRecorder {
			var document map[string]any
			_ = json.Unmarshal(plan.Get("/plans/1").Body.Bytes(), &document)
			return plan.Put("/plans/1", document)
		}, http.StatusOK, http.StatusConflict)
	}
	running.Wait()
	close(statuses)
	for refused := range statuses {
		if refused != "" {
			t.Errorf("a change was refused: %s", refused)
		}
	}
	got := plan.stored()
	if len(got.Days) != 2+each || got.Revision < plan.Revision+3*each {
		t.Fatalf("the plan has %d days at revision %d, want %d and %d or later", len(got.Days), got.Revision, 2+each, plan.Revision+3*each)
	}
	for _, day := range got.Days {
		if day.ID == plan.Days[0].ID && len(day.Meals) != 2+each {
			t.Errorf("Mon has %d meals, want %d", len(day.Meals), 2+each)
		}
	}
}

func TestARepeatedAddOfADayOrMealAddsItOnce(t *testing.T) {
	for name, test := range map[string]struct {
		path  func(*samplePlan) string
		body  func(*samplePlan) map[string]any
		added func(int64) string
	}{
		"day": {
			func(*samplePlan) string { return "/plans/1/days" },
			func(p *samplePlan) map[string]any {
				return map[string]any{"label": "Wed", "meals": []any{meal(p.lunch, p.soup, 1)}}
			},
			func(id int64) string { return fmt.Sprintf("/plans/1/days/%d", id) },
		},
		"meal": {
			func(p *samplePlan) string { return p.day(0) + "/meals" },
			func(p *samplePlan) map[string]any { return meal(p.lunch, p.soup, 1) },
			func(id int64) string { return fmt.Sprintf("/plans/1/meals/%d", id) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			plan := serveSamplePlan(t)
			path, body := test.path(plan), test.body(plan)
			first := plan.answer(plan.Post(path, "Request-Key: a", body), http.StatusCreated)
			later := plan.answer(plan.Patch(plan.day(1), map[string]any{"label": "Sun"}), http.StatusOK)

			repeated := plan.answer(plan.Post(path, "Request-Key: a", body), http.StatusCreated)
			if repeated.AddedID != first.AddedID || repeated.Revision != later.Revision || !reflect.DeepEqual(repeated.Days, later.Days) {
				t.Errorf("the repeat returned %+v, want the plan as it is now, %+v, and the added ID %d", repeated, later, first.AddedID)
			}

			other := test.body(plan)
			other["label"], other["servings"] = "Thu", 2
			if name == "day" {
				delete(other, "servings")
			} else {
				delete(other, "label")
			}
			if problem := plan.send("a", path, other, http.StatusConflict); problem["type"] != requestkeyapi.ReusedType {
				t.Errorf("other content answered %v, want the type %s", problem, requestkeyapi.ReusedType)
			}

			removed := plan.answer(plan.Delete(test.added(first.AddedID)), http.StatusOK)
			if problem := plan.send("a", path, body, http.StatusGone); problem["type"] != requestkeyapi.ResultDeletedType {
				t.Errorf("after the removal it answered %v, want the type %s", problem, requestkeyapi.ResultDeletedType)
			}
			if stored := plan.stored(); !reflect.DeepEqual(stored, removed) {
				t.Errorf("the refusals changed the plan to %+v, want %+v", stored, removed)
			}

			plan.Delete("/plans/1")
			plan.send("a", path, body, http.StatusGone)
		})
	}
}

func TestARefusedAddLeavesNoKeyBehind(t *testing.T) {
	plan := serveSamplePlan(t)
	path := plan.day(0) + "/meals"
	plan.send("a", path, meal(plan.lunch, plan.soup, 0), http.StatusUnprocessableEntity)
	plan.send("a", path, meal(plan.lunch, plan.soup, 1), http.StatusCreated)
}
