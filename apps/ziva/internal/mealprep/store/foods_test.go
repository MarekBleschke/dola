package store_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/store"
)

var _ app.FoodStore = (*store.Foods)(nil)

func oatsFood() domain.Food {
	return domain.Food{
		Name:     "Płatki owsiane",
		Basis:    domain.BasisGrams,
		Macros:   domain.Macros{Calories: 372, Protein: 13.5, Carbs: 58.7, Fat: 7},
		Barcode:  "05900259000002",
		Portions: []domain.Portion{{Name: "łyżka", Amount: 10}, {Name: "szklanka", Amount: 90}},
	}
}

func TestAFoodIsStoredWhole(t *testing.T) {
	ctx := context.Background()
	foods := store.NewFoods(open(t))

	created, err := foods.CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}
	want := oatsFood()
	want.ID, want.Revision = created.ID, 1
	if !reflect.DeepEqual(created, want) {
		t.Errorf("CreateFood() = %+v, want %+v", created, want)
	}

	byBarcode, found, err := foods.FoodByBarcode(ctx, "05900259000002")
	if err != nil || !found || !reflect.DeepEqual(byBarcode, want) {
		t.Errorf("FoodByBarcode() = %+v, %v, %v", byBarcode, found, err)
	}
	listed, err := foods.ListFoods(ctx)
	if err != nil || !reflect.DeepEqual(listed, []domain.Food{want}) {
		t.Errorf("ListFoods() = %+v, %v", listed, err)
	}
}

func TestAFoodWithoutBarcodeOrPortionsReadsBackEmpty(t *testing.T) {
	ctx := context.Background()
	foods := store.NewFoods(open(t))
	milk := domain.Food{Name: "Mleko", Basis: domain.BasisMillilitres, Macros: domain.Macros{Calories: 46}, Portions: []domain.Portion{}}

	for range 2 {
		if _, err := foods.CreateFood(ctx, milk); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := foods.ListFoods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, food := range listed {
		if food.Barcode != "" || food.Portions == nil || len(food.Portions) != 0 {
			t.Errorf("food = %+v, want no barcode and no portions", food)
		}
	}
	if _, found, err := foods.FoodByBarcode(ctx, "05900259000002"); found || err != nil {
		t.Errorf("FoodByBarcode() = %v, %v, want not found", found, err)
	}
}

func TestUpdatingAFoodReplacesItsPortions(t *testing.T) {
	ctx := context.Background()
	foods := store.NewFoods(open(t))
	created, err := foods.CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}
	changed := created
	changed.Name = "Płatki górskie"
	changed.Barcode = ""
	changed.Portions = []domain.Portion{{Name: "ŁYŻKA", Amount: 12}}

	updated, err := foods.UpdateFood(ctx, changed, 1)
	if err != nil {
		t.Fatal(err)
	}
	changed.Revision = 2
	if !reflect.DeepEqual(updated, changed) {
		t.Errorf("UpdateFood() = %+v, want %+v", updated, changed)
	}
	if _, err := foods.UpdateFood(ctx, domain.Food{ID: 404, Name: "x", Basis: domain.BasisGrams}, 1); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("UpdateFood(404) error = %v, want ErrFoodNotFound", err)
	}
	stale := changed
	stale.Portions = nil
	if _, err := foods.UpdateFood(ctx, stale, 1); !errors.Is(err, app.ErrStaleFood) {
		t.Errorf("UpdateFood() from revision 1 error = %v, want ErrStaleFood", err)
	}
	if read, err := foods.Food(ctx, created.ID); err != nil || !reflect.DeepEqual(read, changed) {
		t.Errorf("after the refusal Food() = %+v, %v, want %+v", read, err, changed)
	}
}

func TestTheDatabaseRefusesASecondFoodWithTheSameBarcode(t *testing.T) {
	ctx := context.Background()
	foods := store.NewFoods(open(t))
	if _, err := foods.CreateFood(ctx, oatsFood()); err != nil {
		t.Fatal(err)
	}
	other := oatsFood()
	other.Name = "Inne płatki"
	if _, err := foods.CreateFood(ctx, other); !errors.Is(err, app.ErrFoodBarcodeTaken) {
		t.Errorf("CreateFood() error = %v, want ErrFoodBarcodeTaken", err)
	}
	other.Barcode = ""
	created, err := foods.CreateFood(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	created.Barcode = "05900259000002"
	if _, err := foods.UpdateFood(ctx, created, 1); !errors.Is(err, app.ErrFoodBarcodeTaken) {
		t.Errorf("UpdateFood() error = %v, want ErrFoodBarcodeTaken", err)
	}
}

func TestDeletingAFoodRemovesItAndItsPortionsAndNeverReusesItsID(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	foods := store.NewFoods(db)
	created, err := foods.CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := foods.DeleteFood(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := foods.Food(ctx, created.ID); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("Food() error = %v, want ErrFoodNotFound", err)
	}
	var portions int
	if err := db.QueryRow(`SELECT count(*) FROM mealprep_food_portions`).Scan(&portions); err != nil || portions != 0 {
		t.Errorf("portions left = %d, %v", portions, err)
	}
	if _, err := foods.DeleteFood(ctx, created.ID); !errors.Is(err, app.ErrFoodNotFound) {
		t.Errorf("DeleteFood() again error = %v, want ErrFoodNotFound", err)
	}
	next, err := foods.CreateFood(ctx, oatsFood())
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == created.ID {
		t.Errorf("the new food took deleted id %d", next.ID)
	}
}
