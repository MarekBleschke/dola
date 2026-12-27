package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
)

// fakeFoodStore keeps foods in memory and, like the database, refuses a second
// food with the same barcode.
type fakeFoodStore struct {
	foods  []domain.Food
	nextID domain.FoodID
	// usedBy counts the recipes using each food.
	usedBy map[domain.FoodID]int
}

func (f *fakeFoodStore) ListFoods(context.Context) ([]domain.Food, error) {
	return slices.Clone(f.foods), nil
}

func (f *fakeFoodStore) Food(_ context.Context, id domain.FoodID) (domain.Food, error) {
	for _, food := range f.foods {
		if food.ID == id {
			return food, nil
		}
	}
	return domain.Food{}, app.ErrFoodNotFound
}

func (f *fakeFoodStore) FoodByBarcode(_ context.Context, gtin14 string) (domain.Food, bool, error) {
	for _, food := range f.foods {
		if food.Barcode == gtin14 {
			return food, true, nil
		}
	}
	return domain.Food{}, false, nil
}

func (f *fakeFoodStore) FoodByCatalogKey(_ context.Context, key string) (domain.Food, bool, error) {
	for _, food := range f.foods {
		if food.CatalogKey == key {
			return food, true, nil
		}
	}
	return domain.Food{}, false, nil
}

func (f *fakeFoodStore) taken(food domain.Food) bool {
	return food.Barcode != "" && slices.ContainsFunc(f.foods, func(other domain.Food) bool {
		return other.ID != food.ID && other.Barcode == food.Barcode
	})
}

func (f *fakeFoodStore) CreateFood(_ context.Context, food domain.Food) (domain.Food, error) {
	if f.taken(food) {
		return domain.Food{}, app.ErrFoodBarcodeTaken
	}
	f.nextID++
	food.ID, food.Revision = f.nextID, 1
	f.foods = append(f.foods, food)
	return food, nil
}

func (f *fakeFoodStore) UpdateFood(_ context.Context, food domain.Food, revision int64) (domain.Food, error) {
	if f.taken(food) {
		return domain.Food{}, app.ErrFoodBarcodeTaken
	}
	at := slices.IndexFunc(f.foods, func(other domain.Food) bool { return other.ID == food.ID })
	if at < 0 {
		return domain.Food{}, app.ErrFoodNotFound
	}
	if f.foods[at].Revision != revision {
		return domain.Food{}, app.ErrStaleFood
	}
	food.Revision = revision + 1
	f.foods[at] = food
	return food, nil
}

func (f *fakeFoodStore) RecipesUsingFood(_ context.Context, id domain.FoodID) (int, error) {
	if !slices.ContainsFunc(f.foods, func(other domain.Food) bool { return other.ID == id }) {
		return 0, app.ErrFoodNotFound
	}
	return f.usedBy[id], nil
}

func (f *fakeFoodStore) DeleteFood(_ context.Context, id domain.FoodID) (int, error) {
	at := slices.IndexFunc(f.foods, func(other domain.Food) bool { return other.ID == id })
	if at < 0 {
		return 0, app.ErrFoodNotFound
	}
	f.foods = slices.Delete(f.foods, at, at+1)
	return f.usedBy[id], nil
}

func newFoods(t *testing.T) (*app.Foods, *fakeFoodStore) {
	t.Helper()
	compare, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeFoodStore{}
	return app.NewFoods(store, (*fakeCatalog)(nil), nil, compare), store
}

func food(name string) domain.Food {
	return domain.Food{Name: name, Basis: domain.BasisGrams, Macros: domain.Macros{Calories: 100}}
}

func foodNames(foods []domain.Food) []string {
	var result []string
	for _, f := range foods {
		result = append(result, f.Name)
	}
	return result
}

func TestCreatingAFoodTidiesItAndStoresItsBarcodeAsGTIN14(t *testing.T) {
	foods, _ := newFoods(t)
	draft := food("  Jogurt ")
	draft.Barcode = "5900259000002"

	created, err := foods.Create(t.Context(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.Name != "Jogurt" || created.Barcode != "05900259000002" || created.Portions == nil {
		t.Errorf("Create() = %+v", created)
	}
	read, err := foods.Get(t.Context(), created.ID)
	if err != nil || read.Name != "Jogurt" {
		t.Errorf("Get() = %+v, %v", read, err)
	}
}

func TestAnInvalidFoodIsRefusedWithEveryProblem(t *testing.T) {
	foods, store := newFoods(t)
	_, err := foods.Create(t.Context(), "", domain.Food{Basis: domain.BasisGrams, Portions: []domain.Portion{{Name: "szt", Amount: 0}}})

	var invalid *app.InvalidFoodError
	if !errors.As(err, &invalid) || len(invalid.Problems) != 2 {
		t.Fatalf("Create() error = %v, want two problems", err)
	}
	if len(store.foods) != 0 {
		t.Errorf("stored %v", store.foods)
	}
}

func TestABarcodeBelongsToAtMostOneFood(t *testing.T) {
	foods, _ := newFoods(t)
	first := food("Jogurt naturalny")
	first.Barcode = "5900259000002"
	if _, err := foods.Create(t.Context(), "", first); err != nil {
		t.Fatal(err)
	}
	second := food("Jogurt grecki")
	second.Barcode = "05900259000002"

	_, err := foods.Create(t.Context(), "", second)

	var invalid *app.InvalidFoodError
	if !errors.As(err, &invalid) {
		t.Fatalf("Create() error = %v, want InvalidFoodError", err)
	}
	want := "Jogurt naturalny already has this barcode."
	if got := invalid.Problems; len(got) != 1 || got[0].Location != "barcode" || got[0].Message != want {
		t.Errorf("problems = %+v, want barcode: %q", got, want)
	}
}

func TestAFoodKeepsItsOwnBarcodeWhenUpdated(t *testing.T) {
	foods, _ := newFoods(t)
	draft := food("Jogurt")
	draft.Barcode = "5900259000002"
	created, err := foods.Create(t.Context(), "", draft)
	if err != nil {
		t.Fatal(err)
	}
	draft.Name = "Jogurt naturalny"
	draft.Portions = []domain.Portion{{Name: "kubek", Amount: 150}}

	updated, err := foods.Update(t.Context(), created.ID, created.Revision, draft)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID || updated.Name != "Jogurt naturalny" || len(updated.Portions) != 1 {
		t.Errorf("Update() = %+v", updated)
	}
}

func TestAnUpdateOfAnOldRevisionIsRefusedBeforeItsProblems(t *testing.T) {
	foods, _ := newFoods(t)
	created, err := foods.Create(t.Context(), "", food("Kefir"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := foods.Update(t.Context(), created.ID, created.Revision, food("Kefir 2%")); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"Kefir bio", ""} {
		if _, err := foods.Update(t.Context(), created.ID, created.Revision, food(name)); !errors.Is(err, app.ErrStaleFood) {
			t.Errorf("Update(%q) error = %v, want ErrStaleFood", name, err)
		}
	}
	if read, err := foods.Get(t.Context(), created.ID); err != nil || read.Name != "Kefir 2%" {
		t.Errorf("Get() = %+v, %v; want the first update kept", read, err)
	}
}

func TestABarcodeTakenWhileSavingIsRefusedToo(t *testing.T) {
	store := &fakeFoodStore{foods: []domain.Food{{ID: 7, Name: "Jogurt", Basis: domain.BasisGrams, Barcode: "05900259000002"}}, nextID: 7}
	draft := food("Kefir")
	draft.Barcode = "5900259000002"
	// The use case's own check sees no clash when the other food arrives late.
	racing := &lateBarcodeStore{fakeFoodStore: store}

	_, err := app.NewFoods(racing, (*fakeCatalog)(nil), nil, func(a, b string) int { return 0 }).Create(t.Context(), "", draft)

	var invalid *app.InvalidFoodError
	if !errors.As(err, &invalid) || invalid.Problems[0].Message != "Another food already has this barcode." {
		t.Errorf("Create() error = %+v, want the barcode refused", err)
	}
}

type lateBarcodeStore struct{ *fakeFoodStore }

func (lateBarcodeStore) FoodByBarcode(context.Context, string) (domain.Food, bool, error) {
	return domain.Food{}, false, nil
}

func TestUpdatingOrDeletingAMissingFoodSaysSo(t *testing.T) {
	foods, _ := newFoods(t)
	if _, err := foods.Update(t.Context(), 99, 1, food("Kefir")); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("Update() error = %v, want ErrFoodNotFound", err)
	}
	if _, err := foods.RecipesUsing(t.Context(), 99); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("RecipesUsing() error = %v, want ErrFoodNotFound", err)
	}
	if _, err := foods.Delete(t.Context(), 99); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("Delete() error = %v, want ErrFoodNotFound", err)
	}
}

func TestDeletingAFoodRemovesItAndSaysHowManyRecipesItUnlinked(t *testing.T) {
	foods, store := newFoods(t)
	created, err := foods.Create(t.Context(), "", food("Kefir"))
	if err != nil {
		t.Fatal(err)
	}
	store.usedBy = map[domain.FoodID]int{created.ID: 3}
	if using, err := foods.RecipesUsing(t.Context(), created.ID); err != nil || using != 3 {
		t.Errorf("RecipesUsing() = %d, %v; want 3", using, err)
	}
	unlinked, err := foods.Delete(t.Context(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unlinked != 3 {
		t.Errorf("Delete() unlinked %d recipes, want 3", unlinked)
	}
	if _, err := foods.Get(t.Context(), created.ID); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("Get() error = %v, want ErrFoodNotFound", err)
	}
}

func TestSearchingFoodsMatchesWordPrefixesAndSortsByName(t *testing.T) {
	foods, _ := newFoods(t)
	for _, name := range []string{"Ser żółty", "Płatki owsiane", "Płatki kukurydziane", "Żurek", "Zupa"} {
		if _, err := foods.Create(t.Context(), "", food(name)); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"Płatki kukurydziane", "Płatki owsiane", "Ser żółty", "Zupa", "Żurek"}},
		{"plat", []string{"Płatki kukurydziane", "Płatki owsiane"}},
		{"ows plat", []string{"Płatki owsiane"}},
		{"ZOLTY", []string{"Ser żółty"}},
		{"ryż", nil},
	}
	for _, tt := range tests {
		got, err := foods.Search(t.Context(), tt.query)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(foodNames(got), tt.want) {
			t.Errorf("Search(%q) = %v, want %v", tt.query, foodNames(got), tt.want)
		}
	}
}
