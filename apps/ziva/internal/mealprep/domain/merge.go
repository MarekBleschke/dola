package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// mealIngredients groups scaled ingredients with the recipe they belong to.
type mealIngredients struct {
	// Recipe is the recipe these ingredients belong to. Merging tells recipes
	// apart by id, so two that share a name stay separate shares.
	Recipe *Recipe
	// Location is the meal the ingredients are for.
	Location    Location
	Ingredients []Ingredient
}

// unitClash is two units of one ingredient name that differ only in
// capitalisation and were therefore not merged.
type unitClash struct {
	// location is the ingredient that brought in the second spelling.
	location Location
	message  string
}

// mergeKey identifies one grocery item while merging.
type mergeKey struct {
	name string // normalized ingredient name
	unit string // base unit
}

// mergedItem is a grocery item being totalled, in its base unit.
type mergedItem struct {
	amount    float64
	perRecipe map[RecipeID]float64
}

// mergeIngredients combines the ingredients of all meals into grocery items,
// one per ingredient name and base unit. Shares are ordered A-Z by recipe, and
// items by name, then unit. Names compare calls equal fall back on their bytes,
// so the order never varies. Each unit clash is returned once.
func mergeIngredients(meals []mealIngredients, compare CompareNames) ([]GroceryItem, []unitClash) {
	merged := make(map[mergeKey]*mergedItem)
	var keys []mergeKey // in first-seen order
	var clashes []unitClash
	recipeNames := make(map[RecipeID]string)
	spellings := make(map[string][]string) // units as written, per ingredient name

	for _, meal := range meals {
		id := meal.Recipe.ID
		recipeNames[id] = meal.Recipe.Name
		for i, ingredient := range meal.Ingredients {
			amount, unit := toBaseUnit(ingredient.Amount, ingredient.Unit)
			key := mergeKey{name: strings.ToLower(strings.TrimSpace(ingredient.Name)), unit: unit}

			if !slices.Contains(spellings[key.name], ingredient.Unit) {
				for _, earlier := range spellings[key.name] {
					unitA, unitB, found := clash(earlier, ingredient.Unit)
					if !found {
						continue
					}
					message := unitCaseWarning(key.name, unitA, unitB)
					if !slices.ContainsFunc(clashes, func(c unitClash) bool { return c.message == message }) {
						location := meal.Location
						location.Ingredient = Some(i)
						clashes = append(clashes, unitClash{location: location, message: message})
					}
				}
				spellings[key.name] = append(spellings[key.name], ingredient.Unit)
			}

			item, seen := merged[key]
			if !seen {
				item = &mergedItem{perRecipe: make(map[RecipeID]float64)}
				merged[key] = item
				keys = append(keys, key)
			}
			item.amount += amount
			item.perRecipe[id] += amount
		}
	}

	items := make([]GroceryItem, 0, len(keys))
	for _, key := range keys {
		item := merged[key]
		shares := make([]RecipeShare, 0, len(item.perRecipe))
		for id, amount := range item.perRecipe {
			shares = append(shares, RecipeShare{RecipeID: id, RecipeName: recipeNames[id], Amount: amount, Unit: key.unit})
		}
		slices.SortFunc(shares, func(a, b RecipeShare) int {
			return compareRecipes(compare, recipeKey{a.RecipeName, a.RecipeID}, recipeKey{b.RecipeName, b.RecipeID})
		})

		items = append(items, GroceryItem{Name: key.name, Amount: item.amount, Unit: key.unit, Recipes: shares})
	}

	slices.SortFunc(items, func(a, b GroceryItem) int {
		return cmp.Or(compare(a.Name, b.Name), strings.Compare(a.Name, b.Name), strings.Compare(a.Unit, b.Unit))
	})

	return items, clashes
}

// clash finds two units that differ only in capitalisation and were kept apart,
// and returns the spellings to name. Base units that nearly match name the grocery
// items that came apart, as with kg beside G. Otherwise the units as written do,
// as with Kg beside kg. Spellings that convert to one base unit, such as L and l,
// merge, so nothing is left to catch.
func clash(unitA, unitB string) (spellingA, spellingB string, found bool) {
	_, baseA := toBaseUnit(0, unitA)
	_, baseB := toBaseUnit(0, unitB)
	switch {
	case baseA == baseB:
		return "", "", false
	case strings.EqualFold(baseA, baseB):
		return baseA, baseB, true
	case strings.EqualFold(unitA, unitB):
		return unitA, unitB, true
	default:
		return "", "", false
	}
}

// unitCaseWarning describes two spellings of one unit that differ only in
// capitalisation, naming them in the same order whichever was seen first.
func unitCaseWarning(name, unitA, unitB string) string {
	first, second := min(unitA, unitB), max(unitA, unitB)
	return fmt.Sprintf(
		"ingredient name %q appears with units %q and %q, which differ only in capitalisation; they are listed separately",
		name, first, second,
	)
}
