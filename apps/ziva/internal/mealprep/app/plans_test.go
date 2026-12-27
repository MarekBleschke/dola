package app_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

var noon = time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)

// fakePlanStore keeps plans in memory, honouring the port's contract.
type fakePlanStore struct {
	plans   map[int64]app.Plan
	recipes []domain.Recipe
	nextID  int64
	err     error
}

func newFakePlanStore(plans ...app.Plan) *fakePlanStore {
	store := &fakePlanStore{plans: map[int64]app.Plan{}, nextID: 100}
	for _, plan := range plans {
		store.plans[plan.ID] = plan
	}
	return store
}

func (f *fakePlanStore) ListPlans(context.Context) ([]app.Plan, error) {
	list := []app.Plan{}
	for _, plan := range f.plans {
		list = append(list, plan)
	}
	return list, f.err
}

func (f *fakePlanStore) GetPlan(_ context.Context, id int64) (app.Plan, error) {
	plan, ok := f.plans[id]
	if !ok {
		return app.Plan{}, app.ErrPlanNotFound
	}
	return plan, f.err
}

func (f *fakePlanStore) CreatePlan(_ context.Context, name string, at time.Time) (app.Plan, error) {
	f.nextID++
	plan := app.Plan{ID: f.nextID, Revision: 1, Name: name, UpdatedAt: at, Days: []app.PlanDay{}, CookOrder: []domain.RecipeID{}}
	f.plans[plan.ID] = plan
	return plan, f.err
}

func (f *fakePlanStore) AddPlan(_ context.Context, plan app.Plan) (app.Plan, error) {
	f.nextID++
	plan.ID = f.nextID
	plan.Revision = 1
	plan.Current = false
	f.plans[plan.ID] = plan
	return plan, f.err
}

func (f *fakePlanStore) SavePlan(_ context.Context, plan app.Plan) (app.Plan, error) {
	plan.Revision++
	plan.Current = f.plans[plan.ID].Current
	f.plans[plan.ID] = plan
	return plan, f.err
}

func (f *fakePlanStore) DeletePlan(_ context.Context, id int64) error {
	if _, ok := f.plans[id]; !ok {
		return app.ErrPlanNotFound
	}
	delete(f.plans, id)
	return f.err
}

func (f *fakePlanStore) CurrentPlan(context.Context) (*int64, error) {
	for id, plan := range f.plans {
		if plan.Current {
			return &id, f.err
		}
	}
	return nil, f.err
}

func (f *fakePlanStore) SetCurrentPlan(_ context.Context, id *int64) error {
	if id != nil {
		if _, ok := f.plans[*id]; !ok {
			return app.ErrPlanNotFound
		}
	}
	for planID, plan := range f.plans {
		plan.Current = id != nil && planID == *id
		f.plans[planID] = plan
	}
	return f.err
}

func (f *fakePlanStore) RecipesByID(_ context.Context, ids []domain.RecipeID) ([]domain.Recipe, error) {
	found := []domain.Recipe{}
	for _, recipe := range f.recipes {
		if slices.Contains(ids, recipe.ID) {
			found = append(found, recipe)
		}
	}
	return found, f.err
}

var seededMealTypes = &fakeMealTypeStore{mealTypes: []app.MealType{
	{ID: 1, Name: "Breakfast"}, {ID: 2, Name: "Lunch"}, {ID: 3, Name: "Dinner"},
}}

func plansOver(store app.PlanStore) *app.Plans {
	return app.NewPlans(store, seededMealTypes, noTransactions{}, nil, strings.Compare, func() time.Time { return noon })
}

func planProblems(t *testing.T, err error) map[string]string {
	t.Helper()
	var invalid *app.InvalidPlanError
	if !errors.As(err, &invalid) {
		t.Fatalf("error = %v, want an InvalidPlanError", err)
	}
	found := map[string]string{}
	for _, problem := range invalid.Problems {
		found[problem.Location] = problem.Message
	}
	return found
}

func aFullPlan() app.Plan {
	soup := domain.RecipeID(5)
	stew := domain.RecipeID(6)
	return app.Plan{
		ID: 1, Revision: 7, Name: "Week 45", Current: true, UpdatedAt: noon.Add(-time.Hour),
		Days: []app.PlanDay{
			{Label: "Mon", Meals: []app.PlanMeal{
				{MealTypeID: 1, RecipeID: &soup, Servings: 2},
				{MealTypeID: 3, PlaceholderName: "Toast", Servings: 1.5},
			}},
			{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: 2, RecipeID: &stew, Servings: 3}}},
		},
		CookOrder: []domain.RecipeID{6, 5},
	}
}

func named(name string) *string {
	return &name
}

func TestDuplicatingAPlanCopiesItsDaysMealsAndCookOrder(t *testing.T) {
	source := aFullPlan()

	got, err := plansOver(newFakePlanStore(source)).Duplicate(context.Background(), "", source.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.ID == source.ID {
		t.Errorf("ID = %d, want a plan of its own", got.ID)
	}
	if !reflect.DeepEqual(got.Days, source.Days) {
		t.Errorf("Days = %+v, want %+v", got.Days, source.Days)
	}
	if !slices.Equal(got.CookOrder, source.CookOrder) {
		t.Errorf("CookOrder = %v, want %v", got.CookOrder, source.CookOrder)
	}
}

func TestADuplicateIsANewPlanThatIsNotCurrent(t *testing.T) {
	source := aFullPlan()

	got, err := plansOver(newFakePlanStore(source)).Duplicate(context.Background(), "", source.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.Current {
		t.Error("Current = true, want a copy of the current plan not to be current")
	}
	if got.Revision != 1 {
		t.Errorf("Revision = %d, want 1", got.Revision)
	}
	if !got.UpdatedAt.Equal(noon) {
		t.Errorf("UpdatedAt = %v, want the time of duplicating", got.UpdatedAt)
	}
}

func TestDuplicatingLeavesTheSourceAlone(t *testing.T) {
	source := aFullPlan()
	store := newFakePlanStore(source)

	if _, err := plansOver(store).Duplicate(context.Background(), "", source.ID, nil); err != nil {
		t.Fatal(err)
	}

	if got := store.plans[source.ID]; !reflect.DeepEqual(got, source) {
		t.Errorf("source = %+v, want %+v", got, source)
	}
}

func TestADuplicateIsCalledACopyByDefault(t *testing.T) {
	source := aFullPlan()

	got, err := plansOver(newFakePlanStore(source)).Duplicate(context.Background(), "", source.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "Week 45 (copy)" {
		t.Errorf("Name = %q, want %q", got.Name, "Week 45 (copy)")
	}
}

func TestADuplicateTakesTheNameGiven(t *testing.T) {
	source := aFullPlan()

	got, err := plansOver(newFakePlanStore(source)).Duplicate(context.Background(), "", source.ID, named("  Week 46 "))
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "Week 46" {
		t.Errorf("Name = %q, want the name without its surrounding spaces", got.Name)
	}
}

func TestADuplicateGivenABlankNameIsRefused(t *testing.T) {
	source := aFullPlan()
	store := newFakePlanStore(source)

	_, err := plansOver(store).Duplicate(context.Background(), "", source.ID, named("   "))

	if got := planProblems(t, err); got["name"] == "" {
		t.Errorf("problems = %v, want one at name", got)
	}
	if len(store.plans) != 1 {
		t.Errorf("plans = %v, want no copy stored", store.plans)
	}
}

func TestDuplicatingAMissingPlanIsNotFound(t *testing.T) {
	_, err := plansOver(newFakePlanStore()).Duplicate(context.Background(), "", 1, nil)

	if !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("error = %v, want ErrPlanNotFound", err)
	}
}

func TestADuplicateFollowsTheMealTypeOrder(t *testing.T) {
	source := aFullPlan()
	slices.Reverse(source.Days[0].Meals)

	got, err := plansOver(newFakePlanStore(source)).Duplicate(context.Background(), "", source.ID, nil)
	if err != nil {
		t.Fatal(err)
	}

	if first := got.Days[0].Meals[0].MealTypeID; first != 1 {
		t.Errorf("first meal has type %d, want 1, the first in the list", first)
	}
}

func TestCreatingAPlanGivesItTheNameAndNoDays(t *testing.T) {
	got, err := plansOver(newFakePlanStore()).Create(context.Background(), "", "  Week 45 ")
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "Week 45" {
		t.Errorf("Name = %q, want the name without its surrounding spaces", got.Name)
	}
	if len(got.Days) != 0 {
		t.Errorf("Days = %v, want none", got.Days)
	}
	if !got.UpdatedAt.Equal(noon) {
		t.Errorf("UpdatedAt = %v, want the time of creation", got.UpdatedAt)
	}
}

func TestAPlanNeedsAName(t *testing.T) {
	store := newFakePlanStore()

	_, err := plansOver(store).Create(context.Background(), "", "   ")

	if got := planProblems(t, err); got["name"] == "" {
		t.Errorf("problems = %v, want one at name", got)
	}
	if len(store.plans) != 0 {
		t.Errorf("plans = %v, want nothing stored", store.plans)
	}
}

func TestGettingAnUnknownPlanSaysItIsNotFound(t *testing.T) {
	_, err := plansOver(newFakePlanStore()).Get(context.Background(), 7)

	if !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("Get() error = %v, want ErrPlanNotFound", err)
	}
}

func recipeID(id domain.RecipeID) *domain.RecipeID {
	return &id
}

func TestPlansAreListedMostRecentlyChangedFirst(t *testing.T) {
	store := newFakePlanStore(
		app.Plan{ID: 1, Name: "Oldest", UpdatedAt: noon.Add(-2 * time.Hour)},
		app.Plan{ID: 2, Name: "Newest", UpdatedAt: noon},
		app.Plan{ID: 3, Name: "Middle", UpdatedAt: noon.Add(-time.Hour)},
	)

	got, err := plansOver(store).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, plan := range got {
		names = append(names, plan.Name)
	}
	if want := []string{"Newest", "Middle", "Oldest"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
}

func TestPlansChangedAtTheSameMomentListTheNewerPlanFirst(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, UpdatedAt: noon}, app.Plan{ID: 2, UpdatedAt: noon})

	got, err := plansOver(store).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if got[0].ID != 2 || got[1].ID != 1 {
		t.Errorf("ids = %d, %d, want 2, 1", got[0].ID, got[1].ID)
	}
}

func TestAListedPlanCountsItsDaysRecipesAndWarnings(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Name: "Week", UpdatedAt: noon, Current: true, Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{
			{MealTypeID: 2, RecipeID: recipeID(5), Servings: 1},
			{MealTypeID: 3, RecipeID: recipeID(6), Servings: 1},
		}},
		{Label: "Tue", Meals: []app.PlanMeal{
			{MealTypeID: 2, RecipeID: recipeID(5), Servings: 1},
			{MealTypeID: 3, PlaceholderName: "Toast", Servings: 1},
		}},
		{Label: "Wed"},
	}})
	store.recipes = []domain.Recipe{{ID: 5, Name: "Soup", Servings: 4, MacroOverride: &domain.Macros{}}, {ID: 6, Name: "Bread", Servings: 1, MacroOverride: &domain.Macros{}}}

	got, err := plansOver(store).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := app.PlanSummary{
		ID: 1, Name: "Week", Current: true, UpdatedAt: noon,
		DayCount: 3,
		// Soup twice counts once, and the placeholder has no recipe.
		RecipeCount: 2,
		// The placeholder, and 2 servings of a soup that makes 4.
		WarningCount: 2,
	}
	if got[0] != want {
		t.Errorf("List()[0] = %+v, want %+v", got[0], want)
	}
}

func TestAPlanWithNothingInItCountsNothing(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Name: "Empty", UpdatedAt: noon})

	got, err := plansOver(store).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if want := (app.PlanSummary{ID: 1, Name: "Empty", UpdatedAt: noon}); got[0] != want {
		t.Errorf("List()[0] = %+v, want %+v", got[0], want)
	}
}

func TestSavingRenamesThePlanAndMovesItsRevisionAndTimeOn(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 3, Name: "Old", UpdatedAt: noon.Add(-time.Hour)})

	got, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 3, Name: " New "})
	if err != nil {
		t.Fatal(err)
	}

	if got.Name != "New" || got.Revision != 4 || !got.UpdatedAt.Equal(noon) {
		t.Errorf("Save() = %+v, want New at revision 4, changed at noon", got)
	}
}

func TestSavingAStaleRevisionChangesNothing(t *testing.T) {
	stored := app.Plan{ID: 1, Revision: 3, Name: "Newer edit"}
	store := newFakePlanStore(stored)

	_, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 2, Name: "Older edit"})

	if !errors.Is(err, app.ErrStalePlan) {
		t.Errorf("Save() error = %v, want ErrStalePlan", err)
	}
	if got := store.plans[1]; got.Name != stored.Name || got.Revision != stored.Revision {
		t.Errorf("stored plan = %+v, want it untouched", got)
	}
}

func TestAStaleSaveIsReportedBeforeItsProblems(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 3, Name: "Week"})

	_, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 2, Name: ""})

	if !errors.Is(err, app.ErrStalePlan) {
		t.Errorf("Save() error = %v, want ErrStalePlan", err)
	}
}

func TestSavingAnUnknownPlanSaysItIsNotFound(t *testing.T) {
	_, err := plansOver(newFakePlanStore()).Save(context.Background(), app.Plan{ID: 7, Revision: 1, Name: "Week"})

	if !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("Save() error = %v, want ErrPlanNotFound", err)
	}
}

func TestSavingReportsEveryProblemAtOnce(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})
	store.recipes = []domain.Recipe{{ID: 5, Name: "Soup", Servings: 1, MacroOverride: &domain.Macros{}}}

	_, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: " ", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 1, RecipeID: recipeID(5), Servings: 1}}},
		{Label: "Tue", Meals: []app.PlanMeal{
			{MealTypeID: 1, RecipeID: recipeID(5), Servings: 0},
			{MealTypeID: 99, RecipeID: recipeID(5), Servings: 1},
			{MealTypeID: 1, RecipeID: recipeID(98), Servings: 1},
			{MealTypeID: 1, PlaceholderName: "  ", Servings: 1},
			{MealTypeID: 1, RecipeID: recipeID(5), PlaceholderName: "Toast", Servings: 1},
			{MealTypeID: 1, PlaceholderName: "Toast", Servings: -1},
		}},
	}})

	got := planProblems(t, err)
	for _, location := range []string{
		"name",
		"days[1].meals[0].servings",
		"days[1].meals[1].mealTypeId",
		"days[1].meals[2].recipeId",
		"days[1].meals[3].placeholderName",
		"days[1].meals[4].placeholderName",
		"days[1].meals[5].servings",
	} {
		if got[location] == "" {
			t.Errorf("no problem at %s", location)
		}
	}
	if len(got) != 7 {
		t.Errorf("problems = %v, want 7", got)
	}
	if store.plans[1].Name != "Week" {
		t.Errorf("stored name = %q, want nothing saved", store.plans[1].Name)
	}
}

func TestSavingRefusesIDsThatAreUnknownRepeatedOrFromAnotherPlan(t *testing.T) {
	toast := func(id int64) app.PlanMeal {
		return app.PlanMeal{ID: id, MealTypeID: 1, PlaceholderName: "Toast", Servings: 1}
	}
	store := newFakePlanStore(
		app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
			{ID: 11, Label: "Mon", Meals: []app.PlanMeal{toast(21), toast(22)}}, {ID: 12, Label: "Tue"},
		}},
		app.Plan{ID: 2, Revision: 1, Name: "Next week", Days: []app.PlanDay{{ID: 13, Label: "Mon", Meals: []app.PlanMeal{toast(23)}}}},
	)

	_, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		// A moved meal and new rows are fine.
		{ID: 12, Meals: []app.PlanMeal{toast(21), toast(0), toast(0)}},
		{},
		{ID: 13, Meals: []app.PlanMeal{toast(23), toast(99)}},
		{ID: 12, Meals: []app.PlanMeal{toast(21), toast(22)}},
	}})

	const (
		unknownMeal = "this plan has no meal with this ID; leave the ID out to add a new meal"
		usedMeal    = "another meal has this ID too; leave the ID out to add a new meal"
	)
	want := map[string]string{
		"days[2].id":          "this plan has no day with this ID; leave the ID out to add a new day",
		"days[2].meals[0].id": unknownMeal,
		"days[2].meals[1].id": unknownMeal,
		"days[3].id":          "another day has this ID too; leave the ID out to add a new day",
		"days[3].meals[0].id": usedMeal,
	}
	if got := planProblems(t, err); !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
	if store.plans[1].Revision != 1 {
		t.Error("the plan was saved")
	}
}

func TestWarningsDoNotBlockASave(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})

	_, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 1, PlaceholderName: "Toast", Servings: 1}}},
	}})

	if err != nil {
		t.Errorf("Save() error = %v, want a placeholder saved", err)
	}
}

func TestSavingSortsEachDaysMealsByMealTypeOrder(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})

	got, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{
			{MealTypeID: 3, PlaceholderName: "Stew", Servings: 1},
			{MealTypeID: 1, PlaceholderName: "Eggs", Servings: 1},
			{MealTypeID: 3, PlaceholderName: "Pie", Servings: 1},
			{MealTypeID: 2, PlaceholderName: "Soup", Servings: 1},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, meal := range got.Days[0].Meals {
		names = append(names, meal.PlaceholderName)
	}
	// Meals of one type stay in the order they came in.
	if want := []string{"Eggs", "Soup", "Stew", "Pie"}; !slices.Equal(names, want) {
		t.Errorf("meals = %q, want %q", names, want)
	}
}

func TestReadingAPlanFollowsALaterReorderOfMealTypes(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{
			{MealTypeID: 1, PlaceholderName: "Eggs", Servings: 1},
			{MealTypeID: 2, PlaceholderName: "Soup", Servings: 1},
			{MealTypeID: 3, PlaceholderName: "Stew", Servings: 1},
		}},
	}})
	reordered := &fakeMealTypeStore{mealTypes: []app.MealType{
		{ID: 3, Name: "Dinner"}, {ID: 1, Name: "Breakfast"}, {ID: 2, Name: "Lunch"},
	}}
	plans := app.NewPlans(store, reordered, noTransactions{}, nil, strings.Compare, func() time.Time { return noon })

	got, err := plans.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, meal := range got.Days[0].Meals {
		names = append(names, meal.PlaceholderName)
	}
	if want := []string{"Stew", "Eggs", "Soup"}; !slices.Equal(names, want) {
		t.Errorf("meals = %q, want %q", names, want)
	}
}

func TestAMealCanHaveAFractionOfAServing(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})

	got, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 1, PlaceholderName: "Toast", Servings: 0.25}}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	if servings := got.Days[0].Meals[0].Servings; servings != 0.25 {
		t.Errorf("Servings = %v, want 0.25", servings)
	}
}

func TestAPlaceholderKeepsTheTrimmedNameItWasGiven(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})

	got, err := plansOver(store).Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 1, PlaceholderName: "  #something quick ", Servings: 1}}},
	}})
	if err != nil {
		t.Fatal(err)
	}

	meal := got.Days[0].Meals[0]
	if meal.RecipeID != nil || meal.PlaceholderName != "#something quick" {
		t.Errorf("meal = %+v, want a placeholder named %q", meal, "#something quick")
	}
}

// Nothing of the recipe is kept in the plan, so what's read from a plan changes
// with the recipe: here, 2 servings stop dividing evenly into a recipe of 4.
func TestAMealFollowsItsRecipeWithoutASnapshot(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week", Days: []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: 1, RecipeID: recipeID(5), Servings: 2}}},
	}})
	store.recipes = []domain.Recipe{{ID: 5, Name: "Soup", Servings: 2, MacroOverride: &domain.Macros{}}}
	plans := plansOver(store)

	before, err := plans.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	store.recipes[0].Servings = 4
	after, err := plans.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if before[0].WarningCount != 0 || after[0].WarningCount != 1 {
		t.Errorf("warnings went from %d to %d, want 0 to 1", before[0].WarningCount, after[0].WarningCount)
	}
}

func TestSavingKeepsTheCookOrderOfRecipesStillInThePlanOnly(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week"})
	store.recipes = []domain.Recipe{{ID: 5, Name: "Soup", Servings: 1, MacroOverride: &domain.Macros{}}, {ID: 6, Name: "Bread", Servings: 1, MacroOverride: &domain.Macros{}}, {ID: 7, Name: "Pie", Servings: 1, MacroOverride: &domain.Macros{}}}

	got, err := plansOver(store).Save(context.Background(), app.Plan{
		ID: 1, Revision: 1, Name: "Week",
		Days: []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{
			{MealTypeID: 1, RecipeID: recipeID(5), Servings: 1},
			{MealTypeID: 2, RecipeID: recipeID(6), Servings: 1},
		}}},
		CookOrder: []domain.RecipeID{6, 7, 5, 6, 99},
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := []domain.RecipeID{6, 5}; !slices.Equal(got.CookOrder, want) {
		t.Errorf("CookOrder = %v, want %v", got.CookOrder, want)
	}
}

func TestDeletingAPlanRemovesItFromTheList(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Name: "Gone"}, app.Plan{ID: 2, Name: "Kept"})
	plans := plansOver(store)

	if err := plans.Delete(context.Background(), 1); err != nil {
		t.Fatal(err)
	}

	got, err := plans.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Kept" {
		t.Errorf("List() = %+v, want only Kept", got)
	}
}

func TestDeletingAnUnknownPlanSaysItIsNotFound(t *testing.T) {
	err := plansOver(newFakePlanStore()).Delete(context.Background(), 7)

	if !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("Delete() error = %v, want ErrPlanNotFound", err)
	}
}

func TestListingReportsAStoreFailure(t *testing.T) {
	store := newFakePlanStore()
	store.err = errors.New("disk gone")

	if _, err := plansOver(store).List(context.Background()); !errors.Is(err, store.err) {
		t.Errorf("List() error = %v, want %v", err, store.err)
	}
}

func planID(id int64) *int64 {
	return &id
}

// assertCurrent checks the current plan, and that the list agrees with exactly
// that plan marked: want is nil when no plan should be current.
func assertCurrent(t *testing.T, plans *app.Plans, want *int64) {
	t.Helper()
	got, err := plans.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Errorf("Current() = %s, want %s", describeID(got), describeID(want))
	}

	list, err := plans.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	marked := []int64{}
	for _, plan := range list {
		if plan.Current {
			marked = append(marked, plan.ID)
		}
	}
	if want == nil && len(marked) != 0 || want != nil && !slices.Equal(marked, []int64{*want}) {
		t.Errorf("plans marked current = %v, want %s", marked, describeID(want))
	}
}

func describeID(id *int64) string {
	if id == nil {
		return "none"
	}
	return strconv.FormatInt(*id, 10)
}

func TestNoPlanIsCurrentUntilOneIsMarked(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "Week"}))

	assertCurrent(t, plans, nil)
}

func TestMarkingAPlanMakesItCurrent(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This"}, app.Plan{ID: 2, Name: "Next"}))

	if err := plans.SetCurrent(context.Background(), planID(2)); err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, planID(2))
}

func TestMarkingAnotherPlanLeavesOnlyThatOneCurrent(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This", Current: true}, app.Plan{ID: 2, Name: "Next"}))

	if err := plans.SetCurrent(context.Background(), planID(2)); err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, planID(2))
}

func TestMarkingTheCurrentPlanAgainKeepsItCurrent(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This", Current: true}))

	if err := plans.SetCurrent(context.Background(), planID(1)); err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, planID(1))
}

func TestSettingNoPlanLeavesNoneCurrent(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This", Current: true}))

	if err := plans.SetCurrent(context.Background(), nil); err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, nil)
}

func TestMarkingAnUnknownPlanIsAProblemAtPlanIDAndChangesNothing(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This", Current: true}))

	err := plans.SetCurrent(context.Background(), planID(7))

	if got := planProblems(t, err); got["planId"] == "" {
		t.Errorf("problems = %v, want one at planId", got)
	}
	assertCurrent(t, plans, planID(1))
}

func TestDeletingTheCurrentPlanLeavesNoneCurrent(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This", Current: true}, app.Plan{ID: 2, Name: "Next"}))

	if err := plans.Delete(context.Background(), 1); err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, nil)
}

func TestDeletingAnotherPlanKeepsTheCurrentOne(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Name: "This", Current: true}, app.Plan{ID: 2, Name: "Next"}))

	if err := plans.Delete(context.Background(), 2); err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, planID(1))
}

func TestMarkingAPlanCurrentDoesNotCountAsChangingIt(t *testing.T) {
	before := noon.Add(-time.Hour)
	store := newFakePlanStore(app.Plan{ID: 1, Revision: 3, Name: "Week", UpdatedAt: before})
	plans := plansOver(store)

	if err := plans.SetCurrent(context.Background(), planID(1)); err != nil {
		t.Fatal(err)
	}

	got, err := plans.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 3 || !got.UpdatedAt.Equal(before) {
		t.Errorf("plan = revision %d changed %v, want revision 3 changed %v", got.Revision, got.UpdatedAt, before)
	}
}

func TestSavingACurrentPlanKeepsItCurrent(t *testing.T) {
	plans := plansOver(newFakePlanStore(app.Plan{ID: 1, Revision: 1, Name: "Week", Current: true}))

	_, err := plans.Save(context.Background(), app.Plan{ID: 1, Revision: 1, Name: "Renamed"})
	if err != nil {
		t.Fatal(err)
	}

	assertCurrent(t, plans, planID(1))
}

func TestReadingTheCurrentPlanReportsAStoreFailure(t *testing.T) {
	store := newFakePlanStore()
	store.err = errors.New("disk gone")

	if _, err := plansOver(store).Current(context.Background()); !errors.Is(err, store.err) {
		t.Errorf("Current() error = %v, want %v", err, store.err)
	}
}

func TestMarkingReportsAStoreFailure(t *testing.T) {
	store := newFakePlanStore(app.Plan{ID: 1, Name: "Week"})
	store.err = errors.New("disk gone")

	if err := plansOver(store).SetCurrent(context.Background(), planID(1)); !errors.Is(err, store.err) {
		t.Errorf("SetCurrent() error = %v, want %v", err, store.err)
	}
}
