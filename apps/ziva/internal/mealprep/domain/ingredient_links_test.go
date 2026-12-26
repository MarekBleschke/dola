package domain_test

import (
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// linkedFoods returns the id each ingredient links to, 0 for an unlinked one.
func linkedFoods(r domain.Recipe) []domain.FoodID {
	ids := make([]domain.FoodID, 0, len(r.Ingredients))
	for _, ingredient := range r.Ingredients {
		id := domain.FoodID(0)
		if ingredient.Food != nil {
			id = ingredient.Food.ID
		}
		ids = append(ids, id)
	}
	return ids
}

func TestANewUnlinkedIngredientLinksToItsRememberedFoodIgnoringCase(t *testing.T) {
	recipe := withUnknownMacros(testRecipe(t, "porridge", 1, "50g Płatki Owsiane", "1pinch salt"))

	got := recipe.AutoLinked(nil, domain.RememberedLinks{"płatki owsiane": 7})

	if want := []domain.FoodID{7, 0}; !reflect.DeepEqual(linkedFoods(got), want) {
		t.Errorf("linked foods = %v, want %v", linkedFoods(got), want)
	}
}

func TestAutoLinkingLeavesLinkedIngredientsAlone(t *testing.T) {
	recipe := linked(withUnknownMacros(testRecipe(t, "porridge", 1, "50g oats")), 0, oatFood)

	got := recipe.AutoLinked(nil, domain.RememberedLinks{"oats": 9})

	if want := []domain.FoodID{oatFood.ID}; !reflect.DeepEqual(linkedFoods(got), want) {
		t.Errorf("linked foods = %v, want %v", linkedFoods(got), want)
	}
}

func TestAnIngredientTheRecipeAlreadyHadStaysUnlinked(t *testing.T) {
	// Unlinking by hand keeps the name remembered, so the next save mustn't
	// link the row again.
	previous := testRecipe(t, "porridge", 1, "50g OATS").Ingredients
	recipe := withUnknownMacros(testRecipe(t, "porridge", 1, "60g oats", "200ml milk"))

	got := recipe.AutoLinked(previous, domain.RememberedLinks{"oats": 1, "milk": 2})

	if want := []domain.FoodID{0, 2}; !reflect.DeepEqual(linkedFoods(got), want) {
		t.Errorf("linked foods = %v, want %v", linkedFoods(got), want)
	}
}

func TestALinkMadeInTheSameSaveIsTheMostRecent(t *testing.T) {
	recipe := linked(withUnknownMacros(testRecipe(t, "porridge", 1, "50g oats", "1tbsp Oats")), 0, oatFood)

	got := recipe.AutoLinked(nil, domain.RememberedLinks{"oats": 9})

	if want := []domain.FoodID{oatFood.ID, oatFood.ID}; !reflect.DeepEqual(linkedFoods(got), want) {
		t.Errorf("linked foods = %v, want %v", linkedFoods(got), want)
	}
}

func TestNewLinksAreTheLinksThePreviousVersionDidNotHave(t *testing.T) {
	previous := linked(linked(testRecipe(t, "porridge", 1, "50g oats", "200ml milk", "1tbsp honey"), 0, oatFood), 1, milkFood).Ingredients
	otherOats := domain.Food{ID: 5, Name: "Other oats"}
	recipe := testRecipe(t, "porridge", 1, "50g OATS", "200ml milk", "1tbsp honey", "100ml Mleko")
	recipe = linked(linked(linked(recipe, 0, oatFood), 1, otherOats), 3, milkFood)

	got := recipe.NewLinks(previous)

	want := []domain.IngredientLink{{Name: "milk", Food: 5}, {Name: "mleko", Food: milkFood.ID}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("NewLinks() = %+v, want %+v", got, want)
	}
}
