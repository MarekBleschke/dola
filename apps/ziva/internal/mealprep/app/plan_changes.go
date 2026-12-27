package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// The use cases that change one day or meal of a plan. They need no revision:
// each reads the plan and saves it in one transaction, so changes made at the
// same time follow each other and none is lost. They raise the revision, which
// refuses a whole save of the plan as it was before.

// PlanPartNotFoundError means the plan has no day or meal with an ID it was
// asked for.
type PlanPartNotFoundError struct {
	Part string // "day" or "meal"
	ID   int64
}

func (e *PlanPartNotFoundError) Error() string {
	return fmt.Sprintf("this plan has no %s %d", e.Part, e.ID)
}

// Placement says where in a plan a day goes.
type Placement string

// The placements of a day.
const (
	PlaceTop    Placement = "top"
	PlaceBottom Placement = "bottom"
	PlaceAfter  Placement = "after"
)

// DayPlace is where in its plan a day goes. The zero value is the bottom.
type DayPlace struct {
	Place Placement
	// After is the ID of the day it follows, with PlaceAfter only.
	After *int64
}

// MealChange holds what changes in a meal. A nil field stays as it is, but a
// recipe takes the place of a placeholder, and a placeholder that of a recipe.
type MealChange struct {
	// DayID moves the meal to another day of its plan.
	DayID           *int64
	MealTypeID      *int64
	RecipeID        *domain.RecipeID
	PlaceholderName *string
	Servings        *float64
}

// AddDay adds a new day with its meals to a plan. It returns the plan and the ID
// of the day. Repeated under the same key, it adds nothing and returns the plan
// as it is now.
func (p *Plans) AddDay(ctx context.Context, key requestkeys.Key, planID int64, day PlanDay, place DayPlace) (Plan, int64, error) {
	content := struct {
		PlanID int64
		Day    PlanDay
		Place  DayPlace
	}{planID, day, place}
	return p.addOnce(ctx, key, "add-plan-day", planID, content, (*Plan).dayIDs, func(ctx context.Context, plan *Plan, mealTypes []MealType) error {
		at := func(index int) string { return fmt.Sprintf("meals[%d].", index) }
		if err := p.checkGiven(ctx, day.Meals, mealTypes, at); err != nil {
			return err
		}
		return plan.insertDay(day, place)
	})
}

// RenameDay gives a day another label.
func (p *Plans) RenameDay(ctx context.Context, planID, dayID int64, label string) (Plan, error) {
	return p.change(ctx, planID, func(_ context.Context, plan *Plan, _ []MealType) error {
		index, err := plan.dayIndex(dayID)
		if err != nil {
			return err
		}
		plan.Days[index].Label = label
		return nil
	})
}

// MoveDay puts a day, with its meals, in another place of its plan.
func (p *Plans) MoveDay(ctx context.Context, planID, dayID int64, place DayPlace) (Plan, error) {
	return p.change(ctx, planID, func(_ context.Context, plan *Plan, _ []MealType) error {
		index, err := plan.dayIndex(dayID)
		if err != nil {
			return err
		}
		if place.After != nil && *place.After == dayID {
			return invalidPlan("after", "a day can't go after itself")
		}
		day := plan.Days[index]
		plan.Days = slices.Delete(plan.Days, index, index+1)
		return plan.insertDay(day, place)
	})
}

// RemoveDay removes a day and its meals.
func (p *Plans) RemoveDay(ctx context.Context, planID, dayID int64) (Plan, error) {
	return p.change(ctx, planID, func(_ context.Context, plan *Plan, _ []MealType) error {
		index, err := plan.dayIndex(dayID)
		if err != nil {
			return err
		}
		plan.Days = slices.Delete(plan.Days, index, index+1)
		return nil
	})
}

// AddMeal adds a new meal to a day, after those of its meal type. It returns the
// plan and the ID of the meal. Repeated under the same key, it adds nothing and
// returns the plan as it is now.
func (p *Plans) AddMeal(ctx context.Context, key requestkeys.Key, planID, dayID int64, meal PlanMeal) (Plan, int64, error) {
	content := struct {
		PlanID, DayID int64
		Meal          PlanMeal
	}{planID, dayID, meal}
	return p.addOnce(ctx, key, "add-plan-meal", planID, content, (*Plan).mealIDs, func(ctx context.Context, plan *Plan, mealTypes []MealType) error {
		index, err := plan.dayIndex(dayID)
		if err != nil {
			return err
		}
		added := []PlanMeal{meal}
		if err := p.checkGiven(ctx, added, mealTypes, theMeal); err != nil {
			return err
		}
		plan.Days[index].Meals = append(plan.Days[index].Meals, added...)
		return nil
	})
}

// ChangeMeal changes a meal, or moves it to another meal type or day. On another
// day it goes after the meals of its type.
func (p *Plans) ChangeMeal(ctx context.Context, planID, mealID int64, change MealChange) (Plan, error) {
	return p.change(ctx, planID, func(ctx context.Context, plan *Plan, mealTypes []MealType) error {
		dayIndex, index, err := plan.mealIndex(mealID)
		if err != nil {
			return err
		}
		target := dayIndex
		if change.DayID != nil {
			if target, err = plan.dayIndex(*change.DayID); err != nil {
				return err
			}
		}
		changed := []PlanMeal{change.applied(plan.Days[dayIndex].Meals[index])}
		if err := p.checkGiven(ctx, changed, mealTypes, theMeal); err != nil {
			return err
		}
		if target == dayIndex {
			plan.Days[dayIndex].Meals[index] = changed[0]
			return nil
		}
		plan.Days[dayIndex].Meals = slices.Delete(plan.Days[dayIndex].Meals, index, index+1)
		plan.Days[target].Meals = append(plan.Days[target].Meals, changed[0])
		return nil
	})
}

// RemoveMeal removes a meal from its day.
func (p *Plans) RemoveMeal(ctx context.Context, planID, mealID int64) (Plan, error) {
	return p.change(ctx, planID, func(_ context.Context, plan *Plan, _ []MealType) error {
		day, index, err := plan.mealIndex(mealID)
		if err != nil {
			return err
		}
		plan.Days[day].Meals = slices.Delete(plan.Days[day].Meals, index, index+1)
		return nil
	})
}

// planEdit changes the plan it is given, whose meals are in meal-type order.
type planEdit func(ctx context.Context, plan *Plan, mealTypes []MealType) error

// change applies edit to a plan as it is now, and stores the result as Save
// would, all in one transaction.
func (p *Plans) change(ctx context.Context, id int64, edit planEdit) (Plan, error) {
	var changed Plan
	err := p.transactions.InTransaction(ctx, func(ctx context.Context) error {
		plan, mealTypes, err := p.sorted(ctx, id)
		if err != nil {
			return err
		}
		if err := edit(ctx, &plan, mealTypes); err != nil {
			return err
		}
		changed, err = p.saveInOrder(ctx, plan, mealTypes)
		return err
	})
	if err != nil {
		return Plan{}, err
	}
	return changed, nil
}

// addOnce changes a plan with edit, which adds one day or meal, unless operation
// already added it under key. It returns the plan and the ID of what was added.
// ids lists the days or the meals of a plan, whichever edit adds to.
func (p *Plans) addOnce(ctx context.Context, key requestkeys.Key, operation string, planID int64, content any, ids func(*Plan) []int64, edit planEdit) (Plan, int64, error) {
	type result struct {
		plan  Plan
		added int64
	}
	made, err := requestkeys.Do(ctx, p.keys, key, requestkeys.Change[result]{
		Operation: operation,
		Content:   content,
		Make: func(ctx context.Context) (result, []int64, error) {
			plan, err := p.change(ctx, planID, edit)
			if err != nil {
				return result{}, nil, err
			}
			// The store numbers what's new above everything before it.
			added := slices.Max(ids(&plan))
			return result{plan, added}, []int64{added}, nil
		},
		Read: func(ctx context.Context, made []int64) (result, error) {
			plan, err := p.Get(ctx, planID)
			if errors.Is(err, ErrPlanNotFound) {
				return result{}, requestkeys.ErrResultDeleted
			}
			if err != nil {
				return result{}, err
			}
			if !slices.Contains(ids(&plan), made[0]) {
				return result{}, requestkeys.ErrResultDeleted
			}
			return result{plan, made[0]}, nil
		},
	})
	return made.plan, made.added, err
}

// checkGiven reports what's wrong with the meals of a request, trimming their
// placeholder names. at returns the path of each one in the request.
func (p *Plans) checkGiven(ctx context.Context, meals []PlanMeal, mealTypes []MealType, at func(index int) string) error {
	recipes, err := p.store.RecipesByID(ctx, recipesOf(Plan{Days: []PlanDay{{Meals: meals}}}))
	if err != nil {
		return err
	}
	var report diagnostics.Report[string]
	for index := range meals {
		checkMeal(&meals[index], at(index), mealTypes, recipes, &report)
	}
	if report.HasErrors() {
		return &InvalidPlanError{Problems: report.Errors()}
	}
	return nil
}

// theMeal is the path of a request's only meal.
func theMeal(int) string { return "" }

func (c MealChange) applied(meal PlanMeal) PlanMeal {
	if c.MealTypeID != nil {
		meal.MealTypeID = *c.MealTypeID
	}
	// Given both, the meal has both, which is refused.
	if c.RecipeID != nil {
		meal.RecipeID, meal.PlaceholderName = c.RecipeID, ""
	}
	if c.PlaceholderName != nil {
		meal.RecipeID, meal.PlaceholderName = c.RecipeID, *c.PlaceholderName
	}
	if c.Servings != nil {
		meal.Servings = *c.Servings
	}
	return meal
}

func (p *Plan) insertDay(day PlanDay, place DayPlace) error {
	if place.Place != PlaceAfter && place.After != nil {
		return invalidPlan("after", `only goes with the place "after"`)
	}
	index := len(p.Days)
	switch place.Place {
	case PlaceTop:
		index = 0
	case PlaceAfter:
		if place.After == nil {
			return invalidPlan("after", `the place "after" needs the day to go after`)
		}
		before, err := p.dayIndex(*place.After)
		if err != nil {
			return err
		}
		index = before + 1
	}
	p.Days = slices.Insert(p.Days, index, day)
	return nil
}

func (p *Plan) dayIndex(id int64) (int, error) {
	index := slices.IndexFunc(p.Days, func(day PlanDay) bool { return day.ID == id })
	if index < 0 {
		return 0, &PlanPartNotFoundError{Part: "day", ID: id}
	}
	return index, nil
}

// mealIndex returns the place of a meal's day, and its own on that day.
func (p *Plan) mealIndex(id int64) (day, meal int, err error) {
	for d := range p.Days {
		if m := slices.IndexFunc(p.Days[d].Meals, func(meal PlanMeal) bool { return meal.ID == id }); m >= 0 {
			return d, m, nil
		}
	}
	return 0, 0, &PlanPartNotFoundError{Part: "meal", ID: id}
}

func (p *Plan) dayIDs() []int64 {
	ids := []int64{}
	for _, day := range p.Days {
		ids = append(ids, day.ID)
	}
	return ids
}

func (p *Plan) mealIDs() []int64 {
	ids := []int64{}
	for _, day := range p.Days {
		for _, meal := range day.Meals {
			ids = append(ids, meal.ID)
		}
	}
	return ids
}

func invalidPlan(location, message string) error {
	var report diagnostics.Report[string]
	report.Fail(location, message)
	return &InvalidPlanError{Problems: report.Errors()}
}
