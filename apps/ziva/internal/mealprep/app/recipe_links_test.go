package app_test

import (
	"context"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// knownFoods are the foods that exist, by id.
type knownFoods map[domain.FoodID]domain.Food

func (k knownFoods) Resolve(_ context.Context, ref app.FoodReference) (domain.Food, error) {
	food, found := k[ref.ID]
	if !found {
		return domain.Food{}, app.ErrFoodNotFound
	}
	return food, nil
}

// noTransactions runs work as it is, for stores with nothing to roll back.
type noTransactions struct{}

func (noTransactions) InTransaction(ctx context.Context, work func(context.Context) error) error {
	return work(ctx)
}

var rolledOats = domain.Food{
	ID: 7, Name: "Rolled oats", Basis: domain.BasisGrams,
	Macros:   domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
	Portions: []domain.Portion{},
}

func porridgeDraft(link domain.FoodID) app.RecipeDraft {
	return app.RecipeDraft{
		Name:     "Porridge",
		Servings: servings(2),
		Ingredients: []app.IngredientDraft{
			{Amount: 1, Unit: "pinch", Name: "salt"},
			{Amount: 200, Unit: "g", Name: "oats", Food: app.FoodReference{ID: link}},
		},
	}
}

// A draft names a food by id only; the saved recipe holds the whole food, so
// its computed macros follow.
func TestSavingALinkedIngredientLinksItsWholeFood(t *testing.T) {
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{rolledOats.ID: rolledOats}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)

	got, err := recipes.Create(context.Background(), "", porridgeDraft(rolledOats.ID))
	if err != nil {
		t.Fatal(err)
	}

	if food := got.Ingredients[1].Food; food == nil || !reflect.DeepEqual(*food, rolledOats) {
		t.Errorf("oats link to %+v, want %+v", food, rolledOats)
	}
	if macros, known := got.Macros(); !known || macros != rolledOats.Macros {
		t.Errorf("Macros() = %+v, %v; want the oats' macros per serving", macros, known)
	}
}

func TestLinkingAFoodThatIsGoneIsAProblem(t *testing.T) {
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)

	_, err := recipes.Create(context.Background(), "", porridgeDraft(99))

	want := map[string]string{"ingredients[1].foodId": "That food no longer exists. Search for another, or choose Don't count."}
	if got := problems(t, err); !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}

// fakeLinkMemory remembers each name's most recent link in memory.
type fakeLinkMemory struct {
	links domain.RememberedLinks
}

func (f *fakeLinkMemory) RememberedLinks(context.Context) (domain.RememberedLinks, error) {
	return maps.Clone(f.links), nil
}

func (f *fakeLinkMemory) RememberLinks(_ context.Context, links []domain.IngredientLink) error {
	if f.links == nil {
		f.links = domain.RememberedLinks{}
	}
	for _, link := range links {
		f.links[link.Name] = link.Food
	}
	return nil
}

func TestATypedIngredientLinksToTheFoodItsNameWasLinkedTo(t *testing.T) {
	memory := &fakeLinkMemory{links: domain.RememberedLinks{"oats": rolledOats.ID}}
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{rolledOats.ID: rolledOats}, memory, noTransactions{}, nil, strings.Compare)
	draft := porridgeDraft(0)
	draft.Ingredients[1].Name = "Oats"
	draft.Ingredients[1].Food = app.FoodReference{}

	got, err := recipes.Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}

	if food := got.Ingredients[1].Food; food == nil || !reflect.DeepEqual(*food, rolledOats) {
		t.Errorf("Oats link to %+v, want %+v", food, rolledOats)
	}
	if food := got.Ingredients[0].Food; food != nil {
		t.Errorf("salt links to %+v, want no food", food)
	}
}

func TestSavingRemembersNewLinksAndUnlinkingByHandSticks(t *testing.T) {
	ctx := context.Background()
	memory := &fakeLinkMemory{}
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{rolledOats.ID: rolledOats}, memory, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", porridgeDraft(rolledOats.ID))
	if err != nil {
		t.Fatal(err)
	}
	if want := (domain.RememberedLinks{"oats": rolledOats.ID}); !reflect.DeepEqual(memory.links, want) {
		t.Errorf("remembered %v, want %v", memory.links, want)
	}

	unlinked := porridgeDraft(0)
	unlinked.Ingredients[1].Food = app.FoodReference{}
	got, err := recipes.Update(ctx, created.ID, created.Revision, unlinked)
	if err != nil {
		t.Fatal(err)
	}

	if food := got.Ingredients[1].Food; food != nil {
		t.Errorf("oats link to %+v after unlinking, want no food", food)
	}
	if want := (domain.RememberedLinks{"oats": rolledOats.ID}); !reflect.DeepEqual(memory.links, want) {
		t.Errorf("remembered %v after unlinking, want %v", memory.links, want)
	}
}
