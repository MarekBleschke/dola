package store_test

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

var moment = time.Date(2026, 11, 6, 12, 30, 15, 123_000_000, time.UTC)

func mealTypeID(t *testing.T, db *sql.DB, name string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM mealprep_meal_types WHERE name = ?`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func addRecipe(t *testing.T, db *sql.DB, id int64, name string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO mealprep_recipes (id, name, servings, override_calories, override_protein, override_carbs, override_fat, description)
		VALUES (?, ?, 4, 100, 10, 20, 5, 'Stir.')`, id, name)
	if err != nil {
		t.Fatal(err)
	}
}

func created(t *testing.T, plans *store.Plans, name string) app.Plan {
	t.Helper()
	plan, err := plans.CreatePlan(context.Background(), name, moment)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestACreatedPlanStartsEmptyAtRevisionOne(t *testing.T) {
	plans := store.NewPlans(open(t))

	plan := created(t, plans, "Week")

	got, err := plans.GetPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := app.Plan{
		ID: plan.ID, Revision: 1, Name: "Week", UpdatedAt: moment,
		Days: []app.PlanDay{}, CookOrder: []domain.RecipeID{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetPlan() = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(plan, want) {
		t.Errorf("CreatePlan() = %+v, want %+v", plan, want)
	}
}

func TestASavedPlanReadsBackWhole(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")
	addRecipe(t, db, 6, "Bread")
	lunch, dinner := mealTypeID(t, db, "Lunch"), mealTypeID(t, db, "Dinner")
	plans := store.NewPlans(db)
	plan := created(t, plans, "Week")

	soup, bread := domain.RecipeID(5), domain.RecipeID(6)
	plan.Name = "Renamed"
	plan.UpdatedAt = moment.Add(time.Hour)
	plan.Days = []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{
			{MealTypeID: lunch, RecipeID: &soup, Servings: 1.5},
			{MealTypeID: dinner, PlaceholderName: "Toast", Servings: 2},
		}},
		{Label: "Mon", Meals: []app.PlanMeal{}},
		{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: lunch, RecipeID: &bread, Servings: 1}}},
	}
	plan.CookOrder = []domain.RecipeID{6, 5}

	saved, err := plans.SavePlan(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}

	got, err := plans.GetPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := plan
	want.Revision = 2
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetPlan() = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(saved, want) {
		t.Errorf("SavePlan() = %+v, want %+v", saved, want)
	}
}

func TestAnAddedPlanReadsBackWholeAsANewPlan(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")
	addRecipe(t, db, 6, "Bread")
	lunch, dinner := mealTypeID(t, db, "Lunch"), mealTypeID(t, db, "Dinner")
	plans := store.NewPlans(db)
	source := created(t, plans, "Week")
	setCurrent(t, plans, &source.ID)

	soup, bread := domain.RecipeID(5), domain.RecipeID(6)
	document := app.Plan{
		ID: source.ID, Revision: 9, Name: "Week (copy)", Current: true, UpdatedAt: moment.Add(time.Hour),
		Days: []app.PlanDay{
			{Label: "Mon", Meals: []app.PlanMeal{
				{MealTypeID: lunch, RecipeID: &soup, Servings: 1.5},
				{MealTypeID: dinner, PlaceholderName: "Toast", Servings: 2},
			}},
			{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: lunch, RecipeID: &bread, Servings: 1}}},
		},
		CookOrder: []domain.RecipeID{6, 5},
	}

	added, err := plans.AddPlan(context.Background(), document)
	if err != nil {
		t.Fatal(err)
	}

	if added.ID == source.ID {
		t.Fatalf("ID = %d, want an id of its own", added.ID)
	}
	got, err := plans.GetPlan(context.Background(), added.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := document
	want.ID = added.ID
	want.Revision = 1
	want.Current = false
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetPlan() = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(added, want) {
		t.Errorf("AddPlan() = %+v, want %+v", added, want)
	}
	if id := currentPlan(t, plans); id == nil || *id != source.ID {
		t.Errorf("current plan = %v, want it still to be %d", id, source.ID)
	}
}

func TestAPlanThatCantBeAddedLeavesNothingBehind(t *testing.T) {
	db := open(t)
	plans := store.NewPlans(db)
	missing := domain.RecipeID(404)

	_, err := plans.AddPlan(context.Background(), app.Plan{
		Name: "Broken", UpdatedAt: moment, CookOrder: []domain.RecipeID{missing},
	})

	if err == nil {
		t.Fatal("AddPlan() succeeded, want a refused cook order")
	}
	list, err := plans.ListPlans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("plans = %+v, want none", list)
	}
}

func TestSavingAnAddedPlanLeavesThePlanItWasCopiedFromAlone(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")
	addRecipe(t, db, 6, "Bread")
	lunch := mealTypeID(t, db, "Lunch")
	plans := store.NewPlans(db)
	source := created(t, plans, "Week")
	soup, bread := domain.RecipeID(5), domain.RecipeID(6)
	source.Days = []app.PlanDay{
		{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: lunch, RecipeID: &soup, Servings: 1}}},
		{Label: "Tue", Meals: []app.PlanMeal{{MealTypeID: lunch, RecipeID: &bread, Servings: 2}}},
	}
	source.CookOrder = []domain.RecipeID{6, 5}
	source, err := plans.SavePlan(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	copied, err := plans.AddPlan(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}

	copied.Name = "Week 46"
	copied.Days = copied.Days[:1]
	copied.CookOrder = []domain.RecipeID{5}
	if _, err := plans.SavePlan(context.Background(), copied); err != nil {
		t.Fatal(err)
	}

	got, err := plans.GetPlan(context.Background(), source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, source) {
		t.Errorf("source = %+v, want it untouched: %+v", got, source)
	}
}

func TestSavingReplacesWhatThePlanHeld(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")
	lunch := mealTypeID(t, db, "Lunch")
	plans := store.NewPlans(db)
	plan := created(t, plans, "Week")
	soup := domain.RecipeID(5)
	plan.Days = []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: lunch, RecipeID: &soup, Servings: 1}}}}
	plan.CookOrder = []domain.RecipeID{5}
	plan, err := plans.SavePlan(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}

	plan.Days = []app.PlanDay{}
	plan.CookOrder = []domain.RecipeID{}
	if _, err := plans.SavePlan(context.Background(), plan); err != nil {
		t.Fatal(err)
	}

	got, err := plans.GetPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Days) != 0 || len(got.CookOrder) != 0 {
		t.Errorf("GetPlan() = %+v, want no days and no cook order", got)
	}
}

func TestSavingLeavesTheCurrentMarkAlone(t *testing.T) {
	db := open(t)
	plans := store.NewPlans(db)
	plan := created(t, plans, "Week")
	exec(t, db, `UPDATE mealprep_plans SET is_current = 1`)

	plan.Current = false
	if _, err := plans.SavePlan(context.Background(), plan); err != nil {
		t.Fatal(err)
	}

	got, err := plans.GetPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Current {
		t.Error("Current = false, want the mark kept")
	}
}

func TestSavingAtAnOldRevisionIsRefused(t *testing.T) {
	plans := store.NewPlans(open(t))
	first := created(t, plans, "Week")
	second := first
	first.Name = "First"
	if _, err := plans.SavePlan(context.Background(), first); err != nil {
		t.Fatal(err)
	}

	second.Name = "Second"
	_, err := plans.SavePlan(context.Background(), second)

	if !errors.Is(err, app.ErrStalePlan) {
		t.Errorf("SavePlan() error = %v, want ErrStalePlan", err)
	}
	got, err := plans.GetPlan(context.Background(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "First" {
		t.Errorf("Name = %q, want First", got.Name)
	}
}

func TestAMissingPlanIsNotFound(t *testing.T) {
	plans := store.NewPlans(open(t))
	ctx := context.Background()

	if _, err := plans.GetPlan(ctx, 7); !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("GetPlan() error = %v, want ErrPlanNotFound", err)
	}
	if _, err := plans.SavePlan(ctx, app.Plan{ID: 7, Revision: 1, Name: "Week"}); !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("SavePlan() error = %v, want ErrPlanNotFound", err)
	}
	if err := plans.DeletePlan(ctx, 7); !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("DeletePlan() error = %v, want ErrPlanNotFound", err)
	}
}

func TestPlansListWhole(t *testing.T) {
	db := open(t)
	lunch := mealTypeID(t, db, "Lunch")
	plans := store.NewPlans(db)
	created(t, plans, "Empty")
	full := created(t, plans, "Full")
	full.Days = []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: lunch, PlaceholderName: "Toast", Servings: 1}}}}
	if _, err := plans.SavePlan(context.Background(), full); err != nil {
		t.Fatal(err)
	}

	got, err := plans.ListPlans(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]app.Plan{}
	for _, plan := range got {
		byName[plan.Name] = plan
	}
	if len(got) != 2 || len(byName["Empty"].Days) != 0 || len(byName["Full"].Days[0].Meals) != 1 {
		t.Errorf("ListPlans() = %+v, want Empty with no days and Full with one meal", got)
	}
}

func TestNoPlansListAsAnEmptyList(t *testing.T) {
	got, err := store.NewPlans(open(t)).ListPlans(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if got == nil || len(got) != 0 {
		t.Errorf("ListPlans() = %#v, want an empty list", got)
	}
}

func TestDeletingAPlanTakesItsContentsAlong(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")
	lunch := mealTypeID(t, db, "Lunch")
	plans := store.NewPlans(db)
	plan := created(t, plans, "Week")
	soup := domain.RecipeID(5)
	plan.Days = []app.PlanDay{{Label: "Mon", Meals: []app.PlanMeal{{MealTypeID: lunch, RecipeID: &soup, Servings: 1}}}}
	plan.CookOrder = []domain.RecipeID{5}
	if _, err := plans.SavePlan(context.Background(), plan); err != nil {
		t.Fatal(err)
	}

	if err := plans.DeletePlan(context.Background(), plan.ID); err != nil {
		t.Fatal(err)
	}

	if _, err := plans.GetPlan(context.Background(), plan.ID); !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("GetPlan() error = %v, want ErrPlanNotFound", err)
	}
	mealTypes, err := store.NewMealTypes(db).ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, mealType := range mealTypes {
		if mealType.MealCount != 0 {
			t.Errorf("%s still counts %d meals", mealType.Name, mealType.MealCount)
		}
	}
}

func TestDeletingTheCurrentPlanLeavesNoneCurrent(t *testing.T) {
	db := open(t)
	plans := store.NewPlans(db)
	plan := created(t, plans, "Current")
	created(t, plans, "Other")
	exec(t, db, `UPDATE mealprep_plans SET is_current = 1 WHERE name = 'Current'`)

	if err := plans.DeletePlan(context.Background(), plan.ID); err != nil {
		t.Fatal(err)
	}

	got, err := plans.ListPlans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Current {
		t.Errorf("ListPlans() = %+v, want Other, not current", got)
	}
}

func TestADeletedPlansIDIsNotGivenToTheNextPlan(t *testing.T) {
	plans := store.NewPlans(open(t))
	deleted := created(t, plans, "Deleted")
	if err := plans.DeletePlan(context.Background(), deleted.ID); err != nil {
		t.Fatal(err)
	}

	next := created(t, plans, "Next")

	if next.ID == deleted.ID {
		t.Errorf("CreatePlan() id = %d, the deleted plan's", next.ID)
	}
	if _, err := plans.GetPlan(context.Background(), deleted.ID); !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("GetPlan(deleted) error = %v, want ErrPlanNotFound", err)
	}
}

func TestRecipesByIDReturnsWhatAPlanNeeds(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")
	addRecipe(t, db, 6, "Bread")
	exec(t, db, `INSERT INTO mealprep_ingredients (recipe_id, position, amount, unit, name) VALUES
		(5, 1, 2, NULL, 'carrots'), (5, 0, 500, 'ml', 'stock')`)

	got, err := store.NewPlans(db).RecipesByID(context.Background(), []domain.RecipeID{5, 99})
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Recipe{{
		ID: 5, Name: "Soup", Servings: 4, Description: "Stir.",
		MacroOverride: &domain.Macros{Calories: 100, Protein: 10, Carbs: 20, Fat: 5},
		Ingredients: []domain.Ingredient{
			{Name: "stock", Amount: 500, Unit: "ml"},
			{Name: "carrots", Amount: 2},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RecipesByID() = %+v, want %+v", got, want)
	}
}

func TestRecipesByIDWithNoIDsIsAnEmptyList(t *testing.T) {
	db := open(t)
	addRecipe(t, db, 5, "Soup")

	got, err := store.NewPlans(db).RecipesByID(context.Background(), []domain.RecipeID{})
	if err != nil {
		t.Fatal(err)
	}

	if got == nil || len(got) != 0 {
		t.Errorf("RecipesByID() = %#v, want an empty list", got)
	}
}

func currentPlan(t *testing.T, plans *store.Plans) *int64 {
	t.Helper()
	id, err := plans.CurrentPlan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func setCurrent(t *testing.T, plans *store.Plans, id *int64) {
	t.Helper()
	if err := plans.SetCurrentPlan(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func TestNoPlanIsCurrentAtFirst(t *testing.T) {
	plans := store.NewPlans(open(t))
	created(t, plans, "Week")

	if got := currentPlan(t, plans); got != nil {
		t.Errorf("CurrentPlan() = %d, want none", *got)
	}
}

func TestMarkingAPlanMovesCurrentToIt(t *testing.T) {
	plans := store.NewPlans(open(t))
	first, second := created(t, plans, "First"), created(t, plans, "Second")

	setCurrent(t, plans, &first.ID)
	setCurrent(t, plans, &second.ID)

	if got := currentPlan(t, plans); got == nil || *got != second.ID {
		t.Errorf("CurrentPlan() = %v, want %d", got, second.ID)
	}
	list, err := plans.ListPlans(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range list {
		if want := plan.ID == second.ID; plan.Current != want {
			t.Errorf("plan %q Current = %v, want %v", plan.Name, plan.Current, want)
		}
	}
}

func TestMarkingTheCurrentPlanAgainKeepsIt(t *testing.T) {
	plans := store.NewPlans(open(t))
	plan := created(t, plans, "Week")
	setCurrent(t, plans, &plan.ID)

	setCurrent(t, plans, &plan.ID)

	if got := currentPlan(t, plans); got == nil || *got != plan.ID {
		t.Errorf("CurrentPlan() = %v, want %d", got, plan.ID)
	}
}

func TestSettingNoPlanClearsCurrent(t *testing.T) {
	plans := store.NewPlans(open(t))
	plan := created(t, plans, "Week")
	setCurrent(t, plans, &plan.ID)

	setCurrent(t, plans, nil)

	if got := currentPlan(t, plans); got != nil {
		t.Errorf("CurrentPlan() = %d, want none", *got)
	}
}

func TestMarkingAnUnknownPlanKeepsTheCurrentOne(t *testing.T) {
	plans := store.NewPlans(open(t))
	plan := created(t, plans, "Week")
	setCurrent(t, plans, &plan.ID)
	unknown := plan.ID + 1

	err := plans.SetCurrentPlan(context.Background(), &unknown)

	if !errors.Is(err, app.ErrPlanNotFound) {
		t.Errorf("SetCurrentPlan() error = %v, want ErrPlanNotFound", err)
	}
	if got := currentPlan(t, plans); got == nil || *got != plan.ID {
		t.Errorf("CurrentPlan() = %v, want %d", got, plan.ID)
	}
}

func TestDeletingTheCurrentPlanLeavesNone(t *testing.T) {
	plans := store.NewPlans(open(t))
	plan := created(t, plans, "Week")
	setCurrent(t, plans, &plan.ID)

	if err := plans.DeletePlan(context.Background(), plan.ID); err != nil {
		t.Fatal(err)
	}

	if got := currentPlan(t, plans); got != nil {
		t.Errorf("CurrentPlan() = %d, want none", *got)
	}
}

func TestMarkingLeavesThePlansRevisionAndChangeTime(t *testing.T) {
	plans := store.NewPlans(open(t))
	plan := created(t, plans, "Week")

	setCurrent(t, plans, &plan.ID)

	got, err := plans.GetPlan(context.Background(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := plan
	want.Current = true
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetPlan() = %+v, want %+v", got, want)
	}
}

func TestSavingACurrentPlanKeepsItCurrent(t *testing.T) {
	plans := store.NewPlans(open(t))
	plan := created(t, plans, "Week")
	setCurrent(t, plans, &plan.ID)

	plan.Current = false
	if _, err := plans.SavePlan(context.Background(), plan); err != nil {
		t.Fatal(err)
	}

	if got := currentPlan(t, plans); got == nil || *got != plan.ID {
		t.Errorf("CurrentPlan() = %v, want %d", got, plan.ID)
	}
}

var _ app.PlanStore = (*store.Plans)(nil)
