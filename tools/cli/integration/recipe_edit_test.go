package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func TestRecipeEditPreservesFieldsOutsideThePatch(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	cli := testsupport.BuildCLI(t)
	food := editTestObject(t, ziva.Request(t, http.MethodPost, "/foods", json.RawMessage(`{
		"name":"Lentils","basis":"g","macros":{"calories":120,"protein":9,"carbs":20,"fat":1}
	}`)))
	group := editTestObject(t, ziva.Request(t, http.MethodPost, "/variant-groups", json.RawMessage(`{"name":"Soups"}`)))
	recipe := editTestObject(t, ziva.Request(t, http.MethodPost, "/recipes", json.RawMessage(fmt.Sprintf(`{
		"name":"Lentil soup","servings":3.5,"tags":["dinner","batch"],
		"macroOverride":{"calories":320,"protein":18,"carbs":45,"fat":6},
		"description":"Simmer until soft.","variantGroupId":%v,
		"ingredients":[
			{"amount":160,"unit":"g","name":"Lentils","foodId":%v},
			{"amount":2,"unit":"pinches","name":"Lentils","foodId":%v},
			{"amount":1,"unit":"pinch","name":"Lentils","uncounted":true}
		]
	}`, group["id"], food["id"], food["id"]))))

	id := fmt.Sprint(recipe["id"])
	before := editTestObject(t, []byte(testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "get", id)))
	rows := before["ingredients"].([]any)
	linkedUncounted := rows[1].(map[string]any)
	if linkedUncounted["food"] == nil || linkedUncounted["counted"] != false {
		t.Fatalf("expected a linked ingredient with no usable conversion: %v", linkedUncounted)
	}
	output, stderr, err := runRecipeEdit(cli, ziva.BaseURL, id, fmt.Sprint(before["revision"]), `{"name":"Weeknight lentil soup"}`)
	if err != nil {
		t.Fatalf("editing recipe: %v\nstdout: %s\nstderr: %s", err, output, stderr)
	}
	saved := editTestObject(t, output)
	readBack := editTestObject(t, []byte(testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "get", id)))
	before["name"] = "Weeknight lentil soup"
	before["revision"] = float64(2)
	if !reflect.DeepEqual(saved, before) || !reflect.DeepEqual(readBack, before) {
		t.Errorf("saved %v, read back %v, want %v", saved, readBack, before)
	}

	output, stderr, err = runRecipeEdit(cli, ziva.BaseURL, id, "2", `{"description":"","tags":[],"macroOverride":null,"variantGroupId":null}`)
	if err != nil {
		t.Fatalf("clearing recipe fields: %v\nstdout: %s\nstderr: %s", err, output, stderr)
	}
	cleared := editTestObject(t, []byte(testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "get", id)))
	if cleared["description"] != "" || !reflect.DeepEqual(cleared["tags"], []any{}) ||
		cleared["macroOverride"] != nil || cleared["variantGroup"] != nil {
		t.Errorf("read back %v, want empty description, tags, macro override and variant group", cleared)
	}
}

func TestStaleRecipeEditReportsConflictAndPreservesTheNewerRecipe(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	cli := testsupport.BuildCLI(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	originalRevision := fmt.Sprint(recipe.Revision)
	saved, stderr, err := runRecipeEdit(cli, ziva.BaseURL, id, originalRevision, `{"description":"Simmer for 25 minutes."}`)
	if err != nil {
		t.Fatalf("saving newer edit: %v, %s", err, stderr)
	}

	output, stderr, err := runRecipeEdit(cli, ziva.BaseURL, id, originalRevision, `{"description":"Stale description"}`)
	if err == nil {
		t.Fatalf("stale edit succeeded: %s", output)
	}
	conflict := editTestObject(t, output)
	if conflict["code"] != "revision_conflict" || conflict["status"] != float64(409) ||
		conflict["recipeId"] != float64(recipe.ID) || conflict["expectedRevision"] != float64(recipe.Revision) ||
		conflict["currentRevision"] != float64(2) {
		t.Errorf("stale edit returned %v, stderr %s", conflict, stderr)
	}
	readBack := editTestObject(t, []byte(testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "get", id)))
	if newer := editTestObject(t, saved); !reflect.DeepEqual(readBack, newer) {
		t.Errorf("read back %v after stale edit, want newer recipe %v", readBack, newer)
	}
}

func TestRecipeEditReportsConflictWhenRecipeChangesDuringTheSave(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	cli := testsupport.BuildCLI(t)
	recipe := ziva.CreateRecipe(t, "Lentil soup")
	id := fmt.Sprint(recipe.ID)
	originalRevision := fmt.Sprint(recipe.Revision)
	target, err := url.Parse(ziva.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodPut {
			// A second client saves after the edit's GET but before its PUT.
			update := strings.NewReader(fmt.Sprintf(`{"revision":%d,"name":"Newer soup"}`, recipe.Revision))
			competing, err := http.NewRequest(http.MethodPut, ziva.BaseURL+request.URL.Path, update)
			if err != nil {
				http.Error(writer, err.Error(), http.StatusInternalServerError)
				return
			}
			competing.Header.Set("Content-Type", "application/json")
			response, err := http.DefaultClient.Do(competing)
			if err != nil {
				http.Error(writer, err.Error(), http.StatusInternalServerError)
				return
			}
			response.Body.Close()
			if response.StatusCode != http.StatusOK {
				http.Error(writer, response.Status, http.StatusInternalServerError)
				return
			}
		}
		proxy.ServeHTTP(writer, request)
	}))
	defer server.Close()

	output, stderr, err := runRecipeEdit(cli, server.URL, id, originalRevision, `{"name":"Stale soup"}`)
	if err == nil {
		t.Fatalf("racing edit succeeded: %s", output)
	}
	conflict := editTestObject(t, output)
	if conflict["code"] != "revision_conflict" || conflict["status"] != float64(409) ||
		conflict["recipeId"] != float64(recipe.ID) || conflict["expectedRevision"] != float64(recipe.Revision) {
		t.Errorf("racing edit returned %v, stderr %s", conflict, stderr)
	}
	readBack := editTestObject(t, []byte(testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "get", id)))
	if readBack["name"] != "Newer soup" || readBack["revision"] != float64(2) {
		t.Errorf("read back %v after racing edit, want newer recipe at revision 2", readBack)
	}
}

func runRecipeEdit(binary, baseURL, id, revision, patch string) ([]byte, string, error) {
	command := exec.Command(binary, "--base-url", baseURL, "recipes", "edit", "--revision", revision, id)
	command.Stdin = strings.NewReader(patch)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	return output, stderr.String(), err
}

func editTestObject(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("decoding recipe test response %q: %v", data, err)
	}
	return object
}
