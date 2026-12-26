package api_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestTheGoalTolerancesStartAtTheirDefaults(t *testing.T) {
	days := serveDays(t)

	got := days.Get("/goal-tolerances")

	want := "{\"caloriesPercent\":5,\"proteinGrams\":5,\"fatGrams\":10}\n"
	if got.Code != http.StatusOK || got.Body.String() != want {
		t.Fatalf("tolerances = %d %s, want %s", got.Code, got.Body, want)
	}
}

func TestSavedGoalTolerancesReplaceTheDefaults(t *testing.T) {
	days := serveDays(t)

	days.Put("/goal-tolerances", map[string]any{"caloriesPercent": 8, "proteinGrams": 0, "fatGrams": 12.5})
	set := days.Put("/goal-tolerances", map[string]any{"caloriesPercent": 3, "proteinGrams": 10, "fatGrams": 7.5})

	want := "{\"caloriesPercent\":3,\"proteinGrams\":10,\"fatGrams\":7.5}\n"
	if set.Code != http.StatusOK || set.Body.String() != want {
		t.Fatalf("set = %d %s, want %s", set.Code, set.Body, want)
	}
	if got := days.Get("/goal-tolerances"); got.Body.String() != want {
		t.Errorf("read back = %s, want %s", got.Body, want)
	}
}

func TestGoalTolerancesBelowZeroOrMissingAreRefused(t *testing.T) {
	days := serveDays(t)

	refused := days.Put("/goal-tolerances", map[string]any{"caloriesPercent": -1, "fatGrams": 10})

	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("set = %d %s", refused.Code, refused.Body)
	}
	for _, problem := range []string{
		`{"message":"Enter 0 or more.","location":"caloriesPercent"}`,
		`{"message":"Enter 0 or more.","location":"proteinGrams"}`,
	} {
		if !strings.Contains(refused.Body.String(), problem) {
			t.Errorf("refusal = %s, want %s", refused.Body, problem)
		}
	}
	want := "{\"caloriesPercent\":5,\"proteinGrams\":5,\"fatGrams\":10}\n"
	if got := days.Get("/goal-tolerances"); got.Body.String() != want {
		t.Errorf("tolerances after the refusal = %s, want the defaults", got.Body)
	}
}
