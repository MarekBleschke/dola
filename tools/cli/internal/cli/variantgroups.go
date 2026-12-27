package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

var (
	listGroups           = Operation{"list-variant-groups", "GET", "/variant-groups"}
	createGroup          = Operation{"create-variant-group", "POST", "/variant-groups"}
	renameGroup          = Operation{"rename-variant-group", "PATCH", "/variant-groups/{id}"}
	previewGroupDeletion = Operation{"preview-variant-group-deletion", "GET", "/variant-groups/{id}/deletion"}
	deleteGroup          = Operation{"delete-variant-group", "DELETE", "/variant-groups/{id}"}

	addGroupRecipe    = Operation{"add-recipe-to-variant-group", "PUT", "/variant-groups/{id}/recipes/{recipeId}"}
	removeGroupRecipe = Operation{"remove-recipe-from-variant-group", "DELETE", "/variant-groups/{id}/recipes/{recipeId}"}
)

var groupID = Param{Name: "id", Kind: Positive, Help: "The variant group's ID, from variant-groups list"}

// recipesOption is the choice of what becomes of a deleted group's recipes, and
// groupDeletionModes is what the API calls each choice.
const recipesOption = "recipes"

var groupDeletionModes = map[string]string{"keep": "ungroup", "delete": "delete-recipes"}

// groupMembership makes a command that puts a recipe in a group, or takes it out.
func groupMembership(name, summary string, operation Operation) Command {
	return Command{
		Name:     name,
		Summary:  summary,
		Args:     []Param{groupID},
		Options:  []Param{{Name: "recipe", Kind: Positive, Required: true, Help: "The recipe's ID, from recipes list"}},
		Examples: []string{fmt.Sprintf("ziva-cli %s 5 --recipe 12", name)},
		Uses:     []Use{{operation, []string{"id", "recipeId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, operation, map[string]string{"id": call.Text("id"), "recipeId": call.Text("recipe")}, nil)
		},
	}
}

var variantGroupCommands = []Command{
	{
		Name:     "variant-groups list",
		Summary:  "List the variant groups, sorted by name. The rows of recipes list name the group of each recipe.",
		Examples: []string{"ziva-cli variant-groups list"},
		Uses:     []Use{{Operation: listGroups}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, listGroups, nil, nil)
		},
	},
	{
		Name:     "variant-groups create",
		Summary:  "Create an empty variant group and return it with its ID.",
		Options:  []Param{{Name: "name", Required: true, Help: "A name no other variant group has, ignoring case"}},
		Examples: []string{"ziva-cli variant-groups create --name Porridge"},
		Uses:     []Use{{createGroup, []string{"name"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, createGroup, nil, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:     "variant-groups rename",
		Summary:  "Rename a variant group; its recipes keep their names.",
		Args:     []Param{groupID},
		Options:  []Param{{Name: "name", Required: true, Help: "A name no other variant group has, ignoring case"}},
		Examples: []string{`ziva-cli variant-groups rename 5 --name "Oat porridge"`},
		Uses:     []Use{{renameGroup, []string{"id", "name"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.Send(ctx, renameGroup, map[string]string{"id": call.Text("id")}, map[string]string{"name": call.Text("name")})
		},
	},
	{
		Name:    "variant-groups delete",
		Summary: "Delete a variant group, keeping or deleting its recipes. Needs --yes.",
		Args:    []Param{groupID},
		Options: withDeleteOptions(Param{
			Name: recipesOption, Choices: []string{"keep", "delete"},
			Help: "What becomes of the group's recipes; needed when it has any, except with --dry-run",
		}),
		Examples: []string{
			"ziva-cli variant-groups delete 5 --dry-run",
			"ziva-cli variant-groups delete 5 --recipes keep --yes",
		},
		Uses: []Use{
			{previewGroupDeletion, []string{"id"}},
			{listGroups, nil},
			{listRecipes, nil},
			{getRecipe, []string{"id"}},
			{deleteGroup, []string{"id", "mode"}},
		},
		Run: runDelete(readGroupDeletion, func(ctx context.Context, call *Call) error {
			params := map[string]string{"id": call.Text("id")}
			if call.Has(recipesOption) {
				params["mode"] = groupDeletionModes[call.Text(recipesOption)]
			}
			_, err := call.Send(ctx, deleteGroup, params, nil)
			return err
		}),
	},
	groupMembership("variant-groups add-recipe", "Put a recipe in a variant group, moving it from any other, and return the recipe.", addGroupRecipe),
	groupMembership("variant-groups remove-recipe", "Make a recipe of the group stand alone again, and return the recipe.", removeGroupRecipe),
}

// readGroupDeletion reads what deleting the group affects: its recipes, the
// plans that use them, and the meals that would become placeholders.
func readGroupDeletion(ctx context.Context, call *Call) (Deletion, error) {
	id := call.Number("id")
	data, err := call.Send(ctx, previewGroupDeletion, map[string]string{"id": call.Text("id")}, nil)
	if err != nil {
		return Deletion{}, err
	}
	var preview struct{ RecipeCount, PlaceholderMealCount int }
	if err := json.Unmarshal(data, &preview); err != nil {
		return Deletion{}, fmt.Errorf("reading what the deletion touches: %w", err)
	}
	if preview.RecipeCount > 0 && !call.Has(recipesOption) && !call.Has(dryRunOption) {
		return Deletion{}, wrongUsage(call.command,
			fmt.Sprintf("--%s is required: the group has %d recipes; nothing was changed", recipesOption, preview.RecipeCount),
			fmt.Sprintf("See them with `ziva-cli variant-groups delete %d --dry-run`, ask the owner, then add --%s keep or --%s delete.", id, recipesOption, recipesOption))
	}
	name, err := groupName(ctx, call, id)
	if err != nil {
		return Deletion{}, err
	}
	recipes, plans := []groupRecipe{}, []recipeUse{}
	if preview.RecipeCount > 0 {
		if recipes, plans, err = groupRecipes(ctx, call, id); err != nil {
			return Deletion{}, err
		}
	}
	var choice any
	if call.Has(recipesOption) {
		choice = call.Text(recipesOption)
	}
	// Meals of recipes that are kept don't change.
	if choice == "keep" {
		preview.PlaceholderMealCount = 0
	}
	return Deletion{
		Record: map[string]any{"type": "variant-group", "id": id, "name": name},
		Effects: map[string]any{
			"recipes": recipes, "plans": plans,
			"recipeChoice": choice, "placeholderMeals": preview.PlaceholderMealCount,
		},
	}, nil
}

func groupName(ctx context.Context, call *Call, id int64) (string, error) {
	data, err := call.Send(ctx, listGroups, nil, nil)
	if err != nil {
		return "", err
	}
	var groups []struct {
		ID   int64
		Name string
	}
	if err := json.Unmarshal(data, &groups); err != nil {
		return "", fmt.Errorf("reading the variant groups: %w", err)
	}
	for _, group := range groups {
		if group.ID == id {
			return group.Name, nil
		}
	}
	return "", notFound("variant group", id)
}

// groupRecipe names a recipe of a group.
type groupRecipe struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// groupRecipes reads the group's recipes, and the plans with meals of any of
// them, each plan with the number of those meals.
func groupRecipes(ctx context.Context, call *Call, id int64) ([]groupRecipe, []recipeUse, error) {
	data, err := call.Send(ctx, listRecipes, nil, nil)
	if err != nil {
		return nil, nil, err
	}
	var rows []struct {
		groupRecipe
		VariantGroup *struct{ ID int64 }
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, nil, fmt.Errorf("reading the group's recipes: %w", err)
	}
	recipes, plans := []groupRecipe{}, []recipeUse{}
	for _, row := range rows {
		if row.VariantGroup == nil || row.VariantGroup.ID != id {
			continue
		}
		recipes = append(recipes, row.groupRecipe)
		data, err := call.Send(ctx, getRecipe, map[string]string{"id": fmt.Sprint(row.ID)}, nil)
		if err != nil {
			return nil, nil, err
		}
		var recipe struct{ UsedBy []recipeUse }
		if err := json.Unmarshal(data, &recipe); err != nil {
			return nil, nil, fmt.Errorf("reading the plans of recipe %d: %w", row.ID, err)
		}
		for _, use := range recipe.UsedBy {
			at := slices.IndexFunc(plans, func(plan recipeUse) bool { return plan.PlanID == use.PlanID })
			if at < 0 {
				plans = append(plans, use)
			} else {
				plans[at].MealCount += use.MealCount
			}
		}
	}
	return recipes, plans, nil
}
