package domain_test

import (
	"math"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

func perServing(m domain.Macros) *domain.Macros { return &m }

// chili is a recipe whose per-serving macros are known.
var chili = domain.Recipe{ID: 12, Name: "Chili", Macros: perServing(domain.Macros{Calories: 500, Protein: 30, Carbs: 40, Fat: 20})}

// mystery is a recipe whose macros are unknown.
var mystery = domain.Recipe{ID: 13, Name: "Grandma's soup"}

func TestARecipeEntryCopiesTheRecipe(t *testing.T) {
	entry := domain.NewRecipeEntry(chili, 1.5)

	want := domain.RecipeEntry{
		RecipeID: 12, Name: "Chili",
		PerServing: perServing(domain.Macros{Calories: 500, Protein: 30, Carbs: 40, Fat: 20}),
		Servings:   1.5,
	}
	if !reflect.DeepEqual(entry, want) {
		t.Errorf("entry = %+v, want %+v", entry, want)
	}
	chili.Macros.Calories = 900
	defer func() { chili.Macros.Calories = 500 }()
	if entry.PerServing.Calories != 500 {
		t.Errorf("the entry shares its macros with the recipe")
	}
}

func TestARecipeEntryCountsItsServings(t *testing.T) {
	got := domain.NewRecipeEntry(chili, 1.5).Macros()

	if want := (domain.Macros{Calories: 750, Protein: 45, Carbs: 60, Fat: 30}); !near(got, want) {
		t.Errorf("1.5 servings of chili = %+v, want %+v", got, want)
	}
}

func TestChangingServingsRescalesFromTheCopy(t *testing.T) {
	entry := domain.NewRecipeEntry(chili, 1)
	chili.Macros.Calories = 900
	defer func() { chili.Macros.Calories = 500 }()

	got := entry.WithServings(0.5).Macros()

	if want := (domain.Macros{Calories: 250, Protein: 15, Carbs: 20, Fat: 10}); !near(got, want) {
		t.Errorf("half a serving of chili = %+v, want %+v", got, want)
	}
}

func TestARecipeEntryWithUnknownMacrosAddsNothingAndWarns(t *testing.T) {
	entry := domain.Entry{ID: 3, Date: "2026-12-05", MealTypeID: lunch.ID, Recipe: ptr(domain.NewRecipeEntry(mystery, 2))}

	if got := entry.Macros(); got != (domain.Macros{}) {
		t.Errorf("unknown entry adds %+v, want nothing", got)
	}
	want := []diagnostics.Diagnostic[string]{{
		Severity: diagnostics.Warning, Code: domain.CodeUnknownMacros, Location: "macros",
		Message: "Grandma's soup has unknown macros, so it adds nothing. Type its kcal by hand.",
	}}
	if got := entry.Warnings(); !reflect.DeepEqual(got, want) {
		t.Errorf("warnings = %+v, want %+v", got, want)
	}
	if got := domain.NewRecipeEntry(chili, 1); len((domain.Entry{Recipe: &got}).Warnings()) != 0 {
		t.Errorf("a known recipe entry warns")
	}
	day := domain.AssembleDay("2026-12-05", []domain.MealType{lunch}, []domain.Entry{entry, calorieEntry(4, lunch, "Bread", 100, nil, nil, nil)})
	if got := day.Totals.Calories; got != 100 {
		t.Errorf("day totals = %v kcal, want 100", got)
	}
	if got := entry.Name(); got != "Grandma's soup" {
		t.Errorf("name = %q", got)
	}
}

func TestAnUnknownRecipeEntryTurnsIntoACalorieEntryWithItsName(t *testing.T) {
	entry := domain.Entry{ID: 3, Date: "2026-12-05", MealTypeID: lunch.ID, Recipe: ptr(domain.NewRecipeEntry(mystery, 2))}

	got, ok := entry.TypedByHand(domain.CalorieEntry{Name: "Grandma's soup", Calories: kcal(420)})

	want := domain.Entry{ID: 3, Date: "2026-12-05", MealTypeID: lunch.ID, Calorie: domain.CalorieEntry{Name: "Grandma's soup", Calories: kcal(420)}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("typed by hand = %+v, %v, want %+v", got, ok, want)
	}
	known := domain.Entry{ID: 4, Recipe: ptr(domain.NewRecipeEntry(chili, 1))}
	if _, ok := known.TypedByHand(domain.CalorieEntry{Name: "Chili", Calories: kcal(1)}); ok {
		t.Errorf("a recipe entry with known macros was typed over")
	}
}

func TestRecipeServingsMustBeAboveZero(t *testing.T) {
	for _, servings := range []float64{0, -1, math.Inf(1), math.NaN()} {
		report := domain.NewRecipeEntry(chili, servings).Validate()
		if errs := report.Errors(); len(errs) != 1 || errs[0].Location != "servings" {
			t.Errorf("%v servings: problems %+v, want one at servings", servings, errs)
		}
	}
	if report := domain.NewRecipeEntry(chili, 0.25).Validate(); report.HasErrors() {
		t.Errorf("a quarter serving is refused: %+v", report.Errors())
	}
}
