package app_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

func kcal(value float64) *float64 { return &value }

var mealTypes = fakeMealTypes{{ID: 1, Name: "Breakfast"}, {ID: 2, Name: "Lunch"}}

type fakeMealTypes []domain.MealType

func (f fakeMealTypes) ListMealTypes(context.Context) ([]domain.MealType, error) {
	return slices.Clone(f), nil
}

type noGoals struct{ app.GoalStore }

func (noGoals) ListGoals(context.Context) ([]domain.GoalVersion, error) {
	return []domain.GoalVersion{}, nil
}

func (noGoals) OneDayGoal(context.Context, domain.Date) (*domain.Macros, error) {
	return nil, nil
}

func (noGoals) Tolerances(context.Context) (*domain.Tolerances, error) {
	return nil, nil
}

// fakeEntries keeps entries in memory in the order they were added. It holds
// only what re-adding recent entries uses; anything else panics.
type fakeEntries struct {
	app.EntryStore
	entries []domain.Entry
}

func (f *fakeEntries) AddEntries(_ context.Context, entries []domain.Entry) ([]domain.Entry, error) {
	added := slices.Clone(entries)
	for i := range added {
		added[i].ID = domain.EntryID(len(f.entries) + 1)
		f.entries = append(f.entries, added[i])
	}
	return added, nil
}

func (f *fakeEntries) EntriesOn(_ context.Context, date domain.Date) ([]domain.Entry, error) {
	on := []domain.Entry{}
	for _, entry := range f.entries {
		if entry.Date == date {
			on = append(on, entry)
		}
	}
	return on, nil
}

func (f *fakeEntries) LatestEntries(_ context.Context, mealType domain.MealTypeID) ([]domain.Entry, error) {
	latest := []domain.Entry{}
	for _, entry := range slices.Backward(f.entries) {
		if entry.MealTypeID == mealType {
			latest = append(latest, entry)
		}
	}
	return latest, nil
}

func (f *fakeEntries) EntryByID(_ context.Context, id domain.EntryID) (domain.Entry, error) {
	for _, entry := range f.entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return domain.Entry{}, app.ErrEntryNotFound
}

type fakeFoods map[domain.FoodID]domain.Food

func (f fakeFoods) Food(_ context.Context, id domain.FoodID) (domain.Food, error) {
	food, ok := f[id]
	if !ok {
		return domain.Food{}, app.ErrFoodNotFound
	}
	return food, nil
}

type fakeRecipes struct {
	app.RecipeReader
	recipes map[domain.RecipeID]domain.Recipe
}

func (f fakeRecipes) Recipe(_ context.Context, id domain.RecipeID) (domain.Recipe, error) {
	recipe, ok := f.recipes[id]
	if !ok {
		return domain.Recipe{}, app.ErrRecipeNotFound
	}
	return recipe, nil
}

var oats = domain.Food{ID: 7, Name: "Oats", Basis: "g", Macros: domain.Macros{Calories: 380, Protein: 13, Carbs: 60, Fat: 7},
	Portions: []domain.Portion{{Name: "szklanka", Amount: 90}}}

var chili = domain.Recipe{ID: 12, Name: "Chili", Macros: &domain.Macros{Calories: 500, Protein: 30, Carbs: 40, Fat: 20}}

type world struct {
	days    *app.Days
	entries *fakeEntries
	foods   fakeFoods
	recipes fakeRecipes
}

func newWorld() world {
	w := world{
		entries: &fakeEntries{},
		foods:   fakeFoods{oats.ID: oats},
		recipes: fakeRecipes{recipes: map[domain.RecipeID]domain.Recipe{chili.ID: chili}},
	}
	w.days = app.NewDays(mealTypes, w.entries, noGoals{}, w.foods, nil, w.recipes, requestkeys.New(nil, nil))
	return w
}

// eaten adds an entry as if on an earlier date, and returns its id.
func (w world) eaten(t *testing.T, entry domain.Entry) domain.EntryID {
	t.Helper()
	entry.Date, entry.MealTypeID = "2026-12-01", 1
	added, err := w.entries.AddEntries(context.Background(), []domain.Entry{entry})
	if err != nil {
		t.Fatal(err)
	}
	return added[0].ID
}

// addAgain re-adds the entry with id to lunch on 2026-12-05 and returns the
// entry it added.
func (w world) addAgain(t *testing.T, id domain.EntryID) domain.Entry {
	t.Helper()
	day, err := w.days.AddRecentAgain(context.Background(), "", "2026-12-05", 2, id)
	if err != nil {
		t.Fatal(err)
	}
	entries := day.Groups[1].Entries
	if day.Date != "2026-12-05" || len(entries) == 0 {
		t.Fatalf("day = %+v, want a lunch entry on 2026-12-05", day)
	}
	return entries[len(entries)-1]
}

func TestAddingARecentFoodAgainCopiesTheFoodAsItIsNowInTheSameAmount(t *testing.T) {
	w := newWorld()
	old := domain.NewFoodEntry(domain.Food{ID: 7, Name: "Old oats", Basis: "g", Macros: domain.Macros{Calories: 350},
		Portions: []domain.Portion{{Name: "szklanka", Amount: 80}}}, 2, "szklanka")
	id := w.eaten(t, domain.Entry{Food: &old, PlanName: "Prep week"})

	got := w.addAgain(t, id)

	want := domain.NewFoodEntry(oats, 2, "szklanka")
	if !reflect.DeepEqual(got.Food, &want) || got.PlanName != "" {
		t.Errorf("added again = %+v from plan %q, want %+v from none", got.Food, got.PlanName, want)
	}
}

func TestAddingARecentFoodAgainUsesTheEntrysCopyOnceTheFoodIsDeleted(t *testing.T) {
	w := newWorld()
	old := domain.NewFoodEntry(domain.Food{ID: 8, Name: "Muesli", Basis: "g", Macros: domain.Macros{Calories: 400}}, 60, "g")
	id := w.eaten(t, domain.Entry{Food: &old})

	got := w.addAgain(t, id)

	if !reflect.DeepEqual(got.Food, &old) {
		t.Errorf("added again = %+v, want the entry's copy %+v", got.Food, old)
	}
}

func TestAddingARecentFoodAgainUsesTheEntrysCopyWhenTheFoodLostItsUnit(t *testing.T) {
	w := newWorld()
	old := domain.NewFoodEntry(domain.Food{ID: 7, Name: "Oats", Basis: "g", Macros: domain.Macros{Calories: 350},
		Portions: []domain.Portion{{Name: "łyżka", Amount: 10}}}, 3, "łyżka")
	id := w.eaten(t, domain.Entry{Food: &old})

	got := w.addAgain(t, id)

	if !reflect.DeepEqual(got.Food, &old) {
		t.Errorf("added again = %+v, want the entry's copy %+v", got.Food, old)
	}
}

func TestAddingARecentRecipeAgainCopiesTheRecipeAsItIsNowElseTheEntrysCopy(t *testing.T) {
	w := newWorld()
	stale := domain.NewRecipeEntry(domain.Recipe{ID: 12, Name: "Old chili"}, 1.5)
	gone := domain.NewRecipeEntry(domain.Recipe{ID: 99, Name: "Soup", Macros: &domain.Macros{Calories: 200}}, 2)
	staleID := w.eaten(t, domain.Entry{Recipe: &stale})
	goneID := w.eaten(t, domain.Entry{Recipe: &gone})

	current := w.addAgain(t, staleID)
	if want := domain.NewRecipeEntry(chili, 1.5); !reflect.DeepEqual(current.Recipe, &want) {
		t.Errorf("chili added again = %+v, want %+v", current.Recipe, want)
	}
	fallback := w.addAgain(t, goneID)
	if !reflect.DeepEqual(fallback.Recipe, &gone) {
		t.Errorf("soup added again = %+v, want the entry's copy %+v", fallback.Recipe, gone)
	}
}

func TestAddingARecentCalorieEntryAgainCopiesIt(t *testing.T) {
	w := newWorld()
	protein := 1.5
	typed := domain.CalorieEntry{Name: "Coffee", Calories: kcal(30), Protein: &protein}
	id := w.eaten(t, domain.Entry{Calorie: typed})

	got := w.addAgain(t, id)

	if got.Kind() != domain.KindCalorie || !reflect.DeepEqual(got.Calorie, typed) {
		t.Errorf("added again = %+v, want %+v", got, typed)
	}
}

func TestAddingARecentEntryAgainNeedsTheEntryAndAMealType(t *testing.T) {
	w := newWorld()
	id := w.eaten(t, domain.Entry{Calorie: domain.CalorieEntry{Name: "Coffee", Calories: kcal(30)}})

	if _, err := w.days.AddRecentAgain(context.Background(), "", "2026-12-05", 1, 99); !errors.Is(err, app.ErrEntryNotFound) {
		t.Errorf("missing entry: err = %v, want ErrEntryNotFound", err)
	}
	_, err := w.days.AddRecentAgain(context.Background(), "", "2026-12-05", 9, id)
	var invalid *app.InvalidEntryError
	if !errors.As(err, &invalid) || invalid.Problems[0].Location != "mealTypeId" {
		t.Errorf("unknown meal type: err = %v, want a problem at mealTypeId", err)
	}
	if _, err := w.days.AddRecentAgain(context.Background(), "", "5 Dec", 1, id); !errors.Is(err, app.ErrInvalidDate) {
		t.Errorf("wrong date: err = %v, want ErrInvalidDate", err)
	}
	if len(w.entries.entries) != 1 {
		t.Errorf("entries = %d, want nothing added", len(w.entries.entries))
	}
}

func TestRecentlyUsedIsTheLatestOfEachSourceInTheMealType(t *testing.T) {
	w := newWorld()
	first := domain.NewFoodEntry(oats, 50, "g")
	w.eaten(t, domain.Entry{Food: &first})
	w.eaten(t, domain.Entry{Calorie: domain.CalorieEntry{Name: "Coffee", Calories: kcal(30)}})
	again := domain.NewFoodEntry(oats, 1, "szklanka")
	w.eaten(t, domain.Entry{Food: &again})
	if _, err := w.entries.AddEntries(context.Background(), []domain.Entry{{Date: "2026-12-02", MealTypeID: 2, Calorie: domain.CalorieEntry{Name: "Toast", Calories: kcal(200)}}}); err != nil {
		t.Fatal(err)
	}

	got, err := w.days.Recent(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 || got[0].ID != 3 || got[1].ID != 2 {
		t.Errorf("recent = %+v, want the 1-szklanka oats, then coffee", got)
	}
}
