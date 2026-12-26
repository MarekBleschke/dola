package store_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/database"
)

func open(t *testing.T) *sql.DB {
	t.Helper()
	db, _, err := database.Open(filepath.Join(t.TempDir(), "ziva.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func TestMealTypesAreListedInTheirOrder(t *testing.T) {
	db := open(t)
	exec(t, db, `UPDATE mealprep_meal_types SET position = 10 WHERE name = 'Breakfast'`)

	got, err := store.NewMealTypes(db).ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(got))
	for _, mealType := range got {
		names = append(names, mealType.Name)
	}
	if want := []string{"Lunch", "Dinner", "Snack", "Breakfast"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
}

func TestMealTypesCountTheMealsThatUseThem(t *testing.T) {
	db := open(t)
	exec(t, db, `INSERT INTO mealprep_plans (id, name) VALUES (1, 'Week')`)
	exec(t, db, `INSERT INTO mealprep_plan_days (id, plan_id, position, label) VALUES (1, 1, 0, 'Monday')`)
	exec(t, db, `INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, placeholder_name, servings)
		SELECT 1, 0, id, 'Toast', 1 FROM mealprep_meal_types WHERE name = 'Lunch'
		UNION ALL
		SELECT 1, 1, id, 'Soup', 1 FROM mealprep_meal_types WHERE name = 'Lunch'`)

	got, err := store.NewMealTypes(db).ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}
	for _, mealType := range got {
		counts[mealType.Name] = mealType.MealCount
	}
	if counts["Lunch"] != 2 || counts["Dinner"] != 0 {
		t.Errorf("counts = %v, want Lunch 2 and Dinner 0", counts)
	}
}

func TestAnEmptyMealTypeListIsNotNil(t *testing.T) {
	db := open(t)
	exec(t, db, `DELETE FROM mealprep_meal_types`)

	got, err := store.NewMealTypes(db).ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if got == nil || len(got) != 0 {
		t.Errorf("ListMealTypes() = %#v, want an empty list", got)
	}
}

func listedNames(t *testing.T, mealTypes *store.MealTypes) []string {
	t.Helper()
	got, err := mealTypes.ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(got))
	for _, mealType := range got {
		names = append(names, mealType.Name)
	}
	return names
}

func TestAnAddedMealTypeGoesToTheEndOfTheList(t *testing.T) {
	db := open(t)
	exec(t, db, `UPDATE mealprep_meal_types SET position = 40 WHERE name = 'Breakfast'`)
	mealTypes := store.NewMealTypes(db)

	added, err := mealTypes.AddMealType(context.Background(), "Brunch")
	if err != nil {
		t.Fatal(err)
	}

	if added.ID == 0 || added.Name != "Brunch" || added.MealCount != 0 {
		t.Errorf("AddMealType() = %+v, want a new Brunch with no meals", added)
	}
	want := []string{"Lunch", "Dinner", "Snack", "Breakfast", "Brunch"}
	if got := listedNames(t, mealTypes); !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}

func TestTheFirstMealTypeCanGoOnAnEmptyList(t *testing.T) {
	db := open(t)
	exec(t, db, `DELETE FROM mealprep_meal_types`)
	mealTypes := store.NewMealTypes(db)

	if _, err := mealTypes.AddMealType(context.Background(), "Brunch"); err != nil {
		t.Fatal(err)
	}

	if got, want := listedNames(t, mealTypes), []string{"Brunch"}; !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}

func TestAddingANameTheDatabaseRefusesSaysItIsTaken(t *testing.T) {
	_, err := store.NewMealTypes(open(t)).AddMealType(context.Background(), "LUNCH")

	if !errors.Is(err, app.ErrMealTypeNameTaken) {
		t.Errorf("AddMealType() error = %v, want %v", err, app.ErrMealTypeNameTaken)
	}
}

func TestRenamingKeepsAMealTypesPlaceAndMeals(t *testing.T) {
	db := open(t)
	exec(t, db, `INSERT INTO mealprep_plans (id, name) VALUES (1, 'Week')`)
	exec(t, db, `INSERT INTO mealprep_plan_days (id, plan_id, position, label) VALUES (1, 1, 0, 'Monday')`)
	exec(t, db, `INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, placeholder_name, servings)
		SELECT 1, 0, id, 'Toast', 1 FROM mealprep_meal_types WHERE name = 'Lunch'`)
	mealTypes := store.NewMealTypes(db)
	before, err := mealTypes.ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if err := mealTypes.RenameMealType(context.Background(), before[1].ID, "Midday meal"); err != nil {
		t.Fatal(err)
	}

	after, err := mealTypes.ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (app.MealType{ID: before[1].ID, Name: "Midday meal", MealCount: 1}); after[1] != want {
		t.Errorf("second meal type = %+v, want %+v", after[1], want)
	}
}

func TestRenamingAnUnknownMealTypeSaysItWasNotFound(t *testing.T) {
	err := store.NewMealTypes(open(t)).RenameMealType(context.Background(), 999, "Brunch")

	if !errors.Is(err, app.ErrMealTypeNotFound) {
		t.Errorf("RenameMealType() error = %v, want %v", err, app.ErrMealTypeNotFound)
	}
}

func TestRenamingToANameTheDatabaseRefusesSaysItIsTaken(t *testing.T) {
	mealTypes := store.NewMealTypes(open(t))
	list, err := mealTypes.ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	err = mealTypes.RenameMealType(context.Background(), list[0].ID, "lunch")

	if !errors.Is(err, app.ErrMealTypeNameTaken) {
		t.Errorf("RenameMealType() error = %v, want %v", err, app.ErrMealTypeNameTaken)
	}
}

var _ app.MealTypeStore = (*store.MealTypes)(nil)

func TestReorderedMealTypesStayInTheirNewOrder(t *testing.T) {
	db := open(t)
	mealTypes := store.NewMealTypes(db)
	ids := mealTypeIDs(t, mealTypes)
	slices.Reverse(ids)

	if err := mealTypes.ReorderMealTypes(context.Background(), ids); err != nil {
		t.Fatal(err)
	}

	if got := mealTypeIDs(t, store.NewMealTypes(db)); !slices.Equal(got, ids) {
		t.Errorf("ids = %v, want %v", got, ids)
	}
}

func TestAMealTypeAddedAfterAReorderGoesLast(t *testing.T) {
	mealTypes := store.NewMealTypes(open(t))
	ids := mealTypeIDs(t, mealTypes)
	slices.Reverse(ids)
	if err := mealTypes.ReorderMealTypes(context.Background(), ids); err != nil {
		t.Fatal(err)
	}

	added, err := mealTypes.AddMealType(context.Background(), "Brunch")
	if err != nil {
		t.Fatal(err)
	}

	if got := mealTypeIDs(t, mealTypes); got[len(got)-1] != added.ID {
		t.Errorf("ids = %v, want %d last", got, added.ID)
	}
}

func TestAReorderNamingAGoneMealTypeChangesNothing(t *testing.T) {
	mealTypes := store.NewMealTypes(open(t))
	before := mealTypeIDs(t, mealTypes)
	ids := slices.Clone(before)
	slices.Reverse(ids)
	ids[len(ids)-1] = 9999

	err := mealTypes.ReorderMealTypes(context.Background(), ids)

	if !errors.Is(err, app.ErrMealTypeOrderInvalid) {
		t.Errorf("error = %v, want %v", err, app.ErrMealTypeOrderInvalid)
	}
	if got := mealTypeIDs(t, mealTypes); !slices.Equal(got, before) {
		t.Errorf("ids = %v, want them left as %v", got, before)
	}
}

// planWithMeals stores one plan, with a day holding a meal of each named type.
func planWithMeals(t *testing.T, db *sql.DB, id int, types ...string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO mealprep_plans (id, name) VALUES (?, 'Week')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO mealprep_plan_days (id, plan_id, position, label) VALUES (?, ?, 0, 'Monday')`, id, id); err != nil {
		t.Fatal(err)
	}
	for position, name := range types {
		_, err := db.Exec(`INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, placeholder_name, servings)
			SELECT ?, ?, id, 'Toast', 1 FROM mealprep_meal_types WHERE name = ?`, id, position, name)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func mealCounts(t *testing.T, mealTypes *store.MealTypes) map[string]int {
	t.Helper()
	list, err := mealTypes.ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, mealType := range list {
		counts[mealType.Name] = mealType.MealCount
	}
	return counts
}

func TestDeletingAnUnusedMealTypeTakesItOffTheList(t *testing.T) {
	db := open(t)
	mealTypes := store.NewMealTypes(db)

	if err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), nil); err != nil {
		t.Fatal(err)
	}

	if got, want := listedNames(t, mealTypes), []string{"Breakfast", "Dinner", "Snack"}; !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}

func TestDeletingAMealTypeMovesItsMealsInEveryPlan(t *testing.T) {
	db := open(t)
	planWithMeals(t, db, 1, "Lunch", "Dinner")
	planWithMeals(t, db, 2, "Lunch")
	mealTypes := store.NewMealTypes(db)
	dinner := mealTypeID(t, db, "Dinner")

	if err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), &dinner); err != nil {
		t.Fatal(err)
	}

	want := map[string]int{"Breakfast": 0, "Dinner": 3, "Snack": 0}
	if got := mealCounts(t, mealTypes); !maps.Equal(got, want) {
		t.Errorf("counts = %v, want %v", got, want)
	}
}

func TestMovingMealsMovesTheirPlansOnARevisionAndLeavesOthersAlone(t *testing.T) {
	db := open(t)
	planWithMeals(t, db, 1, "Lunch", "Lunch")
	planWithMeals(t, db, 2, "Dinner")
	mealTypes := store.NewMealTypes(db)
	plans := store.NewPlans(db)
	dinner := mealTypeID(t, db, "Dinner")
	before, err := plans.GetPlan(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), &dinner); err != nil {
		t.Fatal(err)
	}

	moved, err := plans.GetPlan(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Revision != before.Revision+1 {
		t.Errorf("revision = %d, want one on from %d", moved.Revision, before.Revision)
	}
	if !moved.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated at = %v, want it left as %v", moved.UpdatedAt, before.UpdatedAt)
	}
	untouched, err := plans.GetPlan(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if untouched.Revision != 1 {
		t.Errorf("other plan's revision = %d, want 1", untouched.Revision)
	}
}

// Intake entries are meals eaten in a meal type, so a type they use can't go
// without somewhere for them to move to.
func TestIntakeEntriesCountAsMealsAndMoveWithThem(t *testing.T) {
	db := open(t)
	planWithMeals(t, db, 1, "Lunch")
	exec(t, db, `INSERT INTO intake_entries (date, meal_type_id, kind, name, calories)
		SELECT '2026-12-05', id, 'calorie', 'Pizza', 900 FROM mealprep_meal_types WHERE name = 'Lunch'
		UNION ALL
		SELECT '2026-12-06', id, 'calorie', 'Soup', 300 FROM mealprep_meal_types WHERE name = 'Lunch'`)
	mealTypes := store.NewMealTypes(db)
	lunch := mealTypeID(t, db, "Lunch")

	if got := mealCounts(t, mealTypes)["Lunch"]; got != 3 {
		t.Errorf("Lunch has %d meals, want 1 planned and 2 eaten", got)
	}
	var inUse *app.MealTypeInUseError
	if err := mealTypes.DeleteMealType(context.Background(), lunch, nil); !errors.As(err, &inUse) || inUse.MealCount != 3 {
		t.Fatalf("delete without a target = %v, want it in use by 3 meals", err)
	}

	dinner := mealTypeID(t, db, "Dinner")
	if err := mealTypes.DeleteMealType(context.Background(), lunch, &dinner); err != nil {
		t.Fatal(err)
	}
	var moved int
	if err := db.QueryRow(`SELECT count(*) FROM intake_entries WHERE meal_type_id = ?`, dinner).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if moved != 2 {
		t.Errorf("%d intake entries moved to Dinner, want 2", moved)
	}
}

func TestDeletingAMealTypeWithMealsAndNoTargetSaysHowMany(t *testing.T) {
	db := open(t)
	planWithMeals(t, db, 1, "Lunch", "Lunch")
	mealTypes := store.NewMealTypes(db)

	err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), nil)

	var inUse *app.MealTypeInUseError
	if !errors.As(err, &inUse) || inUse.MealCount != 2 {
		t.Fatalf("error = %v, want it in use by 2 meals", err)
	}
	if got := mealCounts(t, mealTypes)["Lunch"]; got != 2 {
		t.Errorf("Lunch has %d meals, want its 2 left there", got)
	}
}

func TestMovingMealsToAGoneMealTypeChangesNothing(t *testing.T) {
	db := open(t)
	planWithMeals(t, db, 1, "Lunch")
	mealTypes := store.NewMealTypes(db)
	gone := int64(9999)

	err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), &gone)

	if !errors.Is(err, app.ErrMealTypeReassignInvalid) {
		t.Errorf("error = %v, want %v", err, app.ErrMealTypeReassignInvalid)
	}
	if got := mealCounts(t, mealTypes)["Lunch"]; got != 1 {
		t.Errorf("Lunch has %d meals, want its meal left there", got)
	}
	plan, err := store.NewPlans(db).GetPlan(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Revision != 1 {
		t.Errorf("revision = %d, want 1", plan.Revision)
	}
}

func TestDeletingAnUnknownMealTypeSaysItWasNotFound(t *testing.T) {
	err := store.NewMealTypes(open(t)).DeleteMealType(context.Background(), 9999, nil)

	if !errors.Is(err, app.ErrMealTypeNotFound) {
		t.Errorf("error = %v, want %v", err, app.ErrMealTypeNotFound)
	}
}

// onlyLunchLeft empties the list down to Lunch behind the use case's back.
func onlyLunchLeft(t *testing.T, db *sql.DB) {
	t.Helper()
	exec(t, db, `DELETE FROM mealprep_meal_types WHERE name <> 'Lunch'`)
}

func TestTheLastMealTypeStaysEvenIfTheUseCaseSawAnother(t *testing.T) {
	db := open(t)
	onlyLunchLeft(t, db)
	mealTypes := store.NewMealTypes(db)

	err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), nil)

	if !errors.Is(err, app.ErrMealTypeIsLast) {
		t.Errorf("error = %v, want %v", err, app.ErrMealTypeIsLast)
	}
	if got, want := listedNames(t, mealTypes), []string{"Lunch"}; !slices.Equal(got, want) {
		t.Errorf("names = %q, want %q", got, want)
	}
}

func TestTheLastMealTypeIsRefusedAsLastEvenWithMeals(t *testing.T) {
	db := open(t)
	planWithMeals(t, db, 1, "Lunch")
	onlyLunchLeft(t, db)
	mealTypes := store.NewMealTypes(db)

	err := mealTypes.DeleteMealType(context.Background(), mealTypeID(t, db, "Lunch"), nil)

	if !errors.Is(err, app.ErrMealTypeIsLast) {
		t.Errorf("error = %v, want %v", err, app.ErrMealTypeIsLast)
	}
	if got := mealCounts(t, mealTypes)["Lunch"]; got != 1 {
		t.Errorf("Lunch has %d meals, want its meal left there", got)
	}
}

func TestDeletingEveryMealTypeAtOnceLeavesOne(t *testing.T) {
	db := open(t)
	mealTypes := store.NewMealTypes(db)
	ids := mealTypeIDs(t, mealTypes)

	var deletes sync.WaitGroup
	failures := make([]error, len(ids))
	for i, id := range ids {
		deletes.Go(func() {
			failures[i] = mealTypes.DeleteMealType(context.Background(), id, nil)
		})
	}
	deletes.Wait()

	if got := listedNames(t, mealTypes); len(got) != 1 {
		t.Errorf("names = %q, want one left", got)
	}
	for _, failure := range failures {
		if failure != nil && !errors.Is(failure, app.ErrMealTypeIsLast) {
			t.Errorf("error = %v, want nil or %v", failure, app.ErrMealTypeIsLast)
		}
	}
}

func mealTypeIDs(t *testing.T, mealTypes *store.MealTypes) []int64 {
	t.Helper()
	list, err := mealTypes.ListMealTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 0, len(list))
	for _, mealType := range list {
		ids = append(ids, mealType.ID)
	}
	return ids
}
