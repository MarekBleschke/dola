package integration_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/testsupport"
)

func TestRecipeLookupAndReadThroughTheBuiltCLI(t *testing.T) {
	ziva := testsupport.StartZiva(t)
	cli := testsupport.BuildCLI(t)

	first := ziva.CreateRecipe(t, "Lentil soup")
	second := ziva.CreateRecipe(t, "Lentil soup")
	third := ziva.CreateRecipe(t, "Soup with red lentils")
	unrelated := ziva.CreateRecipe(t, "Mushroom risotto")
	accented := ziva.CreateRecipe(t, "Płatki owsiane")

	listOutput := testsupport.RunCLI(t, cli, ziva.BaseURL, "--base-url", ziva.BaseURL,
		"recipes", "list", "--name", "soup lent")
	var matches []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(listOutput), &matches); err != nil {
		t.Fatalf("decoding matching recipes %q: %v", listOutput, err)
	}
	gotIDs := make(map[int64]string, len(matches))
	for _, recipe := range matches {
		gotIDs[recipe.ID] = recipe.Name
	}
	wantIDs := map[int64]string{
		first.ID:  "Lentil soup",
		second.ID: "Lentil soup",
		third.ID:  "Soup with red lentils",
	}
	if len(gotIDs) != len(wantIDs) {
		t.Fatalf("name lookup returned %d candidates, want all %d: %s", len(gotIDs), len(wantIDs), listOutput)
	}
	for id, name := range wantIDs {
		if gotIDs[id] != name {
			t.Errorf("candidate id %d = %q, want %q; all candidates: %s", id, gotIDs[id], name, listOutput)
		}
	}
	if _, found := gotIDs[unrelated.ID]; found {
		t.Errorf("name lookup included unrelated recipe %q: %s", "Mushroom risotto", listOutput)
	}

	accentOutput := testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "list", "--name", "plat ows")
	var accentedMatches []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(accentOutput), &accentedMatches); err != nil {
		t.Fatalf("decoding accented recipe lookup %q: %v", accentOutput, err)
	}
	if len(accentedMatches) != 1 || accentedMatches[0].ID != accented.ID || accentedMatches[0].Name != "Płatki owsiane" {
		t.Errorf("accent-insensitive name lookup = %+v, want recipe %d %q", accentedMatches, accented.ID, "Płatki owsiane")
	}

	getOutput := testsupport.RunCLI(t, cli, ziva.BaseURL, "recipes", "get", fmt.Sprint(third.ID))
	var got struct {
		ID       int64  `json:"id"`
		Revision int64  `json:"revision"`
		Name     string `json:"name"`
	}
	if err := json.Unmarshal([]byte(getOutput), &got); err != nil {
		t.Fatalf("decoding recipe read %q: %v", getOutput, err)
	}
	if got.ID != third.ID || got.Name != "Soup with red lentils" || got.Revision != 1 {
		t.Errorf("recipe read = %+v, want id %d, name %q and revision 1", got, third.ID, "Soup with red lentils")
	}
}
