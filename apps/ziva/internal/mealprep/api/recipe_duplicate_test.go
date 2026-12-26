package api_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestDuplicatingARecipeAsAVariantAnswersWithTheCopyInTheSameGroup(t *testing.T) {
	testAPI := newRecipeAPI(t)
	request := savedFrom(0)
	delete(request, "revision")
	request["variantGroupId"] = 3
	testAPI.Post("/recipes", request)

	response := testAPI.Post("/recipes/7/duplicate-as-variant", map[string]any{"name": "Lentil soup, more protein"})

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	body := response.Body.String()
	for _, want := range []string{`"name":"Lentil soup, more protein"`, `"variantGroup":{"id":3,"name":"Owsianka"}`, `"description":"Simmer."`} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %s, want it to contain %s", body, want)
		}
	}
}

func TestDuplicatingAsAVariantRefusesWhatCannotBeDuplicated(t *testing.T) {
	tests := []struct {
		name    string
		grouped bool
		recipe  string
		body    map[string]any
		want    int
	}{
		{"an unknown recipe", true, "8", map[string]any{"name": "Copy"}, http.StatusNotFound},
		{"a recipe in no group", false, "7", map[string]any{"name": "Copy"}, http.StatusConflict},
		{"a blank name", true, "7", map[string]any{"name": "  "}, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testAPI := newRecipeAPI(t)
			request := savedFrom(0)
			delete(request, "revision")
			if tt.grouped {
				request["variantGroupId"] = 3
			}
			testAPI.Post("/recipes", request)

			response := testAPI.Post("/recipes/"+tt.recipe+"/duplicate-as-variant", tt.body)

			if response.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", response.Code, tt.want, response.Body)
			}
		})
	}
}
