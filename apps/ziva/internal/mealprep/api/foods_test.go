package api_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/api"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/catalog"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

func serveFoods(t *testing.T) humatest.TestAPI {
	t.Helper()
	testAPI, _ := serveFoodsOver(t)
	return testAPI
}

// serveFoodsOver serves the food API over a new database, returned too.
func serveFoodsOver(t *testing.T) (humatest.TestAPI, *sql.DB) {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	compare, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	_, testAPI := humatest.New(t)
	api.RegisterFoods(testAPI, app.NewFoods(store.NewFoods(db), catalog.Open(""), nil, compare))
	return testAPI, db
}

var oatsDraft = map[string]any{
	"name":     "Płatki owsiane",
	"basis":    "g",
	"macros":   map[string]any{"calories": 372, "protein": 13.5, "carbs": 58.7, "fat": 7},
	"barcode":  "5900259000002",
	"portions": []map[string]any{{"name": "łyżka", "amount": 10}},
}

// atRevision is a food draft as a PUT submits it.
func atRevision(draft map[string]any, revision int) map[string]any {
	save := maps.Clone(draft)
	save["revision"] = revision
	return save
}

func TestAFoodIsCreatedReadUpdatedAndDeleted(t *testing.T) {
	foods := serveFoods(t)

	created := foods.Post("/foods", oatsDraft)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", created.Code, created.Body)
	}
	want := `{"id":1,"revision":1,"name":"Płatki owsiane","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7},"barcode":"05900259000002","portions":[{"name":"łyżka","amount":10}]}` + "\n"
	if got := created.Body.String(); got != want {
		t.Errorf("create body = %s, want %s", got, want)
	}
	if got := foods.Get("/foods/1").Body.String(); got != want {
		t.Errorf("read body = %s, want %s", got, want)
	}

	updated := foods.Put("/foods/1", map[string]any{
		"revision": 1, "name": "Mleko", "basis": "ml",
		"macros": map[string]any{"calories": 46, "protein": 3.4, "carbs": 4.8, "fat": 1.5},
	})
	wantUpdated := `{"id":1,"revision":2,"name":"Mleko","basis":"ml","macros":{"calories":46,"protein":3.4,"carbs":4.8,"fat":1.5},"portions":[]}` + "\n"
	if updated.Code != http.StatusOK || updated.Body.String() != wantUpdated {
		t.Errorf("update = %d %s, want %s", updated.Code, updated.Body, wantUpdated)
	}

	deleted := foods.Delete("/foods/1")
	if want := `{"deleted":true,"recipes":0}` + "\n"; deleted.Code != http.StatusOK || deleted.Body.String() != want {
		t.Errorf("delete = %d %s, want %s", deleted.Code, deleted.Body, want)
	}
	for _, response := range []*struct {
		name string
		code int
	}{
		{"read", foods.Get("/foods/1").Code},
		{"update", foods.Put("/foods/1", atRevision(oatsDraft, 2)).Code},
		{"delete", foods.Delete("/foods/1").Code},
		{"dry run", foods.Delete("/foods/1?dryRun=true").Code},
	} {
		if response.code != http.StatusNotFound {
			t.Errorf("%s after delete status = %d, want 404", response.name, response.code)
		}
	}
}

func TestASaveOfAnOldFoodIsRefusedAndChangesNothing(t *testing.T) {
	foods := serveFoods(t)
	foods.Post("/foods", oatsDraft)
	newer := maps.Clone(oatsDraft)
	newer["name"] = "Płatki górskie"
	if response := foods.Put("/foods/1", atRevision(newer, 1)); response.Code != http.StatusOK {
		t.Fatalf("first save = %d %s", response.Code, response.Body)
	}
	want := foods.Get("/foods/1").Body.String()

	if stale := foods.Put("/foods/1", atRevision(oatsDraft, 1)); stale.Code != http.StatusConflict {
		t.Errorf("a save from revision 1 = %d %s, want 409", stale.Code, stale.Body)
	}
	if unread := foods.Put("/foods/1", oatsDraft); unread.Code != http.StatusUnprocessableEntity {
		t.Errorf("a save without a revision = %d %s, want 422", unread.Code, unread.Body)
	}
	if got := foods.Get("/foods/1").Body.String(); got != want {
		t.Errorf("the food is now %s, want %s", got, want)
	}
}

func TestAFoodWithProblemsIsRefusedWithEachOne(t *testing.T) {
	response := serveFoods(t).Post("/foods", map[string]any{
		"name": " ", "basis": "g",
		"macros":   map[string]any{"calories": -1, "protein": 0, "carbs": 0, "fat": 0},
		"barcode":  "123",
		"portions": []map[string]any{{"name": "Łyżka", "amount": 10}, {"name": "łyżka", "amount": 0}},
	})

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", response.Code, response.Body)
	}
	got := map[string]string{}
	for _, e := range readProblem(t, response.Body.Bytes()).Errors {
		got[e.Location] = e.Message
	}
	want := map[string]string{
		"name":               "Enter a food name.",
		"macros.calories":    "Enter 0 or more.",
		"barcode":            "Enter a barcode of 8 to 14 digits.",
		"portions[1].name":   "There is already a portion named łyżka.",
		"portions[1].amount": "Enter an amount above 0.",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}

func TestASecondFoodWithTheSameBarcodeIsRefusedNamingTheFirst(t *testing.T) {
	foods := serveFoods(t)
	foods.Post("/foods", oatsDraft)
	other := map[string]any{
		"name": "Płatki górskie", "basis": "g",
		"macros":  map[string]any{"calories": 370, "protein": 13, "carbs": 60, "fat": 7},
		"barcode": "05900259000002",
	}

	response := foods.Post("/foods", other)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", response.Code, response.Body)
	}
	errors := readProblem(t, response.Body.Bytes()).Errors
	if len(errors) != 1 || errors[0].Location != "barcode" || errors[0].Message != "Płatki owsiane already has this barcode." {
		t.Errorf("errors = %+v", errors)
	}
}

func TestSearchingFoodsIgnoresCaseAndDiacriticsAndMatchesWordPrefixes(t *testing.T) {
	foods := serveFoods(t)
	for _, name := range []string{"Ser żółty", "Płatki owsiane", "Żurek"} {
		draft := map[string]any{"name": name, "basis": "g", "macros": map[string]any{"calories": 1, "protein": 0, "carbs": 0, "fat": 0}}
		if response := foods.Post("/foods", draft); response.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", name, response.Code, response.Body)
		}
	}
	tests := map[string]string{
		"/foods":              `["Płatki owsiane","Ser żółty","Żurek"]`,
		"/foods?q=ZOLTY":      `["Ser żółty"]`,
		"/foods?q=ows%20plat": `["Płatki owsiane"]`,
		"/foods?q=ryz":        `[]`,
	}
	for path, want := range tests {
		var found []struct {
			Name string `json:"name"`
		}
		response := foods.Get(path)
		if err := json.Unmarshal(response.Body.Bytes(), &found); err != nil {
			t.Fatalf("GET %s: %s", path, response.Body)
		}
		got := "["
		for i, f := range found {
			if i > 0 {
				got += ","
			}
			got += fmt.Sprintf("%q", f.Name)
		}
		got += "]"
		if got != want {
			t.Errorf("GET %s = %s, want %s", path, got, want)
		}
	}
}
