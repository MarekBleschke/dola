package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestParsingALine(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{
			name: "amount and unit",
			line: "500ml milk",
			want: `{"ingredient":{"amount":500,"unit":"ml","name":"milk"},"warnings":[]}`,
		},
		{
			name: "amount with no unit",
			line: "2x lemons",
			want: `{"ingredient":{"amount":2,"name":"lemons"},"warnings":[]}`,
		},
		{
			name: "name starting with a unit-like word",
			line: "2 tbsp honey",
			want: `{"ingredient":{"amount":2,"name":"tbsp honey"},"warnings":[{"code":"unit_like_name",` +
				`"message":"ingredient name \"tbsp honey\" starts with \"tbsp\", which looks like a unit; ` +
				`a unit goes right after the amount with no space (e.g. \"500ml milk\")","location":"name"}]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := newRecipeAPI(t).Post("/ingredients/parse", map[string]any{"line": tt.line})

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
			}
			if got := response.Body.String(); got != tt.want+"\n" {
				t.Errorf("body = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParsingALineThatDoesNotMatchTheGrammarWarnsAndKeepsItAsTheName(t *testing.T) {
	response := newRecipeAPI(t).Post("/ingredients/parse", map[string]any{"line": "1/2 lemon"})

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	var body struct {
		Ingredient struct {
			Amount float64
			Name   string
		}
		Warnings []struct{ Code string }
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Ingredient.Name != "1/2 lemon" || body.Ingredient.Amount != 1 {
		t.Errorf("ingredient = %+v, want the whole line as the name, with an amount of 1", body.Ingredient)
	}
	if len(body.Warnings) != 1 || body.Warnings[0].Code != "malformed_amount" {
		t.Errorf("warnings = %+v, want one malformed_amount", body.Warnings)
	}
}

func TestParsingNeedsALine(t *testing.T) {
	response := newRecipeAPI(t).Post("/ingredients/parse", map[string]any{})

	if response.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422: %s", response.Code, response.Body)
	}
}

func TestParsingAPastedListReadsEachLineOnceItsListMarkerIsRemoved(t *testing.T) {
	response := newRecipeAPI(t).Post("/ingredients/parse-list", map[string]any{"text": "- 500ml milk\n\n[x] 2 tbsp honey\n1. 1.5kg flour\n2)\nsalt"})

	want := `[{"ingredient":{"amount":500,"unit":"ml","name":"milk"},"warnings":[]},` +
		`{"ingredient":{"amount":2,"name":"tbsp honey"},"warnings":[{"code":"unit_like_name",` +
		`"message":"ingredient name \"tbsp honey\" starts with \"tbsp\", which looks like a unit; ` +
		`a unit goes right after the amount with no space (e.g. \"500ml milk\")","location":"name"}]},` +
		`{"ingredient":{"amount":1.5,"unit":"kg","name":"flour"},"warnings":[]},` +
		`{"ingredient":{"amount":1,"name":"salt"},"warnings":[]}]`
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	if got := response.Body.String(); got != want+"\n" {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestParsingAPastedListRefusesTooManyLinesOrNone(t *testing.T) {
	tests := []struct {
		name, text, reason string
	}{
		{"more than 50 lines", strings.Repeat("salt\n", 51), "At most 50 ingredients can be added at once."},
		{"no lines once markers are removed", "-\n [ ] \n\n", "Paste at least one ingredient, one per line."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := newRecipeAPI(t).Post("/ingredients/parse-list", map[string]any{"text": tt.text})

			if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), tt.reason) {
				t.Fatalf("status = %d, want 422 with %q: %s", response.Code, tt.reason, response.Body)
			}
		})
	}
	if got := newRecipeAPI(t).Post("/ingredients/parse-list", map[string]any{"text": strings.Repeat("salt\n", 50)}); got.Code != http.StatusOK {
		t.Fatalf("50 lines: status = %d, want 200: %s", got.Code, got.Body)
	}
}
