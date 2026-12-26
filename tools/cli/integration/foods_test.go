package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func TestFoodSearchThroughTheBuiltCLIKeepsSourceIdentifiersAndCatalogAvailability(t *testing.T) {
	catalog := testsupport.CatalogFixture(t)
	ziva := testsupport.StartZivaWithCatalog(t, catalog)
	cli := testsupport.BuildCLI(t)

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

	output := testsupport.RunCLI(t, cli, ziva.BaseURL, "foods", "search", "ser zol")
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
			output := testsupport.RunCLI(t, cli, ziva.BaseURL, "foods", "search", query)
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

	emptyOutput := testsupport.RunCLI(t, cli, ziva.BaseURL, "foods", "search", "quxxxyyyzzz")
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
