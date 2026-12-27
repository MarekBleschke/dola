package command_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// boughtItem is a grocery item without the ids and times that differ per list.
type boughtItem struct {
	Name    string  `json:"name"`
	Amount  float64 `json:"amount"`
	Unit    string  `json:"unit"`
	Checked bool    `json:"checked"`
	Shares  []struct {
		RecipeName string  `json:"recipeName"`
		PlanName   string  `json:"planName"`
		Amount     float64 `json:"amount"`
	} `json:"shares"`
}

func (w *wired) bought(list groceryList) []boughtItem {
	w.t.Helper()
	var out struct {
		Items []boughtItem `json:"items"`
	}
	w.json(http.MethodGet, fmt.Sprintf("/grocery-lists/%d", list.ID), nil, &out)
	return out.Items
}

// lines writes items as "[x] amount unit name <recipe/plan amount>".
func lines(items []boughtItem) string {
	out := []string{}
	for _, item := range items {
		line := fmt.Sprintf("%v%s %s", item.Amount, item.Unit, item.Name)
		if item.Checked {
			line = "[x] " + line
		}
		for _, share := range item.Shares {
			line += fmt.Sprintf(" <%s/%s %v>", share.RecipeName, share.PlanName, share.Amount)
		}
		out = append(out, line)
	}
	return strings.Join(out, "; ")
}

// dal saves a recipe for 4 servings.
func (w *wired) dal() (id int64) {
	w.t.Helper()
	var recipe struct {
		ID int64 `json:"id"`
	}
	w.json(http.MethodPost, "/recipes", map[string]any{
		"name": "Dal", "servings": 4,
		"ingredients": []map[string]any{
			{"name": "Red lentils", "amount": 0.4, "unit": "kg"},
			{"name": "Milk", "amount": 1},
		},
	}, &recipe)
	return recipe.ID
}

// sampleWeek saves a plan with the recipe on two days, 3 servings in all.
func (w *wired) sampleWeek(recipeID int64) (id int64) {
	w.t.Helper()
	var mealTypes []struct {
		ID int64 `json:"id"`
	}
	w.json(http.MethodGet, "/meal-types", nil, &mealTypes)
	var plan struct {
		ID       int64 `json:"id"`
		Revision int64 `json:"revision"`
	}
	w.json(http.MethodPost, "/plans", map[string]any{"name": "Sample week"}, &plan)
	day := func(label string, servings float64) map[string]any {
		return map[string]any{"label": label, "meals": []map[string]any{{"mealTypeId": mealTypes[0].ID, "recipeId": recipeID, "servings": servings}}}
	}
	w.json(http.MethodPut, fmt.Sprintf("/plans/%d", plan.ID), map[string]any{
		"name": "Sample week", "revision": plan.Revision, "cookOrder": []any{},
		"days": []map[string]any{day("Monday", 2), day("Tuesday", 1)},
	}, nil)
	return plan.ID
}

func (w *wired) emptyList() (list groceryList) {
	w.t.Helper()
	w.json(http.MethodPost, "/grocery-lists", map[string]any{"name": "Shop"}, &list)
	return list
}

func TestAddingAPlanBringsInWhatAListMadeFromItHas(t *testing.T) {
	w := newWired(t)
	planID := w.sampleWeek(w.dal())
	var made groceryList
	w.json(http.MethodPost, "/grocery-lists", map[string]any{"planId": planID}, &made)
	list := w.emptyList()
	var answer groceryList
	w.json(http.MethodPost, fmt.Sprintf("/grocery-lists/%d/plans", list.ID), map[string]any{"planId": planID, "key": "add"}, &answer)

	const want = "0.75 milk <Dal/Sample week 0.75>; 300g red lentils <Dal/Sample week 300>"
	if got := w.bought(list); lines(got) != want || !reflect.DeepEqual(got, w.bought(made)) {
		t.Errorf("added %s\nmade  %s\nwant  %s", lines(got), lines(w.bought(made)), want)
	}
	if len(answer.Items) != 2 {
		t.Errorf("answer = %+v, want the list with its new items", answer)
	}
}

func TestAddingARecipeScalesItToTheServings(t *testing.T) {
	w := newWired(t)
	list := w.emptyList()
	add := map[string]any{"recipeId": w.dal(), "servings": 2.5, "key": "first"}
	path := fmt.Sprintf("/grocery-lists/%d/recipes", list.ID)
	w.json(http.MethodPost, path, add, nil)
	if got, want := lines(w.bought(list)), "0.625 milk <Dal/ 0.625>; 250g red lentils <Dal/ 250>"; got != want {
		t.Errorf("items = %s, want %s", got, want)
	}

	// Added again on purpose, it is needed twice.
	add["key"] = "second"
	w.json(http.MethodPost, path, add, nil)
	if got, want := lines(w.bought(list)), "1.25 milk <Dal/ 0.625> <Dal/ 0.625>; 500g red lentils <Dal/ 250> <Dal/ 250>"; got != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}

func TestAnAddMergesWithTheListAndUnchecksWhatIsNeededAgain(t *testing.T) {
	w := newWired(t)
	recipeID := w.dal()
	planID := w.sampleWeek(recipeID)
	for path, add := range map[string]map[string]any{
		"plans":   {"planId": planID, "key": "add"},
		"recipes": {"recipeId": recipeID, "servings": 3, "key": "add"},
	} {
		list := w.emptyList()
		w.json(http.MethodPost, fmt.Sprintf("/grocery-lists/%d/items", list.ID), map[string]any{"text": "bread\n2 milk"}, &list)
		w.check(list, "milk", true, "")
		w.check(list, "bread", true, "")
		w.json(http.MethodPost, fmt.Sprintf("/grocery-lists/%d/%s", list.ID, path), add, nil)

		read := w.read(list)
		if !read.find(t, "bread").Checked || read.find(t, "milk").Checked || read.find(t, "milk").ID != list.find(t, "milk").ID {
			t.Errorf("%s: items = %+v, want the same milk to buy again and bread still checked", path, read.Items)
		}
		if items := w.bought(list); len(items) != 3 || items[1].Amount != 2.75 || items[2].Name != "red lentils" {
			t.Errorf("%s: items = %s, want 2.75 milk and the lentils at the bottom", path, lines(items))
		}
	}
}

// A device's add sets its items' checks again when it is repeated. An add by ID
// has none to set.
func TestRepeatingAnAddWithItsKeyChangesNothing(t *testing.T) {
	w := newWired(t)
	recipeID := w.dal()
	planID := w.sampleWeek(recipeID)
	list := w.emptyList()
	for path, add := range map[string]map[string]any{
		"plans":   {"planId": planID, "key": "plan-add"},
		"recipes": {"recipeId": recipeID, "servings": 4, "key": "recipe-add"},
	} {
		path = fmt.Sprintf("/grocery-lists/%d/%s", list.ID, path)
		w.json(http.MethodPost, path, add, nil)
		w.check(w.read(list), "milk", true, "")
		before := w.send(http.MethodGet, fmt.Sprintf("/grocery-lists/%d", list.ID), nil).Body.String()
		repeated := w.send(http.MethodPost, path, add)
		after := w.send(http.MethodGet, fmt.Sprintf("/grocery-lists/%d", list.ID), nil).Body.String()
		if repeated.Code != http.StatusOK || after != before {
			t.Errorf("%s repeated = %d, list %s, want it as before: %s", path, repeated.Code, after, before)
		}
	}

	// It holds copies, so a repeat still succeeds when its source is gone.
	w.json(http.MethodDelete, fmt.Sprintf("/plans/%d", planID), nil, nil)
	w.json(http.MethodDelete, fmt.Sprintf("/recipes/%d", recipeID), nil, nil)
	before := lines(w.bought(list))
	w.json(http.MethodPost, fmt.Sprintf("/grocery-lists/%d/plans", list.ID), map[string]any{"planId": planID, "key": "plan-add"}, nil)
	w.json(http.MethodPost, fmt.Sprintf("/grocery-lists/%d/recipes", list.ID), map[string]any{"recipeId": recipeID, "servings": 4, "key": "recipe-add"}, nil)
	if after := lines(w.bought(list)); after != before {
		t.Errorf("items = %s, want %s", after, before)
	}
}

func TestAnAddThatIsRefusedChangesNothingAndLeavesNoKey(t *testing.T) {
	w := newWired(t)
	recipeID := w.dal()
	list := w.emptyList()
	recipes, plans := fmt.Sprintf("/grocery-lists/%d/recipes", list.ID), fmt.Sprintf("/grocery-lists/%d/plans", list.ID)
	for _, test := range []struct {
		path    string
		body    map[string]any
		status  int
		message string
	}{
		{recipes, map[string]any{"recipeId": recipeID, "servings": 0, "key": "k"}, 422, "servings"},
		{recipes, map[string]any{"recipeId": recipeID, "servings": -1, "key": "k"}, 422, "servings"},
		{recipes, map[string]any{"recipeId": recipeID, "servings": 1.7e308, "key": "k"}, 422, "servings"},
		{recipes, map[string]any{"recipeId": recipeID, "key": "k"}, 422, "servings"},
		{recipes, map[string]any{"recipeId": 999, "servings": 1, "key": "k"}, 404, "recipe"},
		{plans, map[string]any{"planId": 999, "key": "k"}, 404, "plan"},
		{"/grocery-lists/999/recipes", map[string]any{"recipeId": recipeID, "servings": 1, "key": "k"}, 404, "list"},
		{"/grocery-lists/999/plans", map[string]any{"planId": 999, "key": "k"}, 404, "list"},
	} {
		answer := w.send(http.MethodPost, test.path, test.body)
		if answer.Code != test.status || !strings.Contains(answer.Body.String(), test.message) {
			t.Errorf("%s %v = %d %s, want %d naming the %s", test.path, test.body, answer.Code, answer.Body, test.status, test.message)
		}
	}
	var read struct {
		Items, AppliedKeys []json.RawMessage
	}
	w.json(http.MethodGet, fmt.Sprintf("/grocery-lists/%d", list.ID), nil, &read)
	if len(read.Items) != 0 || len(read.AppliedKeys) != 0 {
		t.Errorf("list = %+v, want it empty without keys", read)
	}
}
