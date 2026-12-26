package domain_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
)

func TestDatesAreCalendarDates(t *testing.T) {
	for _, valid := range []string{"2026-12-05", "2024-02-29", "1999-01-01"} {
		if date, err := domain.ParseDate(valid); err != nil || string(date) != valid {
			t.Errorf("ParseDate(%q) = %q, %v, want it back", valid, date, err)
		}
	}
	for _, invalid := range []string{"", "today", "2026-12-5", "2026-13-01", "2025-02-29", "2026-12-05T00:00:00Z", " 2026-12-05"} {
		if _, err := domain.ParseDate(invalid); err == nil {
			t.Errorf("ParseDate(%q) succeeded, want an error", invalid)
		}
	}
}

func TestACalorieEntryIsTidied(t *testing.T) {
	got := domain.CalorieEntry{Name: "  Pizza  ", Calories: kcal(900)}.Tidied()
	if got.Name != "Pizza" {
		t.Errorf("name = %q, want Pizza", got.Name)
	}
}

func problems(entry domain.CalorieEntry) map[string]string {
	found := map[string]string{}
	for _, problem := range entry.Validate().Errors() {
		found[problem.Location] = problem.Message
	}
	return found
}

func TestACalorieEntryNeedsANameAndCalories(t *testing.T) {
	if got := problems(domain.CalorieEntry{Name: "Pizza", Calories: kcal(0)}); len(got) != 0 {
		t.Errorf("0 kcal pizza problems = %v, want none", got)
	}
	got := problems(domain.CalorieEntry{Name: " ", Calories: kcal(-1), Protein: grams(-2), Carbs: grams(math.NaN()), Fat: grams(math.Inf(1))})
	want := map[string]string{
		"name":     "Enter a name.",
		"calories": "Enter 0 or more.",
		"protein":  "Enter 0 or more.",
		"carbs":    "Enter 0 or more.",
		"fat":      "Enter 0 or more.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}

func TestACalorieEntryTypedByHandNeedsKcal(t *testing.T) {
	got := problems(domain.CalorieEntry{Name: "Pizza"})
	if want := map[string]string{"calories": "Enter 0 or more."}; !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}

func TestACalorieEntryWithKcalHasNoWarnings(t *testing.T) {
	entry := calorieEntry(1, breakfast, "Pizza", 0, nil, nil, nil)
	if got := warningsOf(entry); len(got) != 0 {
		t.Errorf("warnings = %v, want none", got)
	}
}

func TestAnEntryIsOfOneKind(t *testing.T) {
	for _, tt := range []struct {
		entry domain.Entry
		want  domain.EntryKind
	}{
		{domain.Entry{Calorie: domain.CalorieEntry{Name: "Toast"}}, domain.KindCalorie},
		{domain.Entry{Food: &domain.FoodEntry{Name: "Oats"}}, domain.KindFood},
		{domain.Entry{Recipe: &domain.RecipeEntry{Name: "Chili"}}, domain.KindRecipe},
	} {
		if got := tt.entry.Kind(); got != tt.want {
			t.Errorf("kind of %+v = %q, want %q", tt.entry, got, tt.want)
		}
	}
}
