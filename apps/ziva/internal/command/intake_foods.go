package command

import (
	"context"
	"errors"

	intakeapp "github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	intakedomain "github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	mealprepapp "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/app"
	mealprepdomain "github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
)

// intakeFoods is intake's port for Foods its entries create, answered by meal
// prep's food use cases: copying a Catalog product into a Food, reusing the
// one copied before, and creating a new Food are meal prep's rules, so intake
// never writes Foods itself (ADR 0008). The Food and the entry are stored in
// one transaction, which both modules' stores join.
type intakeFoods struct {
	foods        *mealprepapp.Foods
	transactions mealprepapp.Transactions
}

var _ intakeapp.FoodResolver = intakeFoods{}

// WithFood resolves ref through meal prep and runs use with the Food, all in
// one transaction.
func (f intakeFoods) WithFood(ctx context.Context, ref intakeapp.FoodReference, use func(ctx context.Context, food intakedomain.Food) error) error {
	return f.transactions.InTransaction(ctx, func(ctx context.Context) error {
		food, err := f.foods.Resolve(ctx, toMealPrepReference(ref))
		if err != nil {
			return toIntakeFoodError(err)
		}
		return use(ctx, toIntakeFood(food))
	})
}

func toMealPrepReference(ref intakeapp.FoodReference) mealprepapp.FoodReference {
	converted := mealprepapp.FoodReference{ID: mealprepdomain.FoodID(ref.ID), CatalogKey: ref.CatalogKey}
	if n := ref.New; n != nil {
		m := n.Macros
		converted.New = &mealprepapp.NewFood{
			Name: n.Name, Basis: mealprepdomain.Basis(n.Basis),
			Macros: mealprepdomain.Macros{Calories: m.Calories, Protein: m.Protein, Carbs: m.Carbs, Fat: m.Fat},
		}
		if n.Portion != nil {
			converted.New.Portion = &mealprepdomain.Portion{Name: n.Portion.Name, Amount: n.Portion.Amount}
		}
	}
	return converted
}

func toIntakeFood(food mealprepdomain.Food) intakedomain.Food {
	m := food.Macros
	portions := make([]intakedomain.Portion, 0, len(food.Portions))
	for _, portion := range food.Portions {
		portions = append(portions, intakedomain.Portion{Name: portion.Name, Amount: portion.Amount})
	}
	return intakedomain.Food{
		ID: intakedomain.FoodID(food.ID), Name: food.Name, Basis: string(food.Basis),
		Macros:   intakedomain.Macros{Calories: m.Calories, Protein: m.Protein, Carbs: m.Carbs, Fat: m.Fat},
		Portions: portions,
	}
}

// toIntakeFoodError maps meal prep's errors about a Food reference onto
// intake's, and returns any other unchanged.
func toIntakeFoodError(err error) error {
	var invalid *mealprepapp.InvalidFoodError
	switch {
	case errors.As(err, &invalid):
		return &intakeapp.InvalidFoodError{Problems: invalid.Problems}
	case errors.Is(err, mealprepapp.ErrFoodNotFound):
		return intakeapp.ErrFoodNotFound
	case errors.Is(err, mealprepapp.ErrCatalogProductNotFound):
		return intakeapp.ErrCatalogProductNotFound
	case errors.Is(err, mealprepapp.ErrCatalogProductIncomplete):
		return intakeapp.ErrCatalogProductIncomplete
	}
	return err
}
