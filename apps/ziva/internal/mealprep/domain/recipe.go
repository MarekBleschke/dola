package domain

import (
	"fmt"
	"strings"

	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
)

// RecipeID identifies a recipe. A recipe keeps it when renamed.
type RecipeID int64

// Recipe is a dish in the library that plans can use.
type Recipe struct {
	// ID is the recipe's identity.
	ID RecipeID
	// Name is the human-readable recipe name.
	Name string
	// Servings is the recipe's serving count: how many servings it makes.
	// Fractions are allowed.
	Servings float64
	// Tags are optional categorization labels.
	Tags []string
	// MacroOverride is the macro override: per-serving macros typed by hand
	// that replace the computed macros as one set. Nil when there is none.
	MacroOverride *Macros
	// Ingredients is the list of ingredients for this recipe.
	Ingredients []Ingredient

	// Description is free-form markdown explaining how to cook the recipe.
	// Empty when the recipe has none.
	Description string

	// VariantGroup is the variant group the recipe belongs to, nil when it
	// stands alone. Saving a recipe needs only its ID.
	VariantGroup *VariantGroup
}

// Tidied returns the recipe with the space around its text removed and its tags
// reduced to one of each, ignoring case. Tags and Ingredients are never nil.
func (r Recipe) Tidied() Recipe {
	r.Name = strings.TrimSpace(r.Name)

	tags := make([]string, 0, len(r.Tags))
	seen := map[string]bool{}
	for _, tag := range r.Tags {
		tag = strings.TrimSpace(tag)
		if key := strings.ToLower(tag); tag != "" && !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	r.Tags = tags

	ingredients := make([]Ingredient, 0, len(r.Ingredients))
	for _, ingredient := range r.Ingredients {
		ingredient.Name = strings.TrimSpace(ingredient.Name)
		ingredient.Unit = strings.TrimSpace(ingredient.Unit)
		ingredients = append(ingredients, ingredient)
	}
	r.Ingredients = ingredients
	return r
}

// Validate reports every problem that stops the recipe being saved. Locations
// are paths into the recipe document.
func (r Recipe) Validate() *diagnostics.Report[string] {
	report := &diagnostics.Report[string]{}
	if strings.TrimSpace(r.Name) == "" {
		report.Fail("name", "Enter a recipe name.")
	}
	if r.Servings <= 0 {
		report.Fail("servings", "Servings must be more than 0.")
	}
	for i, ingredient := range r.Ingredients {
		if ingredient.Amount <= 0 {
			report.Fail(fmt.Sprintf("ingredients[%d].amount", i), "Enter an amount above 0.")
		}
		if strings.TrimSpace(ingredient.Name) == "" {
			report.Fail(fmt.Sprintf("ingredients[%d].name", i), "Enter an ingredient name.")
		}
	}
	return report
}

// Macros returns the recipe's macros per serving: its macro override when it
// has one, otherwise its computed macros. They are unknown, reported as false,
// when there is no override and no ingredient is counted.
func (r Recipe) Macros() (Macros, bool) {
	if r.MacroOverride != nil {
		return *r.MacroOverride, true
	}
	computed := r.Computed()
	return computed.Macros, computed.Known()
}

// Ingredient is a row in a recipe, sized for the recipe's serving count.
type Ingredient struct {
	// Name is the ingredient name (e.g., "spaghetti", "large eggs").
	Name string
	// Amount is how much the recipe calls for at its own serving count.
	Amount float64
	// Unit is the measurement unit (e.g., "g", "kg", "ml"). Empty when the amount has no unit.
	Unit string
	// Food is the food a linked ingredient names, nil for an unlinked one.
	// Saving a recipe needs only its ID.
	Food *Food
}

// Macros holds calories, protein, carbs and fat. A recipe's are per serving; a
// meal's are scaled to its servings, a day's are a total and a plan's an average.
type Macros struct {
	// Protein in grams.
	Protein float64
	// Carbs in grams.
	Carbs float64
	// Fat in grams.
	Fat float64
	// Calories, as a recipe states them.
	Calories float64
}

// Scale returns the macros for the given number of servings.
func (m Macros) Scale(servings float64) Macros {
	return Macros{
		Protein:  m.Protein * servings,
		Carbs:    m.Carbs * servings,
		Fat:      m.Fat * servings,
		Calories: m.Calories * servings,
	}
}

// divide returns the macros divided by n, for averages. It divides rather than
// scaling by 1/n, which can round a value sitting on a half the other way.
func (m Macros) divide(n float64) Macros {
	return Macros{
		Protein:  m.Protein / n,
		Carbs:    m.Carbs / n,
		Fat:      m.Fat / n,
		Calories: m.Calories / n,
	}
}

// add returns the sum of two sets of macros.
func (m Macros) add(other Macros) Macros {
	return Macros{
		Protein:  m.Protein + other.Protein,
		Carbs:    m.Carbs + other.Carbs,
		Fat:      m.Fat + other.Fat,
		Calories: m.Calories + other.Calories,
	}
}
