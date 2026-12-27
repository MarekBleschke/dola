package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeyapi"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeystore"
)

// keyedLibrary is meal prep's API over a database, with a clock to move.
type keyedLibrary struct {
	humatest.TestAPI
	t   *testing.T
	now time.Time
}

func serveKeyedLibrary(t *testing.T) *keyedLibrary {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, testAPI := humatest.New(t)
	library := &keyedLibrary{TestAPI: testAPI, t: t, now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	keys := requestkeys.New(requestkeystore.New(db), func() time.Time { return library.now })
	mealTypes := store.NewMealTypes(db)
	foods := app.NewFoods(store.NewFoods(db), catalog.Open(""), keys, strings.Compare)
	api.Register(testAPI,
		app.NewMealTypes(mealTypes),
		app.NewRecipes(store.NewRecipes(db), foods, store.NewIngredientLinks(db), store.NewTransactions(db), keys, strings.Compare),
		app.NewPlans(store.NewPlans(db), mealTypes, store.NewTransactions(db), keys, strings.Compare, time.Now))
	api.RegisterFoods(testAPI, foods)
	api.RegisterVariantGroups(testAPI, app.NewVariantGroups(store.NewVariantGroups(db), strings.Compare))
	return library
}

// send posts body under key and requires the status. It returns the answer.
func (l *keyedLibrary) send(key, path string, body any, status int) map[string]any {
	l.t.Helper()
	response := l.Post(path, "Request-Key: "+key, body)
	if response.Code != status {
		l.t.Fatalf("POST %s answered %d, want %d: %s", path, response.Code, status, response.Body)
	}
	var answer map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		l.t.Fatal(err)
	}
	return answer
}

func (l *keyedLibrary) count(path string) int {
	l.t.Helper()
	var rows []any
	if err := json.Unmarshal(l.Get(path).Body.Bytes(), &rows); err != nil {
		l.t.Fatal(err)
	}
	return len(rows)
}

func TestARepeatedCreateReturnsTheRecipeAsItIsNow(t *testing.T) {
	library := serveKeyedLibrary(t)
	// Repeating it must not create the new food again either.
	draft := map[string]any{"name": "Dal", "ingredients": []map[string]any{{"amount": 200, "unit": "g", "name": "Red lentils", "newFood": map[string]any{
		"name": "Red lentils", "basis": "g", "macros": map[string]any{"calories": 350, "protein": 24, "carbs": 60, "fat": 1},
	}}}}
	first := library.send("a", "/recipes", draft, http.StatusCreated)
	path := fmt.Sprintf("/recipes/%v", first["id"])
	if response := library.Put(path, map[string]any{"name": "Red dal", "revision": 1}); response.Code != http.StatusOK {
		t.Fatalf("editing: %s", response.Body)
	}

	repeated := library.send("a", "/recipes", draft, http.StatusCreated)

	if repeated["id"] != first["id"] || repeated["name"] != "Red dal" || repeated["revision"] != float64(2) {
		t.Errorf("the repeat returned %v, want recipe %v as it is now", repeated, first["id"])
	}
	if recipes, foods := library.count("/recipes"), library.count("/foods"); recipes != 1 || foods != 1 {
		t.Errorf("the library has %d recipes and %d foods, want 1 and 1", recipes, foods)
	}
}

func TestARepeatedDuplicateReturnsTheCopyEvenWithoutItsOriginal(t *testing.T) {
	library := serveKeyedLibrary(t)
	group := library.send("", "/variant-groups", map[string]any{"name": "Dals"}, http.StatusCreated)
	original := library.send("", "/recipes", map[string]any{"name": "Dal", "variantGroupId": group["id"]}, http.StatusCreated)
	path := fmt.Sprintf("/recipes/%v", original["id"])
	name := map[string]any{"name": "Dal, more protein"}
	copied := library.send("a", path+"/duplicate-as-variant", name, http.StatusCreated)
	library.Delete(path)

	repeated := library.send("a", path+"/duplicate-as-variant", name, http.StatusCreated)

	if repeated["id"] != copied["id"] || library.count("/recipes") != 1 {
		t.Errorf("the repeat returned recipe %v of %d, want only the copy %v", repeated["id"], library.count("/recipes"), copied["id"])
	}
}

func TestARepeatAfterTheRecipeWasDeletedSaysSoAndCreatesNothing(t *testing.T) {
	library := serveKeyedLibrary(t)
	dal := map[string]any{"name": "Dal"}
	first := library.send("a", "/recipes", dal, http.StatusCreated)
	library.Delete(fmt.Sprintf("/recipes/%v", first["id"]))
	// A new recipe must not be taken for the deleted one.
	if next := library.send("b", "/recipes", map[string]any{"name": "Soup"}, http.StatusCreated); next["id"] == first["id"] {
		t.Errorf("the next recipe got the deleted recipe's ID %v", next["id"])
	}

	problem := library.send("a", "/recipes", dal, http.StatusGone)

	if problem["type"] != requestkeyapi.ResultDeletedType || library.count("/recipes") != 1 {
		t.Errorf("answered %v with %d recipes, want the type %s and only the soup", problem, library.count("/recipes"), requestkeyapi.ResultDeletedType)
	}
}

func TestAKeyIsRefusedForAnotherChange(t *testing.T) {
	library := serveKeyedLibrary(t)
	group := library.send("", "/variant-groups", map[string]any{"name": "Dals"}, http.StatusCreated)
	first := library.send("a", "/recipes", map[string]any{"name": "Dal", "variantGroupId": group["id"]}, http.StatusCreated)
	copyPath := fmt.Sprintf("/recipes/%v/duplicate-as-variant", first["id"])
	second := library.send("b", copyPath, map[string]any{"name": "Dal 2"}, http.StatusCreated)

	for name, change := range map[string]struct {
		key, path string
		body      any
	}{
		"other content":     {"a", "/recipes", map[string]any{"name": "Soup"}},
		"another operation": {"a", copyPath, map[string]any{"name": "Dal"}},
		"another original":  {"b", fmt.Sprintf("/recipes/%v/duplicate-as-variant", second["id"]), map[string]any{"name": "Dal 2"}},
	} {
		if problem := library.send(change.key, change.path, change.body, http.StatusConflict); problem["type"] != requestkeyapi.ReusedType {
			t.Errorf("%s: answered %v, want the type %s", name, problem, requestkeyapi.ReusedType)
		}
	}
	if got := library.count("/recipes"); got != 2 {
		t.Errorf("the library has %d recipes, want 2", got)
	}
}

func TestARefusedCreateLeavesNoKeyBehind(t *testing.T) {
	library := serveKeyedLibrary(t)
	library.send("a", "/recipes", map[string]any{"name": ""}, http.StatusUnprocessableEntity)

	// Under a key that was kept, other content would be refused.
	library.send("a", "/recipes", map[string]any{"name": "Dal"}, http.StatusCreated)
}

func TestAKeyIsForgottenAfter30Days(t *testing.T) {
	library := serveKeyedLibrary(t)
	dal := map[string]any{"name": "Dal"}
	first := library.send("a", "/recipes", dal, http.StatusCreated)

	library.now = library.now.Add(30 * 24 * time.Hour)
	if repeated := library.send("a", "/recipes", dal, http.StatusCreated); repeated["id"] != first["id"] {
		t.Errorf("after 30 days the key made recipe %v, want %v again", repeated["id"], first["id"])
	}
	library.now = library.now.Add(time.Second)
	if later := library.send("a", "/recipes", dal, http.StatusCreated); later["id"] == first["id"] {
		t.Error("the key still counts after more than 30 days")
	}
}

func TestWithoutAKeyEveryCreateMakesARecipe(t *testing.T) {
	library := serveKeyedLibrary(t)
	for range 2 {
		library.send("", "/recipes", map[string]any{"name": "Dal"}, http.StatusCreated)
	}
	if got := library.count("/recipes"); got != 2 {
		t.Errorf("the library has %d recipes, want 2", got)
	}
}

func TestARepeatedCreateReturnsTheFoodAsItIsNow(t *testing.T) {
	library := serveKeyedLibrary(t)
	first := library.send("a", "/foods", oatsDraft, http.StatusCreated)
	path := fmt.Sprintf("/foods/%v", first["id"])
	renamed := atRevision(oatsDraft, 1)
	renamed["name"] = "Płatki górskie"
	if response := library.Put(path, renamed); response.Code != http.StatusOK {
		t.Fatalf("editing: %s", response.Body)
	}

	// Its own barcode, taken by the food it made, doesn't refuse the repeat.
	repeated := library.send("a", "/foods", oatsDraft, http.StatusCreated)
	if repeated["id"] != first["id"] || repeated["name"] != "Płatki górskie" || repeated["revision"] != float64(2) {
		t.Errorf("the repeat returned %v, want food %v as it is now", repeated, first["id"])
	}

	delete(renamed, "revision")
	if problem := library.send("a", "/foods", renamed, http.StatusConflict); problem["type"] != requestkeyapi.ReusedType {
		t.Errorf("other content answered %v, want the type %s", problem, requestkeyapi.ReusedType)
	}
	library.Delete(path)
	if problem := library.send("a", "/foods", oatsDraft, http.StatusGone); problem["type"] != requestkeyapi.ResultDeletedType {
		t.Errorf("after the deletion it answered %v, want the type %s", problem, requestkeyapi.ResultDeletedType)
	}
	if got := library.count("/foods"); got != 0 {
		t.Errorf("the library has %d foods, want none", got)
	}
}

func TestARepeatedPlanCreateMakesOnePlan(t *testing.T) {
	library := serveKeyedLibrary(t)
	body := map[string]any{"name": "Sample week"}
	first := library.send("a", "/plans", body, http.StatusCreated)

	repeated := library.send("a", "/plans", body, http.StatusCreated)

	if repeated["id"] != first["id"] || library.count("/plans") != 1 {
		t.Errorf("the repeat returned %v and left %d plans, want plan %v alone", repeated, library.count("/plans"), first["id"])
	}
	library.send("a", "/plans", map[string]any{"name": "Other week"}, http.StatusConflict)
	if response := library.Delete(fmt.Sprintf("/plans/%v", first["id"])); response.Code != http.StatusNoContent {
		t.Fatalf("deleting: %s", response.Body)
	}
	library.send("a", "/plans", body, http.StatusGone)
	if got := library.count("/plans"); got != 0 {
		t.Errorf("%d plans after the refusals, want none", got)
	}
}

func TestARepeatedPlanDuplicateMakesOneCopy(t *testing.T) {
	library := serveKeyedLibrary(t)
	source := library.send("", "/plans", map[string]any{"name": "Sample week"}, http.StatusCreated)
	other := library.send("", "/plans", map[string]any{"name": "Other week"}, http.StatusCreated)
	path := fmt.Sprintf("/plans/%v/duplicate", source["id"])
	first := library.send("a", path, map[string]any{}, http.StatusCreated)

	repeated := library.send("a", path, map[string]any{}, http.StatusCreated)

	if repeated["id"] != first["id"] || library.count("/plans") != 3 {
		t.Errorf("the repeat returned %v and left %d plans, want copy %v", repeated, library.count("/plans"), first["id"])
	}
	library.send("a", path, map[string]any{"name": "Spare week"}, http.StatusConflict)
	library.send("a", fmt.Sprintf("/plans/%v/duplicate", other["id"]), map[string]any{}, http.StatusConflict)
	library.send("a", "/plans", map[string]any{"name": "Sample week"}, http.StatusConflict)
}
