package domain_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// ---- In-memory fixtures: Assemble tests read as the rule they pin ----

// testPlan builds a plan from day entries, in the order given.
func testPlan(days ...domain.Day) *domain.Plan {
	return &domain.Plan{Days: days}
}

// day builds a day entry holding the given meals.
func day(label string, meals ...domain.Meal) domain.Day {
	return domain.Day{Label: label, Meals: meals}
}

// mealOption adjusts a planned meal.
type mealOption func(*domain.Meal)

// fixtureIDs gives each fixture recipe key a stable id, so tests can say which
// recipe they mean by a readable key.
var fixtureIDs = map[string]domain.RecipeID{}

// recipeID returns the id of the fixture recipe with the given key.
func recipeID(key string) domain.RecipeID {
	id, ok := fixtureIDs[key]
	if !ok {
		id = domain.RecipeID(len(fixtureIDs) + 1)
		fixtureIDs[key] = id
	}
	return id
}

// meal builds a planned meal of one serving of the fixture recipe with the
// given key.
func meal(mealType, key string, opts ...mealOption) domain.Meal {
	id := recipeID(key)
	m := domain.Meal{MealType: mealType, RecipeID: &id, Servings: 1}
	for _, opt := range opts {
		opt(&m)
	}
	return m
}

// placeholder builds a meal that has a name in place of a recipe.
func placeholder(mealType, name string, opts ...mealOption) domain.Meal {
	m := domain.Meal{MealType: mealType, PlaceholderName: name, Servings: 1}
	for _, opt := range opts {
		opt(&m)
	}
	return m
}

func withServings(s float64) mealOption {
	return func(m *domain.Meal) { m.Servings = s }
}

// testRecipe builds a recipe: its id from key, Name from key in title case, and
// ingredients parsed with ParseIngredient so fixtures cannot drift from real
// parsing. Its macros are an override of zeros, so they add nothing but are
// known: see withMacros and withUnknownMacros.
func testRecipe(t *testing.T, key string, servings float64, ingredients ...string) domain.Recipe {
	t.Helper()

	name := strings.NewReplacer("-", " ", "_", " ").Replace(key)
	recipe := domain.Recipe{
		ID:            recipeID(key),
		Name:          titleCase(name),
		Servings:      servings,
		MacroOverride: &domain.Macros{},
	}
	for _, text := range ingredients {
		ingredient, warnings := domain.ParseIngredient(text)
		if len(warnings) != 0 {
			t.Fatalf("fixture ingredient %q: %+v", text, warnings)
		}
		recipe.Ingredients = append(recipe.Ingredients, ingredient)
	}
	return recipe
}

// withName gives the recipe a name of its own, for names key can't express.
func withName(r domain.Recipe, name string) domain.Recipe {
	r.Name = name
	return r
}

// withMacros sets the recipe's per-serving macros, as its macro override.
func withMacros(r domain.Recipe, m domain.Macros) domain.Recipe {
	r.MacroOverride = &m
	return r
}

// withUnknownMacros drops the recipe's macro override. With no ingredient
// counted, its macros are unknown.
func withUnknownMacros(r domain.Recipe) domain.Recipe {
	r.MacroOverride = nil
	return r
}

// withDescription sets the recipe's description.
func withDescription(r domain.Recipe, description string) domain.Recipe {
	r.Description = description
	return r
}

// assemble assembles the view of the plan and the recipes, sorting names A-Z
// ignoring case.
func assemble(plan *domain.Plan, recipes ...domain.Recipe) *domain.PlanView {
	return domain.Assemble(plan, recipes, ignoringCase)
}

func ignoringCase(a, b string) int {
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// warning builds the Warning raised with code at location.
func warning(code diagnostics.Code, location domain.Location, message string) domain.Warning {
	return domain.Warning{Severity: diagnostics.Warning, Code: code, Location: location, Message: message}
}

// mealAt is the location of the meal at the given indexes in the plan.
func mealAt(day, meal int) domain.Location {
	return domain.Location{Day: domain.Some(day), Meal: domain.Some(meal)}
}

// recipeAt is the location of the meal at the given indexes, which uses the
// fixture recipe with the given key.
func recipeAt(key string, day, meal int) domain.Location {
	location := mealAt(day, meal)
	location.RecipeID = domain.Some(recipeID(key))
	return location
}

// assertWarnings fails the test unless got is exactly want, in order.
func assertWarnings(t *testing.T, got, want []domain.Warning) {
	t.Helper()

	if !slices.Equal(got, want) {
		t.Errorf("warnings =\n  %+v\nwant\n  %+v", got, want)
	}
}

// groceryItem returns the grocery item named name, failing the test if the
// view has none.
func groceryItem(t *testing.T, view *domain.PlanView, name string) domain.GroceryItem {
	t.Helper()

	for _, item := range view.Groceries.Items {
		if item.Name == name {
			return item
		}
	}
	t.Fatalf("no grocery item %q in %+v", name, view.Groceries.Items)
	return domain.GroceryItem{}
}

// titleCase capitalises each word of a fixture name.
func titleCase(s string) string {
	words := strings.Fields(s)
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}
