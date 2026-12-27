package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func TestFoodsSearchKeepsSourceIdentifiersAndCatalogAvailability(t *testing.T) {
	catalog := testsupport.CatalogFixture(t)
	ziva := testsupport.StartZivaWithCatalog(t, catalog)

	created := ziva.Request(t, http.MethodPost, "/foods", map[string]any{
		"name":   "Ser żółty domowy",
		"basis":  "g",
		"macros": map[string]any{"calories": 300, "protein": 20, "carbs": 2, "fat": 24},
	})
	var owned struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created, &owned); err != nil || owned.ID == 0 {
		t.Fatalf("decoding created food %s: %v", created, err)
	}

	output := testsupport.Run(t, ziva.BaseURL, "foods", "search", "--query", "ser zol").Stdout
	var got struct {
		CatalogInstalled bool `json:"catalogInstalled"`
		Results          []struct {
			Source string `json:"source"`
			Food   *struct {
				ID int64 `json:"id"`
			} `json:"food"`
			Product *struct {
				Key string `json:"key"`
			} `json:"product"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("decoding food search %q: %v", output, err)
	}
	if !got.CatalogInstalled {
		t.Errorf("catalogInstalled = false, want true: %s", output)
	}
	var foundOwned, foundCatalog bool
	for _, result := range got.Results {
		switch result.Source {
		case "food":
			if result.Food != nil && result.Food.ID == owned.ID {
				foundOwned = true
			}
		case "catalog":
			if result.Product != nil && result.Product.Key != "" {
				foundCatalog = true
			}
		}
	}
	if !foundOwned {
		t.Errorf("food search did not return owned food id %d with source food: %s", owned.ID, output)
	}
	if !foundCatalog {
		t.Errorf("food search did not return a Catalog product key with source catalog: %s", output)
	}

	for _, query := range []string{"ser zol", "", "  "} {
		t.Run(strconv.Quote(query), func(t *testing.T) {
			output := testsupport.Run(t, ziva.BaseURL, "foods", "search", "--query", query).Stdout
			apiResponse := ziva.Request(t, http.MethodGet, "/food-search?q="+url.QueryEscape(query), nil)
			var apiJSON, cliJSON any
			if err := json.Unmarshal(apiResponse, &apiJSON); err != nil {
				t.Fatalf("decoding API search response %s: %v", apiResponse, err)
			}
			if err := json.Unmarshal([]byte(output), &cliJSON); err != nil {
				t.Fatalf("decoding CLI search response %q: %v", output, err)
			}
			if !reflect.DeepEqual(cliJSON, apiJSON) {
				t.Errorf("CLI search result = %s, want the API result %s", output, apiResponse)
			}
		})
	}

	emptyOutput := testsupport.Run(t, ziva.BaseURL, "foods", "search", "--query", "quxxxyyyzzz").Stdout
	var empty struct {
		CatalogInstalled bool            `json:"catalogInstalled"`
		Results          json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal([]byte(emptyOutput), &empty); err != nil {
		t.Fatalf("decoding empty food search %q: %v", emptyOutput, err)
	}
	if !empty.CatalogInstalled || string(empty.Results) != "[]" {
		t.Errorf("empty search = %s, want installed Catalog and no results", emptyOutput)
	}
}

// createOats makes a made-up food through Ziva's API.
func createOats(t *testing.T, ziva *testsupport.Ziva) (id string, food map[string]any) {
	t.Helper()
	food = decodeObject(t, ziva.Request(t, http.MethodPost, "/foods", json.RawMessage(`{
		"name":"Oats","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7},
		"barcode":"05900259000002","portions":[{"name":"cup","amount":90}]
	}`)))
	return fmt.Sprint(food["id"]), food
}

func TestFoodsListFindsOnlyTheOwnersFoods(t *testing.T) {
	ziva := testsupport.StartZivaWithCatalog(t, testsupport.CatalogFixture(t))
	id, _ := createOats(t, ziva)
	// A short row: the barcode, portions and revision are left to `foods get`.
	row := decodeObject(t, []byte(`{"id":`+id+`,"name":"Oats","basis":"g","macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7}}`))
	for _, test := range []struct {
		args []string
		want []any
	}{
		{nil, []any{row}},
		{[]string{"--query", "oat"}, []any{row}},
		{[]string{"--query", "gouda"}, []any{}},
	} {
		var rows []any
		testsupport.Run(t, ziva.BaseURL, append([]string{"foods", "list"}, test.args...)...).Decode(t, &rows)
		if !reflect.DeepEqual(rows, test.want) {
			t.Errorf("foods list %q = %v, want %v", test.args, rows, test.want)
		}
	}
}

func TestFoodsFindBarcodeSaysWhoseFoodHasIt(t *testing.T) {
	ziva := testsupport.StartZivaWithCatalog(t, testsupport.CatalogFixture(t))
	_, oats := createOats(t, ziva)
	find := func(code string) map[string]any {
		return testsupport.Run(t, ziva.BaseURL, "foods", "find-barcode", code).Object(t)
	}

	if mine := find("5900259000002"); mine["source"] != "food" || !reflect.DeepEqual(mine["food"], oats) {
		t.Errorf("the owner's barcode found %v, want %v", mine, oats)
	}
	catalog := find("5901234123457")
	if product, _ := catalog["product"].(map[string]any); catalog["source"] != "catalog" || product["key"] != "off:5901234123457" {
		t.Errorf("the Catalog's barcode found %v, want its product", catalog)
	}
	if unknown := find("5900000000097"); unknown["source"] != "none" {
		t.Errorf("an unknown barcode found %v, want none", unknown)
	}
}

func TestFoodsGetReadsOneFood(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id, oats := createOats(t, ziva)
	if got := testsupport.Run(t, ziva.BaseURL, "foods", "get", id).Object(t); !reflect.DeepEqual(got, oats) || got["revision"] != float64(1) {
		t.Errorf("read %v, want %v at revision 1", got, oats)
	}
	testsupport.Run(t, ziva.BaseURL, "foods", "get", "999").Fails(t, 1, "not_found")
}

func TestFoodsCreateSavesOnceWhenTheAnswerIsLost(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	draft := `{"name":"Milk","basis":"ml","macros":{"calories":46,"protein":3.4,"carbs":4.8,"fat":1.5},"barcode":"5900259000002","portions":[{"name":"glass","amount":250}]}`

	created := testsupport.RunJSON(t, ziva.LosingAnswers(t, 1), draft, "foods", "create").Object(t)

	var saved []map[string]any
	if err := json.Unmarshal(ziva.Request(t, http.MethodGet, "/foods", nil), &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || !reflect.DeepEqual(saved[0], created) || created["name"] != "Milk" {
		t.Errorf("created %v, and Ziva holds %v; want one Milk", created, saved)
	}
}

func TestFoodsCreatePassesOnEveryValidationProblem(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	createOats(t, ziva)
	for name, test := range map[string]struct {
		draft     string
		locations []string
	}{
		"several problems": {`{"name":"","basis":"g","macros":{"calories":-1,"protein":0,"carbs":0,"fat":0}}`, []string{"name", "macros.calories"}},
		"a taken barcode":  {`{"name":"Bran","basis":"g","macros":{"calories":1,"protein":0,"carbs":0,"fat":0},"barcode":"5900259000002"}`, []string{"barcode"}},
	} {
		problem := testsupport.RunJSON(t, ziva.BaseURL, test.draft, "foods", "create").Fails(t, 1, "validation_failed")
		var locations []string
		for _, item := range problem.Errors {
			locations = append(locations, item.Location)
		}
		if !slices.Equal(locations, test.locations) {
			t.Errorf("%s: problems at %q, want %q", name, locations, test.locations)
		}
	}
}

func TestFoodsEditKeepsTheFieldsLeftOut(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id, want := createOats(t, ziva)
	for index, test := range []struct {
		changes string
		apply   func()
	}{
		{`{"name":"Rolled oats"}`, func() { want["name"] = "Rolled oats" }},
		{`{"macros":{"calories":370,"protein":13,"carbs":60,"fat":7}}`, func() {
			want["macros"] = map[string]any{"calories": float64(370), "protein": float64(13), "carbs": float64(60), "fat": float64(7)}
		}},
		{`{"barcode":null,"portions":[]}`, func() {
			delete(want, "barcode")
			want["portions"] = []any{}
		}},
	} {
		test.apply()
		want["revision"] = float64(index + 2)
		saved := testsupport.RunJSON(t, ziva.BaseURL, test.changes, "foods", "edit", id, "--revision", fmt.Sprint(index+1)).Object(t)
		readBack := decodeObject(t, ziva.Request(t, http.MethodGet, "/foods/"+id, nil))
		if !reflect.DeepEqual(saved, want) || !reflect.DeepEqual(readBack, want) {
			t.Errorf("%s: saved %v, read back %v, want %v", test.changes, saved, readBack, want)
		}
	}
}

func TestFoodsEditRefusesAnOldRevision(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id, oats := createOats(t, ziva)
	newer := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Rolled oats"}`, "foods", "edit", id, "--revision", "1").Object(t)

	problem := testsupport.RunJSON(t, ziva.BaseURL, `{"name":"Stale"}`, "foods", "edit", id, "--revision", "1").Fails(t, 1, "revision_conflict")

	want := map[string]any{"id": oats["id"], "expectedRevision": float64(1), "currentRevision": float64(2)}
	if problem.Status != http.StatusConflict || !reflect.DeepEqual(problem.Details, want) || !strings.Contains(problem.Fix, "ziva-cli foods get "+id) {
		t.Errorf("problem = %+v, want status 409, details %v and how to read the food", problem, want)
	}
	if readBack := testsupport.Run(t, ziva.BaseURL, "foods", "get", id).Object(t); !reflect.DeepEqual(readBack, newer) {
		t.Errorf("read back %v after the stale edit, want %v", readBack, newer)
	}
}

func TestFoodsDeleteSaysHowManyRecipesUseTheFoodAndNeedsYes(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	id, oats := createOats(t, ziva)
	var recipes []string
	for _, name := range []string{"Porridge", "Granola"} {
		recipe := decodeObject(t, ziva.Request(t, http.MethodPost, "/recipes", map[string]any{
			"name": name, "ingredients": []any{map[string]any{"amount": 60, "unit": "g", "name": "Oats", "foodId": oats["id"]}},
		}))
		recipes = append(recipes, fmt.Sprintf("/recipes/%v", recipe["id"]))
	}
	record := map[string]any{"type": "food", "id": oats["id"], "name": "Oats"}
	effects := map[string]any{"recipesUsingFood": float64(2)}

	for _, options := range [][]string{{"--dry-run"}, {"--dry-run", "--yes"}} {
		got := testsupport.Run(t, ziva.BaseURL, append([]string{"foods", "delete", id}, options...)...).Object(t)
		if want := (map[string]any{"status": "dry_run", "record": record, "effects": effects}); !reflect.DeepEqual(got, want) {
			t.Errorf("%q = %v, want %v", options, got, want)
		}
	}
	problem := testsupport.Run(t, ziva.BaseURL, "foods", "delete", id).Fails(t, 1, "confirmation_required")
	if want := (map[string]any{"record": record, "effects": effects}); !reflect.DeepEqual(problem.Details, want) {
		t.Errorf("details = %v, want %v", problem.Details, want)
	}
	// Its DELETE only counts, so a lost answer leaves nothing unknown.
	testsupport.Run(t, ziva.LosingAnswers(t, 1), "foods", "delete", id, "--dry-run").Fails(t, 1, "server_unreachable")
	if kept := testsupport.Run(t, ziva.BaseURL, "foods", "get", id).Object(t); !reflect.DeepEqual(kept, oats) {
		t.Errorf("the food is now %v, want %v", kept, oats)
	}

	deleted := testsupport.Run(t, ziva.BaseURL, "foods", "delete", id, "--yes").Object(t)
	if want := (map[string]any{"status": "deleted", "record": record, "effects": effects}); !reflect.DeepEqual(deleted, want) {
		t.Errorf("result = %v, want %v", deleted, want)
	}
	testsupport.Run(t, ziva.BaseURL, "foods", "get", id).Fails(t, 1, "not_found")
	testsupport.Run(t, ziva.BaseURL, "foods", "delete", id, "--yes").Fails(t, 1, "not_found")
	for _, path := range recipes {
		row := decodeObject(t, ziva.Request(t, http.MethodGet, path, nil))["ingredients"].([]any)[0].(map[string]any)
		if row["name"] != "Oats" || row["food"] != nil {
			t.Errorf("%s has the ingredient %v, want Oats without a food", path, row)
		}
	}
}
