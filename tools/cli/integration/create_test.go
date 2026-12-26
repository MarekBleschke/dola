package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func TestCreateRecipeKeepsAnUncountedIngredientUnlinked(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	cli := testsupport.BuildCLI(t)

	food := ziva.Request(t, http.MethodPost, "/foods", json.RawMessage(`{
		"name":"Oats","basis":"g",
		"macros":{"calories":372,"protein":13.5,"carbs":58.7,"fat":7}
	}`))
	var oats struct{ ID int64 }
	if err := json.Unmarshal(food, &oats); err != nil || oats.ID <= 0 {
		t.Fatalf("creating oats fixture: %s (%v)", food, err)
	}
	ziva.Request(t, http.MethodPost, "/recipes", json.RawMessage(fmt.Sprintf(`{
		"name":"Porridge","ingredients":[{"amount":60,"unit":"g","name":"Oats","foodId":%d}]
	}`, oats.ID)))

	command := exec.Command(cli, "--base-url", ziva.BaseURL, "recipes", "create")
	command.Stdin = strings.NewReader(`{
		"name":"Apple granola",
		"servings":2,
		"ingredients":[{"amount":140,"unit":"g","name":"Oats","uncounted":true}],
		"macroOverride":{"calories":321.5,"protein":9,"carbs":42,"fat":12.5}
	}`)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	created, err := command.Output()
	if err != nil {
		t.Fatalf("create failed: %v\n%s", err, stderr.Bytes())
	}

	type macros struct {
		Calories float64
		Protein  float64
		Carbs    float64
		Fat      float64
	}
	type recipe struct {
		ID            int64
		Name          string
		Servings      float64
		MacroOverride *macros
		Macros        *macros
		Ingredients   []struct {
			Name    string
			Amount  float64
			Unit    string
			Counted bool
			Food    *struct{ ID int64 }
		}
	}
	var result recipe
	if err := json.Unmarshal(created, &result); err != nil || result.ID <= 0 || result.Name != "Apple granola" {
		t.Fatalf("create result must contain the saved recipe and a new ID: %s (%v)", created, err)
	}

	readback := ziva.Request(t, http.MethodGet, fmt.Sprintf("/recipes/%d", result.ID), nil)
	var saved recipe
	if err := json.Unmarshal(readback, &saved); err != nil {
		t.Fatalf("reading saved recipe: %v", err)
	}
	if saved.ID != result.ID || saved.Name != "Apple granola" || saved.Servings != 2 {
		t.Errorf("saved the wrong recipe: %s", readback)
	}
	if len(saved.Ingredients) != 1 {
		t.Fatalf("expected one saved ingredient: %s", readback)
	}
	ingredient := saved.Ingredients[0]
	if ingredient.Name != "Oats" || ingredient.Amount != 140 || ingredient.Unit != "g" || ingredient.Counted || ingredient.Food != nil {
		t.Errorf("oats should stay unlinked despite the remembered link: %s", readback)
	}
	wantMacros := macros{Calories: 321.5, Protein: 9, Carbs: 42, Fat: 12.5}
	if saved.MacroOverride == nil || *saved.MacroOverride != wantMacros ||
		saved.Macros == nil || *saved.Macros != wantMacros {
		t.Errorf("expected the exact per-serving macro override: %s", readback)
	}
}

func TestCreateRecipeReportsValidationProblemsOnStderr(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	cli := testsupport.BuildCLI(t)
	command := exec.Command(cli, "--base-url", ziva.BaseURL, "recipes", "create")
	command.Stdin = strings.NewReader(`{"name":"Soup","servings":0}`)
	var stderr bytes.Buffer
	command.Stderr = &stderr

	output, err := command.Output()
	if err == nil || len(output) != 0 {
		t.Fatalf("invalid create produced stdout %q and error %v", output, err)
	}
	var problem struct {
		Status int
		Errors []struct {
			Location string
			Message  string
		}
	}
	if err := json.Unmarshal(stderr.Bytes(), &problem); err != nil {
		t.Fatalf("decoding problem from stderr %q: %v", stderr.String(), err)
	}
	if problem.Status != http.StatusUnprocessableEntity || len(problem.Errors) != 1 ||
		problem.Errors[0].Location != "servings" || problem.Errors[0].Message != "Servings must be more than 0." {
		t.Errorf("stderr problem = %s, want HTTP 422 with a servings violation", stderr.String())
	}
}
