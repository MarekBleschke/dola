package store_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

var _ app.IngredientLinkMemory = (*store.IngredientLinks)(nil)

func TestANameRemembersTheFoodItWasLinkedToMostRecently(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	foods := store.NewFoods(db)
	first, err := foods.CreateFood(ctx, unbarcoded())
	if err != nil {
		t.Fatal(err)
	}
	second, err := foods.CreateFood(ctx, unbarcoded())
	if err != nil {
		t.Fatal(err)
	}
	links := store.NewIngredientLinks(db)

	for _, made := range [][]domain.IngredientLink{
		{{Name: "oats", Food: first.ID}, {Name: "płatki", Food: second.ID}},
		{{Name: "oats", Food: second.ID}},
		{{Name: "płatki", Food: first.ID}, {Name: "oats", Food: first.ID}},
		{{Name: "płatki", Food: second.ID}},
	} {
		if err := links.RememberLinks(ctx, made); err != nil {
			t.Fatal(err)
		}
	}

	got, err := links.RememberedLinks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.RememberedLinks{"oats": first.ID, "płatki": second.ID}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RememberedLinks() = %v, want %v", got, want)
	}
}

func TestADeletedFoodDropsOutOfTheRememberedLinks(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	foods := store.NewFoods(db)
	first, err := foods.CreateFood(ctx, unbarcoded())
	if err != nil {
		t.Fatal(err)
	}
	second, err := foods.CreateFood(ctx, unbarcoded())
	if err != nil {
		t.Fatal(err)
	}
	links := store.NewIngredientLinks(db)
	if err := links.RememberLinks(ctx, []domain.IngredientLink{{Name: "oats", Food: first.ID}, {Name: "bran", Food: second.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := links.RememberLinks(ctx, []domain.IngredientLink{{Name: "oats", Food: second.ID}}); err != nil {
		t.Fatal(err)
	}

	if _, err := foods.DeleteFood(ctx, second.ID); err != nil {
		t.Fatal(err)
	}

	got, err := links.RememberedLinks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// oats falls back on the food it was linked to before; bran is forgotten.
	want := domain.RememberedLinks{"oats": first.ID}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RememberedLinks() = %v, want %v", got, want)
	}
}

// unbarcoded is a food any number of which can be stored.
func unbarcoded() domain.Food {
	food := oatsFood()
	food.Barcode = ""
	return food
}
