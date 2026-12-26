package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
)

// fakeMealTypeStore keeps the list in memory, as the real store keeps it in SQLite.
type fakeMealTypeStore struct {
	mealTypes []app.MealType
	err       error
}

func (f *fakeMealTypeStore) ListMealTypes(context.Context) ([]app.MealType, error) {
	return f.mealTypes, f.err
}

func (f *fakeMealTypeStore) AddMealType(_ context.Context, name string) (app.MealType, error) {
	if f.err != nil {
		return app.MealType{}, f.err
	}
	added := app.MealType{ID: int64(len(f.mealTypes) + 100), Name: name}
	f.mealTypes = append(f.mealTypes, added)
	return added, nil
}

func (f *fakeMealTypeStore) RenameMealType(_ context.Context, id int64, name string) error {
	if f.err != nil {
		return f.err
	}
	for i := range f.mealTypes {
		if f.mealTypes[i].ID == id {
			f.mealTypes[i].Name = name
			return nil
		}
	}
	return app.ErrMealTypeNotFound
}

func (f *fakeMealTypeStore) ReorderMealTypes(_ context.Context, ids []int64) error {
	if f.err != nil {
		return f.err
	}
	reordered := make([]app.MealType, 0, len(ids))
	for _, id := range ids {
		at := slices.IndexFunc(f.mealTypes, func(mealType app.MealType) bool { return mealType.ID == id })
		reordered = append(reordered, f.mealTypes[at])
	}
	f.mealTypes = reordered
	return nil
}

// DeleteMealType moves the count along with the meals. It refuses nothing, so that
// the tests pin what the use case itself checks.
func (f *fakeMealTypeStore) DeleteMealType(_ context.Context, id int64, reassignTo *int64) error {
	if f.err != nil {
		return f.err
	}
	at := slices.IndexFunc(f.mealTypes, func(mealType app.MealType) bool { return mealType.ID == id })
	if reassignTo != nil {
		target := slices.IndexFunc(f.mealTypes, func(mealType app.MealType) bool { return mealType.ID == *reassignTo })
		f.mealTypes[target].MealCount += f.mealTypes[at].MealCount
	}
	f.mealTypes = slices.Delete(f.mealTypes, at, at+1)
	return nil
}

func names(mealTypes []app.MealType) []string {
	out := make([]string, 0, len(mealTypes))
	for _, mealType := range mealTypes {
		out = append(out, mealType.Name)
	}
	return out
}

func TestListReturnsTheStoredMealTypes(t *testing.T) {
	want := []app.MealType{{ID: 2, Name: "Lunch", MealCount: 3}, {ID: 1, Name: "Dinner"}}

	got, err := app.NewMealTypes(&fakeMealTypeStore{mealTypes: want}).List(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(got, want) {
		t.Errorf("List() = %v, want %v", got, want)
	}
}

func TestListReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")

	_, err := app.NewMealTypes(&fakeMealTypeStore{err: failure}).List(context.Background())

	if !errors.Is(err, failure) {
		t.Errorf("List() error = %v, want %v", err, failure)
	}
}

func TestAddPutsTheNewMealTypeOnTheList(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch", MealCount: 4}}}

	added, err := app.NewMealTypes(store).Add(context.Background(), "Pre-workout shake")
	if err != nil {
		t.Fatal(err)
	}

	if added.Name != "Pre-workout shake" || added.MealCount != 0 {
		t.Errorf("Add() = %+v, want Pre-workout shake with no meals", added)
	}
	if got, want := names(store.mealTypes), []string{"Lunch", "Pre-workout shake"}; !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
}

func TestAddDropsTheSpaceAroundAName(t *testing.T) {
	added, err := app.NewMealTypes(&fakeMealTypeStore{}).Add(context.Background(), "  Brunch\t")
	if err != nil {
		t.Fatal(err)
	}

	if added.Name != "Brunch" {
		t.Errorf("Add() name = %q, want Brunch", added.Name)
	}
}

func TestAddRejectsANameAlreadyOnTheList(t *testing.T) {
	tests := []struct{ existing, name string }{
		{"Lunch", "Lunch"},
		{"Lunch", "LUNCH"},
		{"Lunch", "  lunch "},
		{"Śniadanie", "śniadanie"},
		{"ŻUREK", "żurek"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: tt.existing}}}

			_, err := app.NewMealTypes(store).Add(context.Background(), tt.name)

			if !errors.Is(err, app.ErrMealTypeNameTaken) {
				t.Errorf("Add() error = %v, want %v", err, app.ErrMealTypeNameTaken)
			}
			if len(store.mealTypes) != 1 {
				t.Errorf("list = %v, want nothing added", store.mealTypes)
			}
		})
	}
}

func TestAddRejectsABlankName(t *testing.T) {
	for _, name := range []string{"", "   ", "\t\n"} {
		store := &fakeMealTypeStore{}

		_, err := app.NewMealTypes(store).Add(context.Background(), name)

		if !errors.Is(err, app.ErrMealTypeNameEmpty) {
			t.Errorf("Add(%q) error = %v, want %v", name, err, app.ErrMealTypeNameEmpty)
		}
		if len(store.mealTypes) != 0 {
			t.Errorf("Add(%q) added %v", name, store.mealTypes)
		}
	}
}

func TestAddReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")

	_, err := app.NewMealTypes(&fakeMealTypeStore{err: failure}).Add(context.Background(), "Brunch")

	if !errors.Is(err, failure) {
		t.Errorf("Add() error = %v, want %v", err, failure)
	}
}

func TestRenameChangesTheNameAndKeepsTheMeals(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch", MealCount: 4}, {ID: 2, Name: "Dinner"}}}

	renamed, err := app.NewMealTypes(store).Rename(context.Background(), 1, "  Midday meal ")
	if err != nil {
		t.Fatal(err)
	}

	if want := (app.MealType{ID: 1, Name: "Midday meal", MealCount: 4}); renamed != want {
		t.Errorf("Rename() = %+v, want %+v", renamed, want)
	}
	if got, want := names(store.mealTypes), []string{"Midday meal", "Dinner"}; !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
}

func TestRenameMayChangeOnlyTheCaseOfAName(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "lunch"}}}

	renamed, err := app.NewMealTypes(store).Rename(context.Background(), 1, "Lunch")
	if err != nil {
		t.Fatal(err)
	}

	if renamed.Name != "Lunch" {
		t.Errorf("Rename() name = %q, want Lunch", renamed.Name)
	}
}

func TestRenameRejectsTheNameOfAnotherMealType(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}, {ID: 2, Name: "Śniadanie"}}}

	_, err := app.NewMealTypes(store).Rename(context.Background(), 1, "ŚNIADANIE")

	if !errors.Is(err, app.ErrMealTypeNameTaken) {
		t.Errorf("Rename() error = %v, want %v", err, app.ErrMealTypeNameTaken)
	}
	if got, want := names(store.mealTypes), []string{"Lunch", "Śniadanie"}; !slices.Equal(got, want) {
		t.Errorf("list = %q, want %q", got, want)
	}
}

func TestRenameRejectsABlankName(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}}}

	_, err := app.NewMealTypes(store).Rename(context.Background(), 1, "  ")

	if !errors.Is(err, app.ErrMealTypeNameEmpty) {
		t.Errorf("Rename() error = %v, want %v", err, app.ErrMealTypeNameEmpty)
	}
	if store.mealTypes[0].Name != "Lunch" {
		t.Errorf("name = %q, want it unchanged", store.mealTypes[0].Name)
	}
}

func TestRenameOfAnUnknownMealTypeSaysItWasNotFound(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}}}

	_, err := app.NewMealTypes(store).Rename(context.Background(), 9, "Brunch")

	if !errors.Is(err, app.ErrMealTypeNotFound) {
		t.Errorf("Rename() error = %v, want %v", err, app.ErrMealTypeNotFound)
	}
}

func TestRenameReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")

	_, err := app.NewMealTypes(&fakeMealTypeStore{err: failure}).Rename(context.Background(), 1, "Brunch")

	if !errors.Is(err, failure) {
		t.Errorf("Rename() error = %v, want %v", err, failure)
	}
}

func TestReorderPutsTheListInTheGivenOrder(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{
		{ID: 1, Name: "Breakfast"},
		{ID: 2, Name: "Lunch", MealCount: 3},
		{ID: 3, Name: "Dinner"},
	}}

	got, err := app.NewMealTypes(store).Reorder(context.Background(), []int64{3, 1, 2})
	if err != nil {
		t.Fatal(err)
	}

	want := []app.MealType{{ID: 3, Name: "Dinner"}, {ID: 1, Name: "Breakfast"}, {ID: 2, Name: "Lunch", MealCount: 3}}
	if !slices.Equal(got, want) {
		t.Errorf("Reorder() = %v, want %v", got, want)
	}
	if !slices.Equal(store.mealTypes, want) {
		t.Errorf("stored = %v, want %v", store.mealTypes, want)
	}
}

func TestReorderNeedsEveryMealTypeExactlyOnce(t *testing.T) {
	tests := map[string][]int64{
		"nothing":         nil,
		"one missing":     {1, 2},
		"a repeat":        {1, 2, 2},
		"a repeat extra":  {1, 2, 3, 3},
		"an unknown id":   {1, 2, 9},
		"one id too many": {1, 2, 3, 9},
	}
	for name, ids := range tests {
		t.Run(name, func(t *testing.T) {
			before := []app.MealType{{ID: 1, Name: "Breakfast"}, {ID: 2, Name: "Lunch"}, {ID: 3, Name: "Dinner"}}
			store := &fakeMealTypeStore{mealTypes: slices.Clone(before)}

			_, err := app.NewMealTypes(store).Reorder(context.Background(), ids)

			if !errors.Is(err, app.ErrMealTypeOrderInvalid) {
				t.Errorf("Reorder(%v) error = %v, want %v", ids, err, app.ErrMealTypeOrderInvalid)
			}
			if !slices.Equal(store.mealTypes, before) {
				t.Errorf("stored = %v, want it left as %v", store.mealTypes, before)
			}
		})
	}
}

func TestReorderReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")

	_, err := app.NewMealTypes(&fakeMealTypeStore{err: failure}).Reorder(context.Background(), nil)

	if !errors.Is(err, failure) {
		t.Errorf("Reorder() error = %v, want %v", err, failure)
	}
}

func reassignTo(id int64) *int64 {
	return &id
}

func TestDeleteRemovesAnUnusedMealType(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}, {ID: 2, Name: "Dinner", MealCount: 2}}}

	if err := app.NewMealTypes(store).Delete(context.Background(), 1, nil); err != nil {
		t.Fatal(err)
	}

	if want := []app.MealType{{ID: 2, Name: "Dinner", MealCount: 2}}; !slices.Equal(store.mealTypes, want) {
		t.Errorf("stored = %v, want %v", store.mealTypes, want)
	}
}

func TestDeleteOfAUsedMealTypeNeedsATypeToMoveItsMealsTo(t *testing.T) {
	before := []app.MealType{{ID: 1, Name: "Lunch", MealCount: 3}, {ID: 2, Name: "Dinner"}}
	store := &fakeMealTypeStore{mealTypes: slices.Clone(before)}

	err := app.NewMealTypes(store).Delete(context.Background(), 1, nil)

	var inUse *app.MealTypeInUseError
	if !errors.As(err, &inUse) || inUse.MealCount != 3 {
		t.Fatalf("Delete() error = %v, want it in use by 3 meals", err)
	}
	if !slices.Equal(store.mealTypes, before) {
		t.Errorf("stored = %v, want it left as %v", store.mealTypes, before)
	}
}

func TestDeleteMovesTheMealsToTheChosenType(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{
		{ID: 1, Name: "Lunch", MealCount: 3},
		{ID: 2, Name: "Dinner", MealCount: 2},
		{ID: 3, Name: "Snack", MealCount: 1},
	}}

	if err := app.NewMealTypes(store).Delete(context.Background(), 1, reassignTo(2)); err != nil {
		t.Fatal(err)
	}

	want := []app.MealType{{ID: 2, Name: "Dinner", MealCount: 5}, {ID: 3, Name: "Snack", MealCount: 1}}
	if !slices.Equal(store.mealTypes, want) {
		t.Errorf("stored = %v, want %v", store.mealTypes, want)
	}
}

func TestDeleteOfAnUnusedMealTypeMayStillNameAType(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}, {ID: 2, Name: "Dinner", MealCount: 2}}}

	if err := app.NewMealTypes(store).Delete(context.Background(), 1, reassignTo(2)); err != nil {
		t.Fatal(err)
	}

	if want := []app.MealType{{ID: 2, Name: "Dinner", MealCount: 2}}; !slices.Equal(store.mealTypes, want) {
		t.Errorf("stored = %v, want %v", store.mealTypes, want)
	}
}

func TestDeleteRefusesToMoveMealsSomewhereTheyCantGo(t *testing.T) {
	tests := map[string]int64{"the type being deleted": 1, "an unknown type": 9}
	for name, target := range tests {
		t.Run(name, func(t *testing.T) {
			before := []app.MealType{{ID: 1, Name: "Lunch", MealCount: 3}, {ID: 2, Name: "Dinner"}}
			store := &fakeMealTypeStore{mealTypes: slices.Clone(before)}

			err := app.NewMealTypes(store).Delete(context.Background(), 1, reassignTo(target))

			if !errors.Is(err, app.ErrMealTypeReassignInvalid) {
				t.Errorf("Delete() error = %v, want %v", err, app.ErrMealTypeReassignInvalid)
			}
			if !slices.Equal(store.mealTypes, before) {
				t.Errorf("stored = %v, want it left as %v", store.mealTypes, before)
			}
		})
	}
}

func TestDeleteRefusesTheLastMealType(t *testing.T) {
	tests := map[string]struct {
		mealCount int
		target    *int64
	}{
		"unused":                    {},
		"unused, naming a type":     {target: reassignTo(9)},
		"used":                      {mealCount: 3},
		"used, naming a type":       {mealCount: 3, target: reassignTo(9)},
		"used, naming itself":       {mealCount: 3, target: reassignTo(1)},
		"unused, naming itself too": {target: reassignTo(1)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			before := []app.MealType{{ID: 1, Name: "Lunch", MealCount: tt.mealCount}}
			store := &fakeMealTypeStore{mealTypes: slices.Clone(before)}

			err := app.NewMealTypes(store).Delete(context.Background(), 1, tt.target)

			if !errors.Is(err, app.ErrMealTypeIsLast) {
				t.Errorf("Delete() error = %v, want %v", err, app.ErrMealTypeIsLast)
			}
			if !slices.Equal(store.mealTypes, before) {
				t.Errorf("stored = %v, want it left as %v", store.mealTypes, before)
			}
		})
	}
}

func TestDeleteOfAnUnknownMealTypeSaysItWasNotFound(t *testing.T) {
	store := &fakeMealTypeStore{mealTypes: []app.MealType{{ID: 1, Name: "Lunch"}}}

	err := app.NewMealTypes(store).Delete(context.Background(), 9, reassignTo(1))

	if !errors.Is(err, app.ErrMealTypeNotFound) {
		t.Errorf("Delete() error = %v, want %v", err, app.ErrMealTypeNotFound)
	}
}

func TestDeleteReportsAStoreFailure(t *testing.T) {
	failure := errors.New("disk gone")

	err := app.NewMealTypes(&fakeMealTypeStore{err: failure}).Delete(context.Background(), 1, nil)

	if !errors.Is(err, failure) {
		t.Errorf("Delete() error = %v, want %v", err, failure)
	}
}

func TestDeleteSaysHowManyMealsAreInTheWay(t *testing.T) {
	tests := map[int]string{1: "this meal type is still used by 1 meal", 3: "this meal type is still used by 3 meals"}
	for count, want := range tests {
		if got := (&app.MealTypeInUseError{MealCount: count}).Error(); got != want {
			t.Errorf("Error() = %q, want %q", got, want)
		}
	}
}
