package domain

// IngredientLink is a link made between an ingredient name and a food. Name is
// the name's key, as IngredientNameKey gives it.
type IngredientLink struct {
	Name string
	Food FoodID
}

// RememberedLinks holds the remembered ingredient-name links: for each name
// key, the food that name was linked to most recently.
type RememberedLinks map[string]FoodID

// IngredientNameKey is the key a name's links are remembered under, the same
// for names that differ only in case.
func IngredientNameKey(name string) string {
	return NameKey(name)
}

// AutoLinked returns the recipe with each unlinked ingredient that is new to
// it linked to the food its name was linked to most recently. An ingredient is
// new when no ingredient in previous, the version being replaced, had its name;
// the rest keep a link removed by hand removed. Links the recipe makes itself
// are more recent than remembered.
func (r Recipe) AutoLinked(previous []Ingredient, remembered RememberedLinks) Recipe {
	links := make(RememberedLinks, len(remembered))
	for name, food := range remembered {
		links[name] = food
	}
	for _, link := range r.NewLinks(previous) {
		links[link.Name] = link.Food
	}
	had := ingredientNames(previous)

	ingredients := make([]Ingredient, 0, len(r.Ingredients))
	for _, ingredient := range r.Ingredients {
		key := IngredientNameKey(ingredient.Name)
		if food, ok := links[key]; ok && ingredient.Food == nil && !had[key] {
			ingredient.Food = &Food{ID: food}
		}
		ingredients = append(ingredients, ingredient)
	}
	r.Ingredients = ingredients
	return r
}

// NewLinks returns the links the recipe's ingredients make that previous, the
// version being replaced, didn't have, in ingredient order and each once.
func (r Recipe) NewLinks(previous []Ingredient) []IngredientLink {
	seen := map[IngredientLink]bool{}
	for _, ingredient := range previous {
		if ingredient.Food != nil {
			seen[IngredientLink{Name: IngredientNameKey(ingredient.Name), Food: ingredient.Food.ID}] = true
		}
	}
	var links []IngredientLink
	for _, ingredient := range r.Ingredients {
		if ingredient.Food == nil {
			continue
		}
		link := IngredientLink{Name: IngredientNameKey(ingredient.Name), Food: ingredient.Food.ID}
		if !seen[link] {
			seen[link] = true
			links = append(links, link)
		}
	}
	return links
}

func ingredientNames(ingredients []Ingredient) map[string]bool {
	names := make(map[string]bool, len(ingredients))
	for _, ingredient := range ingredients {
		names[IngredientNameKey(ingredient.Name)] = true
	}
	return names
}
