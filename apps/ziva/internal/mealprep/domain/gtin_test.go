package domain_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// The fixtures are shared with the Catalog build's Python copy of the rule.
const gtinFixtures = "../../../tools/catalog/gtin_fixtures.json"

func TestNormalizeGTINMatchesTheSharedFixtures(t *testing.T) {
	raw, err := os.ReadFile(gtinFixtures)
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Cases []struct {
			Name          string `json:"name"`
			Input         string `json:"input"`
			GTIN14        string `json:"gtin14"`
			ValidChecksum bool   `json:"valid_checksum"`
			Error         bool   `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures.Cases) == 0 {
		t.Fatal("no fixtures")
	}
	for _, c := range fixtures.Cases {
		t.Run(c.Name, func(t *testing.T) {
			got, err := domain.NormalizeGTIN(c.Input)
			if c.Error {
				if err == nil {
					t.Fatalf("NormalizeGTIN(%q) = %+v, want an error", c.Input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeGTIN(%q): %v", c.Input, err)
			}
			want := domain.GTIN{GTIN14: c.GTIN14, ValidChecksum: c.ValidChecksum}
			if got != want {
				t.Errorf("NormalizeGTIN(%q) = %+v, want %+v", c.Input, got, want)
			}
		})
	}
}
