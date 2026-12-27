package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/MarekBleschke/dola/apps/ziva/internal/mealprep/domain"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/diagnostics"
	"github.com/MarekBleschke/dola/apps/ziva/internal/platform/requestkeys"
)

// defaultServings is the serving count of a recipe saved without one.
const defaultServings = 1

// ErrRecipeNotFound says the recipe doesn't exist.
var ErrRecipeNotFound = errors.New("recipe not found")

// ErrStaleRecipe says the recipe was saved since the revision a save started from.
var ErrStaleRecipe = errors.New("recipe changed since this revision")

// InvalidRecipeError rejects a recipe, listing every problem in it. Locations
// are paths into the submitted document, such as ingredients[2].amount.
type InvalidRecipeError struct {
	Problems []diagnostics.Diagnostic[string]
}

func (e *InvalidRecipeError) Error() string {
	return fmt.Sprintf("invalid recipe: %d problems", len(e.Problems))
}

// RecipeDraft is a recipe as submitted for saving. Nothing about it has been
// checked yet.
type RecipeDraft struct {
	Name string
	// Servings is nil when none was given.
	Servings *float64
	Tags     []string
	// MacroOverride is nil when the recipe has none.
	MacroOverride *domain.Macros
	Ingredients   []IngredientDraft
	Description   string
	// VariantGroup is the variant group the recipe belongs to, nil for none.
	// Saving a recipe in another group moves it there.
	VariantGroup *domain.VariantGroupID
}

// IngredientDraft is an ingredient as submitted. Its Food, if any, is named by
// a reference that saving resolves.
type IngredientDraft struct {
	Amount float64
	Unit   string
	Name   string
	Food   FoodReference
	// Uncounted keeps the ingredient unlinked (Don't count), where otherwise
	// saving might link it by name. It names no Food.
	Uncounted bool
}

// recipe returns the tidied recipe the draft describes, under id, its
// ingredients not yet linked to any Food.
func (d RecipeDraft) recipe(id domain.RecipeID) domain.Recipe {
	servings := float64(defaultServings)
	if d.Servings != nil {
		servings = *d.Servings
	}
	ingredients := make([]domain.Ingredient, 0, len(d.Ingredients))
	for _, i := range d.Ingredients {
		ingredients = append(ingredients, domain.Ingredient{Amount: i.Amount, Unit: i.Unit, Name: i.Name})
	}
	var group *domain.VariantGroup
	if d.VariantGroup != nil {
		group = &domain.VariantGroup{ID: *d.VariantGroup}
	}
	return domain.Recipe{
		ID:            id,
		Name:          d.Name,
		Servings:      servings,
		Tags:          d.Tags,
		MacroOverride: d.MacroOverride,
		Ingredients:   ingredients,
		Description:   d.Description,
		VariantGroup:  group,
	}.Tidied()
}

// RecipeDocument is a whole recipe as it's stored.
type RecipeDocument struct {
	domain.Recipe
	// Revision counts the saves of this recipe.
	Revision int64
	// UsedBy lists the plans with meals that use this recipe, never nil.
	UsedBy []RecipeUse
}

// RecipeUse is one plan's use of a recipe.
type RecipeUse struct {
	PlanID    int64
	PlanName  string
	MealCount int
}

// RecipeSummary is what the library shows of one recipe.
type RecipeSummary struct {
	ID       domain.RecipeID
	Name     string
	Servings float64
	// Tags is never nil.
	Tags []string
	// MacroOverride is nil when the recipe has none.
	MacroOverride *domain.Macros
	// Ingredients are the recipe's ingredients with their linked foods, for
	// its computed macros.
	Ingredients     []domain.Ingredient
	IngredientCount int
	UsedByPlanCount int
	// VariantGroup is the variant group the recipe belongs to, nil for none.
	VariantGroup *domain.VariantGroup
}

// Macros returns the recipe's macros per serving, or false when they are
// unknown, as domain.Recipe.Macros does.
func (s RecipeSummary) Macros() (domain.Macros, bool) {
	return domain.Recipe{Servings: s.Servings, MacroOverride: s.MacroOverride, Ingredients: s.Ingredients}.Macros()
}

// RecipeStore is the storage port for recipes.
type RecipeStore interface {
	// DeleteRecipe atomically turns its meals into placeholders keeping its name,
	// advances affected plan revisions, prunes cook order and removes the recipe.
	// An unknown id returns ErrRecipeNotFound.
	DeleteRecipe(ctx context.Context, id domain.RecipeID) error
	// ListRecipes returns every recipe's summary in no particular order, never nil.
	ListRecipes(ctx context.Context) ([]RecipeSummary, error)
	// CreateRecipe stores a new recipe under a new id. It returns
	// ErrVariantGroupNotFound if the recipe's variant group doesn't exist.
	CreateRecipe(ctx context.Context, recipe domain.Recipe) (RecipeDocument, error)
	// Recipe returns one recipe, or ErrRecipeNotFound.
	Recipe(ctx context.Context, id domain.RecipeID) (RecipeDocument, error)
	// UpdateRecipe replaces the recipe with recipe's id if it's still at
	// revision, comparing and replacing in one step. It returns ErrStaleRecipe if
	// it isn't, or ErrRecipeNotFound, or ErrVariantGroupNotFound if the recipe's
	// variant group doesn't exist.
	UpdateRecipe(ctx context.Context, recipe domain.Recipe, revision int64) (RecipeDocument, error)
}

// Recipes holds the use cases for the recipe library.
type Recipes struct {
	store        RecipeStore
	foods        FoodResolver
	links        IngredientLinkMemory
	transactions Transactions
	keys         *requestkeys.Keys
	compare      domain.CompareNames
}

// IngredientLinkMemory keeps the remembered ingredient-name links.
type IngredientLinkMemory interface {
	// RememberedLinks returns, for each remembered name key, the food it was
	// linked to most recently among the foods that still exist.
	RememberedLinks(ctx context.Context) (domain.RememberedLinks, error)
	// RememberLinks records links as the most recent, later ones more recent
	// than earlier ones.
	RememberLinks(ctx context.Context, links []domain.IngredientLink) error
}

// NewRecipes returns the recipe use cases over store. Ingredients link to the
// Foods their references resolve to through foods, or by name through links
// when they arrive unlinked. Each save runs in one of transactions, creates are
// remembered in keys, and names sort by compare.
func NewRecipes(store RecipeStore, foods FoodResolver, links IngredientLinkMemory, transactions Transactions, keys *requestkeys.Keys, compare domain.CompareNames) *Recipes {
	return &Recipes{store: store, foods: foods, links: links, transactions: transactions, keys: keys, compare: compare}
}

// List returns the whole library sorted by name. Recipes whose names compare
// equal stay in id order.
func (r *Recipes) List(ctx context.Context) ([]RecipeSummary, error) {
	summaries, err := r.store.ListRecipes(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(summaries, func(a, b RecipeSummary) int {
		return cmp.Or(r.compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return summaries, nil
}

// RecipeHit is a recipe that a search found.
type RecipeHit struct {
	RecipeSummary
	// OwnName says the recipe's own name matched, not only its variant
	// group's. A blank query matches no recipe by its name.
	OwnName bool
}

// Search returns the library's recipes whose own names or variant groups'
// names match query as food names do (every word of query starts a word of
// the name, ignoring case and diacritics), sorted by name like List. An empty
// query finds every recipe.
func (r *Recipes) Search(ctx context.Context, query string) ([]RecipeHit, error) {
	summaries, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	blank := len(domain.SearchWords(query)) == 0
	hits := []RecipeHit{}
	for _, summary := range summaries {
		ownName := domain.NameMatches(summary.Name, query)
		if ownName || summary.VariantGroup != nil && domain.NameMatches(summary.VariantGroup.Name, query) {
			hits = append(hits, RecipeHit{RecipeSummary: summary, OwnName: ownName && !blank})
		}
	}
	return hits, nil
}

// Create checks draft and stores it as a new recipe, with the Foods its
// ingredients' references name, in one transaction. Repeated under the same key,
// it returns the recipe made the first time.
func (r *Recipes) Create(ctx context.Context, key requestkeys.Key, draft RecipeDraft) (RecipeDocument, error) {
	return r.createOnce(ctx, key, "create-recipe", draft, func(ctx context.Context) (RecipeDocument, error) {
		return r.create(ctx, draft)
	})
}

// createOnce runs create, which makes one recipe, unless operation already made
// it from the same content under key.
func (r *Recipes) createOnce(ctx context.Context, key requestkeys.Key, operation string, content any, create func(context.Context) (RecipeDocument, error)) (RecipeDocument, error) {
	return requestkeys.Do(ctx, r.keys, key, requestkeys.Change[RecipeDocument]{
		Operation: operation,
		Content:   content,
		Make: func(ctx context.Context) (RecipeDocument, []int64, error) {
			document, err := create(ctx)
			return document, []int64{int64(document.ID)}, err
		},
		Read: func(ctx context.Context, made []int64) (RecipeDocument, error) {
			document, err := r.store.Recipe(ctx, domain.RecipeID(made[0]))
			if errors.Is(err, ErrRecipeNotFound) {
				return RecipeDocument{}, requestkeys.ErrResultDeleted
			}
			return document, err
		},
	})
}

func (r *Recipes) create(ctx context.Context, draft RecipeDraft) (RecipeDocument, error) {
	var saved RecipeDocument
	err := r.transactions.InTransaction(ctx, func(ctx context.Context) error {
		recipe, err := r.withFoodsAndRememberedLinks(ctx, draft, 0, nil)
		if err != nil {
			return err
		}
		if saved, err = r.store.CreateRecipe(ctx, recipe); err != nil {
			return groupGone(err)
		}
		return r.links.RememberLinks(ctx, recipe.NewLinks(nil))
	})
	if err != nil {
		return RecipeDocument{}, err
	}
	return saved, nil
}

// Get returns one recipe.
func (r *Recipes) Get(ctx context.Context, id domain.RecipeID) (RecipeDocument, error) {
	return r.store.Recipe(ctx, id)
}

// Update checks draft and replaces the whole recipe with it, as long as the
// recipe is still at revision, the one the draft was edited from. Like Create,
// it saves in one transaction.
func (r *Recipes) Update(ctx context.Context, id domain.RecipeID, revision int64, draft RecipeDraft) (RecipeDocument, error) {
	var saved RecipeDocument
	err := r.transactions.InTransaction(ctx, func(ctx context.Context) error {
		// Staleness comes first, as there's no use fixing a draft of an old
		// version. The store compares again, for a save landing right after
		// this read.
		current, err := r.store.Recipe(ctx, id)
		if err != nil {
			return err
		}
		if current.Revision != revision {
			return ErrStaleRecipe
		}
		recipe, err := r.withFoodsAndRememberedLinks(ctx, draft, id, current.Ingredients)
		if err != nil {
			return err
		}
		if saved, err = r.store.UpdateRecipe(ctx, recipe, revision); err != nil {
			return groupGone(err)
		}
		return r.links.RememberLinks(ctx, recipe.NewLinks(current.Ingredients))
	})
	if err != nil {
		return RecipeDocument{}, err
	}
	return saved, nil
}

// SetVariantGroup puts the recipe in the variant group, moving it from any
// other, or with a nil group makes it stand alone, saving nothing else about
// the recipe. It returns ErrRecipeNotFound or ErrVariantGroupNotFound.
func (r *Recipes) SetVariantGroup(ctx context.Context, id domain.RecipeID, group *domain.VariantGroupID) (RecipeDocument, error) {
	var saved RecipeDocument
	err := r.transactions.InTransaction(ctx, func(ctx context.Context) error {
		current, err := r.store.Recipe(ctx, id)
		if err != nil {
			return err
		}
		recipe := current.Recipe
		recipe.VariantGroup = nil
		if group != nil {
			recipe.VariantGroup = &domain.VariantGroup{ID: *group}
		}
		saved, err = r.store.UpdateRecipe(ctx, recipe, current.Revision)
		return err
	})
	if err != nil {
		return RecipeDocument{}, err
	}
	return saved, nil
}

// withFoodsAndRememberedLinks returns the checked recipe that draft describes
// under id, resolving each ingredient's food reference to the whole Food and
// applying remembered links: new unlinked ingredients, unless not counted,
// link by name, previous being the ingredients of the version it replaces.
// It reports every problem that stops the recipe being saved, a Food
// that's gone or a Catalog product that can't be copied among them.
func (r *Recipes) withFoodsAndRememberedLinks(ctx context.Context, draft RecipeDraft, id domain.RecipeID, previous []domain.Ingredient) (domain.Recipe, error) {
	recipe := draft.recipe(id)
	report := recipe.Validate()
	for i, ingredient := range draft.Ingredients {
		if ingredient.Uncounted && !ingredient.Food.IsZero() {
			report.Fail(fmt.Sprintf("ingredients[%d].foodId", i), ambiguousFood)
			continue
		}
		if !ingredient.Food.IsZero() {
			if err := r.resolve(ctx, report, i, ingredient.Food, &recipe.Ingredients[i]); err != nil {
				return domain.Recipe{}, err
			}
		}
	}
	if report.HasErrors() {
		return domain.Recipe{}, &InvalidRecipeError{Problems: report.Errors()}
	}
	remembered, err := r.links.RememberedLinks(ctx)
	if err != nil {
		return domain.Recipe{}, err
	}
	recipe = recipe.AutoLinked(previous, remembered)
	// Linked by name, an ingredient holds only its Food's id so far.
	for i, ingredient := range draft.Ingredients {
		if ingredient.Uncounted {
			recipe.Ingredients[i].Food = nil
			continue
		}
		if linked := recipe.Ingredients[i].Food; ingredient.Food.IsZero() && linked != nil {
			if err := r.resolve(ctx, report, i, FoodReference{ID: linked.ID}, &recipe.Ingredients[i]); err != nil {
				return domain.Recipe{}, err
			}
		}
	}
	if report.HasErrors() {
		return domain.Recipe{}, &InvalidRecipeError{Problems: report.Errors()}
	}
	return recipe, nil
}

// resolve links the ingredient at index i to the Food ref resolves to, or
// reports why it can't.
func (r *Recipes) resolve(ctx context.Context, report *diagnostics.Report[string], i int, ref FoodReference, ingredient *domain.Ingredient) error {
	if ref.Ambiguous() {
		report.Fail(fmt.Sprintf("ingredients[%d].foodId", i), ambiguousFood)
		return nil
	}
	food, err := r.foods.Resolve(ctx, ref)
	var invalid *InvalidFoodError
	switch {
	case errors.As(err, &invalid):
		for _, problem := range invalid.Problems {
			report.Fail(fmt.Sprintf("ingredients[%d].newFood.%s", i, problem.Location), problem.Message)
		}
	case errors.Is(err, ErrFoodNotFound):
		report.Fail(fmt.Sprintf("ingredients[%d].foodId", i), "That food no longer exists. Search for another, or choose Don't count.")
	case errors.Is(err, ErrCatalogProductNotFound):
		report.Fail(fmt.Sprintf("ingredients[%d].catalogKey", i), "The Catalog no longer has this product. Search for it again.")
	case errors.Is(err, ErrCatalogProductIncomplete):
		report.Fail(fmt.Sprintf("ingredients[%d].catalogKey", i), "The Catalog lacks some of this product's macros, so it can't be counted.")
	case err != nil:
		return err
	default:
		ingredient.Food = &food
	}
	return nil
}

// groupGone reports a variant group that's gone as a problem with the recipe,
// where the recipe names it, and passes any other error on.
func groupGone(err error) error {
	if errors.Is(err, ErrVariantGroupNotFound) {
		return &InvalidRecipeError{Problems: []diagnostics.Diagnostic[string]{{
			Location: "variantGroupId",
			Message:  "That variant group no longer exists. Choose another, or none.",
		}}}
	}
	return err
}

// ambiguousFood says an ingredient names more than one Food, or names one and
// is not counted. Like intake's, it is reported at the ingredient's foodId.
const ambiguousFood = "Choose one food: a food, a Catalog product or a new food, or Don't count."

// Delete removes a recipe while preserving its meals as placeholders.
func (r *Recipes) Delete(ctx context.Context, id domain.RecipeID) error {
	return r.store.DeleteRecipe(ctx, id)
}
