package app_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/collation"
)

// fakeRecipeStore keeps recipe documents in memory.
type fakeRecipeStore struct {
	documents map[domain.RecipeID]app.RecipeDocument
	groups    map[domain.VariantGroupID]string
	plans     *fakePlanStore
	nextID    domain.RecipeID
	err       error
}

func newFakeRecipeStore() *fakeRecipeStore {
	return &fakeRecipeStore{documents: map[domain.RecipeID]app.RecipeDocument{}, groups: map[domain.VariantGroupID]string{}, nextID: 1}
}

func (f *fakeRecipeStore) CreateRecipe(_ context.Context, recipe domain.Recipe) (app.RecipeDocument, error) {
	if f.err != nil {
		return app.RecipeDocument{}, f.err
	}
	if err := f.nameGroup(&recipe); err != nil {
		return app.RecipeDocument{}, err
	}
	recipe.ID = f.nextID
	f.nextID++
	document := app.RecipeDocument{Recipe: recipe, Revision: 1, UsedBy: []app.RecipeUse{}}
	f.documents[recipe.ID] = document
	return document, nil
}

func (f *fakeRecipeStore) Recipe(_ context.Context, id domain.RecipeID) (app.RecipeDocument, error) {
	if f.err != nil {
		return app.RecipeDocument{}, f.err
	}
	document, found := f.documents[id]
	if !found {
		return app.RecipeDocument{}, app.ErrRecipeNotFound
	}
	document.VariantGroup = f.group(document.VariantGroup)
	return document, nil
}

// nameGroup gives the recipe's variant group its name, or refuses a group
// that doesn't exist, as the real store's foreign key does.
func (f *fakeRecipeStore) nameGroup(recipe *domain.Recipe) error {
	if recipe.VariantGroup == nil {
		return nil
	}
	if _, ok := f.groups[recipe.VariantGroup.ID]; !ok {
		return app.ErrVariantGroupNotFound
	}
	recipe.VariantGroup = f.group(recipe.VariantGroup)
	return nil
}

// group returns the group as it stands now, renamed or not.
func (f *fakeRecipeStore) group(group *domain.VariantGroup) *domain.VariantGroup {
	if group == nil {
		return nil
	}
	return &domain.VariantGroup{ID: group.ID, Name: f.groups[group.ID]}
}

func (f *fakeRecipeStore) UpdateRecipe(_ context.Context, recipe domain.Recipe, revision int64) (app.RecipeDocument, error) {
	if f.err != nil {
		return app.RecipeDocument{}, f.err
	}
	document, found := f.documents[recipe.ID]
	if !found {
		return app.RecipeDocument{}, app.ErrRecipeNotFound
	}
	if document.Revision != revision {
		return app.RecipeDocument{}, app.ErrStaleRecipe
	}
	if err := f.nameGroup(&recipe); err != nil {
		return app.RecipeDocument{}, err
	}
	document.Recipe = recipe
	document.Revision++
	f.documents[recipe.ID] = document
	return document, nil
}

// ListRecipes answers newest first, so a test sees the use case do the ordering.
func (f *fakeRecipeStore) ListRecipes(context.Context) ([]app.RecipeSummary, error) {
	if f.err != nil {
		return nil, f.err
	}
	ids := slices.Sorted(maps.Keys(f.documents))
	slices.Reverse(ids)
	summaries := make([]app.RecipeSummary, 0, len(ids))
	for _, id := range ids {
		document := f.documents[id]
		summaries = append(summaries, app.RecipeSummary{ID: id, Name: document.Name, VariantGroup: f.group(document.VariantGroup)})
	}
	return summaries, nil
}

func servings(n float64) *float64 { return &n }

func lentilSoup() app.RecipeDraft {
	return app.RecipeDraft{
		Name:          "Lentil soup",
		Servings:      servings(4),
		Tags:          []string{"soup", "vegan"},
		MacroOverride: &domain.Macros{Calories: 320, Protein: 18, Carbs: 45, Fat: 6},
		Ingredients: []app.IngredientDraft{
			{Amount: 500, Unit: "g", Name: "lentils"},
			{Amount: 2, Name: "lemons"},
		},
		Description: "Simmer **slowly**.",
	}
}

// problems returns err's validation problems as location: message.
func problems(t *testing.T, err error) map[string]string {
	t.Helper()
	var invalid *app.InvalidRecipeError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want an InvalidRecipeError", err)
	}
	found := map[string]string{}
	for _, problem := range invalid.Problems {
		found[problem.Location] = problem.Message
	}
	return found
}

func locations(found map[string]string) []string {
	keys := make([]string, 0, len(found))
	for key := range found {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func TestACreatedRecipeCanBeReadBackWhole(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)

	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	got, err := recipes.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Recipe{
		ID:            created.ID,
		Name:          "Lentil soup",
		Servings:      4,
		Tags:          []string{"soup", "vegan"},
		MacroOverride: &domain.Macros{Calories: 320, Protein: 18, Carbs: 45, Fat: 6},
		Ingredients: []domain.Ingredient{
			{Amount: 500, Unit: "g", Name: "lentils"},
			{Amount: 2, Name: "lemons"},
		},
		Description: "Simmer **slowly**.",
	}
	if !reflect.DeepEqual(got.Recipe, want) {
		t.Errorf("Get() = %+v, want %+v", got.Recipe, want)
	}
}

func TestServingsDefaultToOne(t *testing.T) {
	draft := lentilSoup()
	draft.Servings = nil

	got, err := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}

	if got.Servings != 1 {
		t.Errorf("Servings = %v, want 1", got.Servings)
	}
}

func TestServingsCanBeFractional(t *testing.T) {
	draft := lentilSoup()
	draft.Servings = servings(1.5)

	got, err := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}

	if got.Servings != 1.5 {
		t.Errorf("Servings = %v, want 1.5", got.Servings)
	}
}

func TestEveryProblemInARecipeIsReportedAtOnce(t *testing.T) {
	store := newFakeRecipeStore()
	draft := app.RecipeDraft{
		Name:     "   ",
		Servings: servings(0),
		Ingredients: []app.IngredientDraft{
			{Amount: 500, Unit: "g", Name: "lentils"},
			{Name: "lemons"},
			{Amount: 2, Name: "  "},
			{},
		},
	}

	_, err := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", draft)

	got := problems(t, err)
	want := []string{
		"ingredients[1].amount",
		"ingredients[2].name",
		"ingredients[3].amount",
		"ingredients[3].name",
		"name",
		"servings",
	}
	if !slices.Equal(locations(got), want) {
		t.Errorf("problems at %q, want %q", locations(got), want)
	}
	if len(store.documents) != 0 {
		t.Errorf("stored %d recipes, want none", len(store.documents))
	}
}

func TestServingsAndAmountsBelowZeroAreRejected(t *testing.T) {
	draft := lentilSoup()
	draft.Servings = servings(-1)
	draft.Ingredients = []app.IngredientDraft{{Amount: -2, Name: "lemons"}}

	_, err := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", draft)

	got := problems(t, err)
	if want := []string{"ingredients[0].amount", "servings"}; !slices.Equal(locations(got), want) {
		t.Errorf("problems at %q, want %q", locations(got), want)
	}
}

func TestSavingTidiesTheTextOfARecipe(t *testing.T) {
	draft := lentilSoup()
	draft.Name = "  Lentil soup "
	draft.Tags = []string{" soup", "", "vegan", "Soup", "  "}
	draft.Ingredients = []app.IngredientDraft{{Amount: 2, Unit: " g ", Name: " lemons "}}

	got, err := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "Lentil soup" {
		t.Errorf("Name = %q", got.Name)
	}
	if want := []string{"soup", "vegan"}; !slices.Equal(got.Tags, want) {
		t.Errorf("Tags = %q, want %q", got.Tags, want)
	}
	if want := (domain.Ingredient{Amount: 2, Unit: "g", Name: "lemons"}); got.Ingredients[0] != want {
		t.Errorf("Ingredients[0] = %+v, want %+v", got.Ingredients[0], want)
	}
}

func TestSavingReplacesTheWholeDocument(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	edited := app.RecipeDraft{
		Name:          "Red lentil soup",
		Servings:      servings(6),
		MacroOverride: &domain.Macros{Calories: 300},
		Ingredients:   []app.IngredientDraft{{Amount: 1, Unit: "kg", Name: "red lentils"}},
	}
	if _, err := recipes.Update(ctx, created.ID, created.Revision, edited); err != nil {
		t.Fatal(err)
	}

	got, err := recipes.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Recipe{
		ID:            created.ID,
		Name:          "Red lentil soup",
		Servings:      6,
		Tags:          []string{},
		MacroOverride: &domain.Macros{Calories: 300},
		Ingredients:   []domain.Ingredient{{Amount: 1, Unit: "kg", Name: "red lentils"}},
	}
	if !reflect.DeepEqual(got.Recipe, want) {
		t.Errorf("Get() = %+v, want %+v", got.Recipe, want)
	}
}

func TestRenamingARecipeKeepsItsIdentity(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	renamed := lentilSoup()
	renamed.Name = "Dal"
	got, err := recipes.Update(ctx, created.ID, created.Revision, renamed)
	if err != nil {
		t.Fatal(err)
	}

	if got.ID != created.ID || got.Name != "Dal" {
		t.Errorf("Update() = id %d named %q, want id %d named Dal", got.ID, got.Name, created.ID)
	}
}

func TestEverySaveRevalidatesTheWholeDocument(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}

	broken := lentilSoup()
	broken.Name = ""
	broken.Ingredients = []app.IngredientDraft{{Amount: 2}}
	_, err = recipes.Update(ctx, created.ID, created.Revision, broken)

	got := problems(t, err)
	if want := []string{"ingredients[0].name", "name"}; !slices.Equal(locations(got), want) {
		t.Errorf("problems at %q, want %q", locations(got), want)
	}
	if name := store.documents[created.ID].Name; name != "Lentil soup" {
		t.Errorf("stored name = %q, want it untouched", name)
	}
}

func TestASaveFromAnOldRevisionIsStaleAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	store := newFakeRecipeStore()
	recipes := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	newer := lentilSoup()
	newer.Name = "Dal"
	if _, err := recipes.Update(ctx, created.ID, created.Revision, newer); err != nil {
		t.Fatal(err)
	}

	stale := lentilSoup()
	stale.Name = "Stale soup"
	_, err = recipes.Update(ctx, created.ID, created.Revision, stale)

	if !errors.Is(err, app.ErrStaleRecipe) {
		t.Fatalf("Update() error = %v, want ErrStaleRecipe", err)
	}
	if name := store.documents[created.ID].Name; name != "Dal" {
		t.Errorf("stored name = %q, want Dal", name)
	}
}

func TestAStaleSaveIsStaleEvenWhenItsDraftIsInvalid(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recipes.Update(ctx, created.ID, created.Revision, lentilSoup()); err != nil {
		t.Fatal(err)
	}

	broken := lentilSoup()
	broken.Name = ""
	_, err = recipes.Update(ctx, created.ID, created.Revision, broken)

	if !errors.Is(err, app.ErrStaleRecipe) {
		t.Errorf("Update() error = %v, want ErrStaleRecipe", err)
	}
}

func TestAnUnknownRecipeIsNotFound(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)

	if _, err := recipes.Get(ctx, 99); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("Get() error = %v, want ErrRecipeNotFound", err)
	}
	if _, err := recipes.Update(ctx, 99, 1, lentilSoup()); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Errorf("Update() error = %v, want ErrRecipeNotFound", err)
	}
}

func TestSavingAcceptsARecipeWithNoIngredients(t *testing.T) {
	draft := lentilSoup()
	draft.Ingredients = nil

	got, err := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", draft)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Ingredients) != 0 {
		t.Errorf("Ingredients = %+v, want none", got.Ingredients)
	}
}

func TestASaveReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")
	store := newFakeRecipeStore()
	store.err = failure

	_, err := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).Create(context.Background(), "", lentilSoup())

	if !errors.Is(err, failure) {
		t.Errorf("Create() error = %v, want %v", err, failure)
	}
}

func TestTheLibraryIsSortedByNameInTheLocale(t *testing.T) {
	ctx := context.Background()
	polish, err := collation.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, polish)
	for _, name := range []string{"zupa", "śmietana", "Sernik", "tarta", "Omlet"} {
		if _, err := recipes.Create(ctx, "", app.RecipeDraft{Name: name}); err != nil {
			t.Fatal(err)
		}
	}

	got, err := recipes.List(ctx)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(got))
	for _, summary := range got {
		names = append(names, summary.Name)
	}
	want := []string{"Omlet", "Sernik", "śmietana", "tarta", "zupa"}
	if !slices.Equal(names, want) {
		t.Errorf("List() = %q, want %q", names, want)
	}
}

func TestRecipesThatCompareEqualKeepAStableOrder(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, func(string, string) int { return 0 })
	first, err := recipes.Create(ctx, "", app.RecipeDraft{Name: "Soup"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := recipes.Create(ctx, "", app.RecipeDraft{Name: "soup"})
	if err != nil {
		t.Fatal(err)
	}

	got, err := recipes.List(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 || got[0].ID != first.ID || got[1].ID != second.ID {
		t.Errorf("List() = %+v, want ids %d then %d", got, first.ID, second.ID)
	}
}

func TestListingTheLibraryReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")
	store := newFakeRecipeStore()
	store.err = failure

	_, err := app.NewRecipes(store, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare).List(context.Background())

	if !errors.Is(err, failure) {
		t.Errorf("List() error = %v, want %v", err, failure)
	}
}

func TestDeletingARecipeRemovesItFromTheLibrary(t *testing.T) {
	ctx := context.Background()
	recipes := app.NewRecipes(newFakeRecipeStore(), knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	created, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	if err := recipes.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := recipes.Get(ctx, created.ID); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Fatalf("Get after delete: %v", err)
	}
	list, err := recipes.List(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("library: %+v, %v", list, err)
	}
	if err := recipes.Delete(ctx, created.ID); !errors.Is(err, app.ErrRecipeNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func (f *fakeRecipeStore) DeleteRecipe(ctx context.Context, id domain.RecipeID) error {
	document, err := f.Recipe(ctx, id)
	if err != nil {
		return err
	}
	if f.plans != nil {
		for planID, plan := range f.plans.plans {
			changed := false
			for di := range plan.Days {
				for mi := range plan.Days[di].Meals {
					meal := &plan.Days[di].Meals[mi]
					if meal.RecipeID != nil && *meal.RecipeID == id {
						meal.RecipeID = nil
						meal.PlaceholderName = document.Name
						changed = true
					}
				}
			}
			if changed {
				plan.Revision++
				plan.CookOrder = slices.DeleteFunc(plan.CookOrder, func(candidate domain.RecipeID) bool { return candidate == id })
				f.plans.plans[planID] = plan
			}
		}
	}
	delete(f.documents, id)
	return nil
}

func TestDeletedRecipeMealsBecomeNamedPlaceholdersWithWarnings(t *testing.T) {
	ctx := context.Background()
	storage := newFakeRecipeStore()
	recipes := app.NewRecipes(storage, knownFoods{}, &fakeLinkMemory{}, noTransactions{}, nil, strings.Compare)
	recipe, err := recipes.Create(ctx, "", lentilSoup())
	if err != nil {
		t.Fatal(err)
	}
	storage.plans = newFakePlanStore(app.Plan{ID: 9, Revision: 2, Name: "Week", UpdatedAt: noon,
		Days: []app.PlanDay{{Label: "Monday", Meals: []app.PlanMeal{{MealTypeID: 1, RecipeID: &recipe.ID, Servings: 1.5}}}}, CookOrder: []domain.RecipeID{recipe.ID}})
	if err := recipes.Delete(ctx, recipe.ID); err != nil {
		t.Fatal(err)
	}
	plans := app.NewPlans(storage.plans, &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}}}, noTransactions{}, nil, strings.Compare, func() time.Time { return noon })
	view, err := plans.View(ctx, 9)
	if err != nil {
		t.Fatal(err)
	}
	meal := view.Plan.Days[0].Meals[0]
	if meal.RecipeID != nil || meal.PlaceholderName != "Lentil soup" || meal.Servings != 1.5 {
		t.Fatalf("meal: %+v", meal)
	}
	if view.Plan.Revision != 3 || len(view.Plan.CookOrder) != 0 {
		t.Fatalf("plan: %+v", view.Plan)
	}
	if len(view.Warnings) != 1 || view.Warnings[0].Code != "placeholder_meal" {
		t.Fatalf("warnings: %+v", view.Warnings)
	}
}
