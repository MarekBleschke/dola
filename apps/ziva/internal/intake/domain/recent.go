package domain

import (
	"fmt"
	"strings"
)

// RecentLimit is how many recently used entries a meal type offers.
const RecentLimit = 20

// Source names what an entry was made from, so that entries of the same food,
// recipe or calorie entry name count as one thing: the food or recipe it was
// copied from, else its name ignoring case.
func (e Entry) Source() string {
	name := strings.ToLower(strings.TrimSpace(e.Name()))
	switch e.Kind() {
	case KindFood:
		if e.Food.FoodID != 0 {
			return fmt.Sprintf("food:%d", e.Food.FoodID)
		}
		return "food-name:" + name
	case KindRecipe:
		if e.Recipe.RecipeID != 0 {
			return fmt.Sprintf("recipe:%d", e.Recipe.RecipeID)
		}
		return "recipe-name:" + name
	}
	return "calorie:" + name
}

// Recent picks the recently used entries out of entries, which are newest
// first: the latest entry of each source, newest first, at most RecentLimit.
func Recent(entries []Entry) []Entry {
	seen := map[string]bool{}
	recent := []Entry{}
	for _, entry := range entries {
		source := entry.Source()
		if seen[source] {
			continue
		}
		seen[source] = true
		recent = append(recent, entry)
		if len(recent) == RecentLimit {
			break
		}
	}
	return recent
}
