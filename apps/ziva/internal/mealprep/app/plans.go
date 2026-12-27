package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// ErrPlanNotFound means no plan has the id asked for.
var ErrPlanNotFound = errors.New("plan not found")

// ErrStalePlan means the plan changed after the revision being saved was read.
var ErrStalePlan = errors.New("plan changed since it was read")

// Plan is the whole plan document, as it is read and saved. Meals refer to their
// meal type by id here, where the domain's plan holds its name.
type Plan struct {
	ID int64
	// Revision counts the saves, so that a save can tell it started from the
	// latest document.
	Revision int64
	Name     string
	// Current is set through the current plan, never by saving the document.
	Current   bool
	UpdatedAt time.Time
	Days      []PlanDay
	CookOrder []domain.RecipeID
}

// PlanDay is one day of a plan document.
type PlanDay struct {
	// ID names the day for as long as the plan has it, and no other day ever. It
	// is 0 for a day that isn't stored yet.
	ID    int64
	Label string
	Meals []PlanMeal
}

// PlanMeal is one meal of a plan document: a recipe, or a placeholder when
// RecipeID is nil.
type PlanMeal struct {
	// ID names the meal as a day's ID does, also when the meal moves to another
	// day of its plan.
	ID              int64
	MealTypeID      int64
	RecipeID        *domain.RecipeID
	PlaceholderName string
	Servings        float64
}

// PlanSummary is one row of the plan list.
type PlanSummary struct {
	ID           int64
	Name         string
	Current      bool
	DayCount     int
	RecipeCount  int
	WarningCount int
	UpdatedAt    time.Time
}

// PlanView is what a plan yields, along with the plan it was assembled from.
type PlanView struct {
	Plan Plan
	*domain.PlanView
}

// PlanProblem is one reason a plan can't be saved. Its location is a path into
// the submitted document, such as days[2].meals[0].servings.
type PlanProblem = diagnostics.Diagnostic[string]

// InvalidPlanError lists every reason a plan can't be saved.
type InvalidPlanError struct {
	Problems []PlanProblem
}

func (e *InvalidPlanError) Error() string {
	return "the plan is not valid"
}

// PlanStore is the storage port for plans.
type PlanStore interface {
	// ListPlans returns every plan in no particular order, never nil.
	ListPlans(ctx context.Context) ([]Plan, error)
	// GetPlan returns one plan, or ErrPlanNotFound.
	GetPlan(ctx context.Context, id int64) (Plan, error)
	// CreatePlan stores a new plan with no days, at revision 1.
	CreatePlan(ctx context.Context, name string, at time.Time) (Plan, error)
	// AddPlan stores plan's document as a new plan at revision 1 and not current,
	// whatever plan says of these. The plan, its days and its meals get ids of
	// their own.
	AddPlan(ctx context.Context, plan Plan) (Plan, error)
	// SavePlan replaces the document of plan.ID and returns it at its next
	// revision. Only plan.Current is left as it was. Days and meals with an id
	// keep it, and must be the stored plan's; the others are new and get one above
	// every ID used before. It returns ErrStalePlan unless the stored revision is
	// still plan.Revision, and ErrPlanNotFound when the plan is gone.
	SavePlan(ctx context.Context, plan Plan) (Plan, error)
	// DeletePlan removes a plan, or returns ErrPlanNotFound.
	DeletePlan(ctx context.Context, id int64) error
	// CurrentPlan returns the id of the current plan, or nil when there is none.
	CurrentPlan(ctx context.Context) (*int64, error)
	// SetCurrentPlan makes id the only current plan, or leaves none current when
	// id is nil. Neither the revision nor the time of the last change moves. It
	// returns ErrPlanNotFound, changing nothing, when no plan has that id.
	SetCurrentPlan(ctx context.Context, id *int64) error
	// RecipesByID returns the recipes among ids that exist, with what a plan
	// needs of them: everything but their tags. It is never nil.
	RecipesByID(ctx context.Context, ids []domain.RecipeID) ([]domain.Recipe, error)
}

// Plans holds the use cases for plans.
type Plans struct {
	store        PlanStore
	mealTypes    MealTypeStore
	transactions Transactions
	keys         *requestkeys.Keys
	compare      domain.CompareNames
	now          func() time.Time
}

// NewPlans returns the plan use cases over store. A change of one day or meal
// runs in one of transactions, creates are remembered in keys, names sort by
// compare, and changes are stamped with now.
func NewPlans(store PlanStore, mealTypes MealTypeStore, transactions Transactions, keys *requestkeys.Keys, compare domain.CompareNames, now func() time.Time) *Plans {
	return &Plans{store: store, mealTypes: mealTypes, transactions: transactions, keys: keys, compare: compare, now: now}
}

// List returns every plan, most recently changed first. Plans changed at the same
// moment list the newer plan first.
func (p *Plans) List(ctx context.Context) ([]PlanSummary, error) {
	plans, err := p.store.ListPlans(ctx)
	if err != nil {
		return nil, err
	}
	recipes, err := p.store.RecipesByID(ctx, recipesOf(plans...))
	if err != nil {
		return nil, err
	}

	slices.SortFunc(plans, func(a, b Plan) int {
		return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.ID, a.ID))
	})
	summaries := make([]PlanSummary, 0, len(plans))
	for i := range plans {
		summaries = append(summaries, summarize(&plans[i], recipes))
	}
	return summaries, nil
}

// Create stores a new, empty plan under name. Repeated under the same key, it
// returns the plan made the first time.
func (p *Plans) Create(ctx context.Context, key requestkeys.Key, name string) (Plan, error) {
	content := struct{ Name string }{name}
	return p.createOnce(ctx, key, "create-plan", content, func(ctx context.Context) (Plan, error) {
		return p.create(ctx, name)
	})
}

// createOnce runs create, which makes one plan, unless operation already made it
// from the same content under key.
func (p *Plans) createOnce(ctx context.Context, key requestkeys.Key, operation string, content any, create func(context.Context) (Plan, error)) (Plan, error) {
	return requestkeys.Do(ctx, p.keys, key, requestkeys.Change[Plan]{
		Operation: operation,
		Content:   content,
		Make: func(ctx context.Context) (Plan, []int64, error) {
			plan, err := create(ctx)
			return plan, []int64{plan.ID}, err
		},
		Read: func(ctx context.Context, made []int64) (Plan, error) {
			plan, err := p.Get(ctx, made[0])
			if errors.Is(err, ErrPlanNotFound) {
				return Plan{}, requestkeys.ErrResultDeleted
			}
			return plan, err
		},
	})
}

func (p *Plans) create(ctx context.Context, name string) (Plan, error) {
	name = strings.TrimSpace(name)
	var report diagnostics.Report[string]
	checkName(name, &report)
	if report.HasErrors() {
		return Plan{}, &InvalidPlanError{Problems: report.Errors()}
	}
	return p.store.CreatePlan(ctx, name, p.now())
}

// Get returns one plan document. Its meals are sorted here as well as on saving,
// because reordering the meal types changes no plan.
func (p *Plans) Get(ctx context.Context, id int64) (Plan, error) {
	plan, _, err := p.sorted(ctx, id)
	return plan, err
}

// View assembles what a plan yields from its stored document, so a warning's
// location points into the same document Get returns.
func (p *Plans) View(ctx context.Context, id int64) (PlanView, error) {
	plan, mealTypes, err := p.sorted(ctx, id)
	if err != nil {
		return PlanView{}, err
	}
	recipes, err := p.store.RecipesByID(ctx, recipesOf(plan))
	if err != nil {
		return PlanView{}, err
	}
	return PlanView{Plan: plan, PlanView: domain.Assemble(plan.domain(mealTypes), recipes, p.compare)}, nil
}

// sorted reads a plan with its meals in meal-type order, and the meal types.
func (p *Plans) sorted(ctx context.Context, id int64) (Plan, []MealType, error) {
	plan, err := p.store.GetPlan(ctx, id)
	if err != nil {
		return Plan{}, nil, err
	}
	mealTypes, err := p.mealTypes.ListMealTypes(ctx)
	if err != nil {
		return Plan{}, nil, err
	}
	sortMeals(&plan, mealTypes)
	return plan, mealTypes, nil
}

// Save replaces a plan's document with plan, which must carry the revision it was
// read at: ErrStalePlan otherwise, whatever else is wrong with it. Each day's
// meals end up in meal-type order, and the cook order keeps only recipes the plan
// still has. Days and meals with an ID stay the ones they were, and those without
// are new. Current is not saved here.
func (p *Plans) Save(ctx context.Context, plan Plan) (Plan, error) {
	stored, err := p.store.GetPlan(ctx, plan.ID)
	if err != nil {
		return Plan{}, err
	}
	if stored.Revision != plan.Revision {
		return Plan{}, ErrStalePlan
	}

	mealTypes, err := p.mealTypes.ListMealTypes(ctx)
	if err != nil {
		return Plan{}, err
	}
	recipes, err := p.store.RecipesByID(ctx, recipesOf(plan))
	if err != nil {
		return Plan{}, err
	}

	plan.Name = strings.TrimSpace(plan.Name)
	var report diagnostics.Report[string]
	checkName(plan.Name, &report)
	checkIDs(&plan, &stored, &report)
	checkMeals(&plan, mealTypes, recipes, &report)
	if report.HasErrors() {
		return Plan{}, &InvalidPlanError{Problems: report.Errors()}
	}

	return p.saveInOrder(ctx, plan, mealTypes)
}

// saveInOrder stores a checked plan as every save leaves one: meals in meal-type
// order, and only recipes the plan has in its cook order.
func (p *Plans) saveInOrder(ctx context.Context, plan Plan, mealTypes []MealType) (Plan, error) {
	sortMeals(&plan, mealTypes)
	plan.CookOrder = pruneCookOrder(&plan)
	plan.UpdatedAt = p.now()
	return p.store.SavePlan(ctx, plan)
}

// Duplicate stores a copy of a plan's days, meals and cook order as a new plan,
// which is not current. A nil name calls it "<name> (copy)". Repeated under the
// same key, it returns the copy made the first time.
func (p *Plans) Duplicate(ctx context.Context, key requestkeys.Key, id int64, name *string) (Plan, error) {
	content := struct {
		ID   int64
		Name *string
	}{id, name}
	return p.createOnce(ctx, key, "duplicate-plan", content, func(ctx context.Context) (Plan, error) {
		return p.duplicate(ctx, id, name)
	})
}

func (p *Plans) duplicate(ctx context.Context, id int64, name *string) (Plan, error) {
	source, err := p.Get(ctx, id)
	if err != nil {
		return Plan{}, err
	}

	copied := source.Name + " (copy)"
	if name != nil {
		copied = strings.TrimSpace(*name)
	}
	var report diagnostics.Report[string]
	checkName(copied, &report)
	if report.HasErrors() {
		return Plan{}, &InvalidPlanError{Problems: report.Errors()}
	}

	source.Name = copied
	source.UpdatedAt = p.now()
	return p.store.AddPlan(ctx, source)
}

// Delete removes a plan. A current plan leaves no plan current.
func (p *Plans) Delete(ctx context.Context, id int64) error {
	return p.store.DeletePlan(ctx, id)
}

// Current returns the id of the current plan, or nil when there is none.
func (p *Plans) Current(ctx context.Context) (*int64, error) {
	return p.store.CurrentPlan(ctx)
}

// SetCurrent makes id the current plan in place of any other, or leaves no plan
// current when id is nil. This says which plan is being cooked from and changes
// nothing in the plan, so a draft of it can still be saved and the plan keeps its
// place in the list.
func (p *Plans) SetCurrent(ctx context.Context, id *int64) error {
	err := p.store.SetCurrentPlan(ctx, id)
	if errors.Is(err, ErrPlanNotFound) {
		var report diagnostics.Report[string]
		report.Fail("planId", "this plan doesn't exist")
		return &InvalidPlanError{Problems: report.Errors()}
	}
	return err
}

// checkIDs reports each day and meal whose ID isn't one of the stored plan's, or
// names a second one. A meal may have moved to another day.
func checkIDs(plan, stored *Plan, report *diagnostics.Report[string]) {
	days, meals := map[int64]bool{}, map[int64]bool{}
	for _, day := range stored.Days {
		days[day.ID] = true
		for _, meal := range day.Meals {
			meals[meal.ID] = true
		}
	}

	seenDays, seenMeals := map[int64]bool{}, map[int64]bool{}
	check := func(id int64, noun, at string, known, seen map[int64]bool) {
		switch {
		case id == 0:
			return
		case !known[id]:
			report.Fail(at, "this plan has no "+noun+" with this ID; leave the ID out to add a new "+noun)
		case seen[id]:
			report.Fail(at, "another "+noun+" has this ID too; leave the ID out to add a new "+noun)
		}
		seen[id] = true
	}
	for d, day := range plan.Days {
		check(day.ID, "day", fmt.Sprintf("days[%d].id", d), days, seenDays)
		for m, meal := range day.Meals {
			check(meal.ID, "meal", fmt.Sprintf("days[%d].meals[%d].id", d, m), meals, seenMeals)
		}
	}
}

// checkMeals reports what's wrong with every meal, trimming placeholder names as
// it goes.
func checkMeals(plan *Plan, mealTypes []MealType, recipes []domain.Recipe, report *diagnostics.Report[string]) {
	for d, day := range plan.Days {
		for m := range day.Meals {
			checkMeal(&day.Meals[m], fmt.Sprintf("days[%d].meals[%d].", d, m), mealTypes, recipes, report)
		}
	}
}

// checkMeal reports what's wrong with one meal, whose fields are at the path at,
// and trims its placeholder name.
func checkMeal(meal *PlanMeal, at string, mealTypes []MealType, recipes []domain.Recipe, report *diagnostics.Report[string]) {
	meal.PlaceholderName = strings.TrimSpace(meal.PlaceholderName)

	if !slices.ContainsFunc(mealTypes, func(t MealType) bool { return t.ID == meal.MealTypeID }) {
		report.Fail(at+"mealTypeId", "this meal type doesn't exist")
	}
	if meal.Servings <= 0 {
		report.Fail(at+"servings", "servings must be more than 0")
	}
	switch {
	case meal.RecipeID == nil && meal.PlaceholderName == "":
		report.Fail(at+"placeholderName", "a meal needs a recipe or a placeholder name")
	case meal.RecipeID != nil && meal.PlaceholderName != "":
		report.Fail(at+"placeholderName", "a meal can't have both a recipe and a placeholder name")
	case meal.RecipeID != nil && !slices.ContainsFunc(recipes, func(r domain.Recipe) bool { return r.ID == *meal.RecipeID }):
		report.Fail(at+"recipeId", "this recipe doesn't exist")
	}
}

// sortMeals puts each day's meals in the order of the meal-type list. Meals of one
// type keep the order they came in.
func sortMeals(plan *Plan, mealTypes []MealType) {
	position := make(map[int64]int, len(mealTypes))
	for i, mealType := range mealTypes {
		position[mealType.ID] = i
	}
	for _, day := range plan.Days {
		slices.SortStableFunc(day.Meals, func(a, b PlanMeal) int {
			return cmp.Compare(position[a.MealTypeID], position[b.MealTypeID])
		})
	}
}

// pruneCookOrder keeps the first entry of each recipe the plan has.
func pruneCookOrder(plan *Plan) []domain.RecipeID {
	used := recipesOf(*plan)
	pruned := make([]domain.RecipeID, 0, len(plan.CookOrder))
	for _, id := range plan.CookOrder {
		if slices.Contains(used, id) && !slices.Contains(pruned, id) {
			pruned = append(pruned, id)
		}
	}
	return pruned
}

func summarize(plan *Plan, recipes []domain.Recipe) PlanSummary {
	// Only counts are read from the view, so neither meal type names nor the order
	// of names matters.
	view := domain.Assemble(plan.domain(nil), recipes, strings.Compare)
	return PlanSummary{
		ID:           plan.ID,
		Name:         plan.Name,
		Current:      plan.Current,
		DayCount:     len(plan.Days),
		RecipeCount:  len(view.Guide.Recipes),
		WarningCount: len(view.Warnings),
		UpdatedAt:    plan.UpdatedAt,
	}
}

// domain returns the plan as the domain assembles it, with meals named by their
// type from mealTypes.
func (p *Plan) domain(mealTypes []MealType) *domain.Plan {
	names := make(map[int64]string, len(mealTypes))
	for _, mealType := range mealTypes {
		names[mealType.ID] = mealType.Name
	}

	days := make([]domain.Day, 0, len(p.Days))
	for _, day := range p.Days {
		meals := make([]domain.Meal, 0, len(day.Meals))
		for _, meal := range day.Meals {
			meals = append(meals, domain.Meal{
				ID:              meal.ID,
				MealType:        names[meal.MealTypeID],
				RecipeID:        meal.RecipeID,
				PlaceholderName: meal.PlaceholderName,
				Servings:        meal.Servings,
			})
		}
		days = append(days, domain.Day{ID: day.ID, Label: day.Label, Meals: meals})
	}
	return &domain.Plan{Name: p.Name, Days: days, CookOrder: p.CookOrder}
}

// recipesOf returns the ids of the recipes the plans use, each once.
func recipesOf(plans ...Plan) []domain.RecipeID {
	ids := []domain.RecipeID{}
	for _, plan := range plans {
		for _, day := range plan.Days {
			for _, meal := range day.Meals {
				if meal.RecipeID != nil && !slices.Contains(ids, *meal.RecipeID) {
					ids = append(ids, *meal.RecipeID)
				}
			}
		}
	}
	return ids
}

func checkName(name string, report *diagnostics.Report[string]) {
	if name == "" {
		report.Fail("name", "a plan needs a name")
	}
}

// CurrentView assembles the manually chosen plan, or returns nil when none is current.
func (p *Plans) CurrentView(ctx context.Context) (*PlanView, error) {
	id, err := p.Current(ctx)
	if err != nil || id == nil {
		return nil, err
	}
	view, err := p.View(ctx, *id)
	if errors.Is(err, ErrPlanNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &view, nil
}
