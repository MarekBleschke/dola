package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// The commands that change what an intake day holds. Each takes the date it
// changes as its argument and returns that day.
//
// Adding and copying take a request key. The other changes don't need one: done
// twice, they leave the day as once.
var (
	addCalorieEntry = Operation{"add-intake-entry", "POST", "/intake-days/{date}/entries"}
	addFoodEntry    = Operation{"add-intake-food-entry", "POST", "/intake-days/{date}/food-entries"}
	addRecipeEntry  = Operation{"add-intake-recipe-entry", "POST", "/intake-days/{date}/recipe-entries"}
	listRecent      = Operation{"get-intake-recent", "GET", "/intake-recent"}
	addRecentEntry  = Operation{"add-intake-recent-entry", "POST", "/intake-days/{date}/recent-entries"}

	copyIntakeDay  = Operation{"copy-intake-day", "POST", "/intake-days/{date}/day-copies"}
	copyIntakeMeal = Operation{"copy-intake-meal", "POST", "/intake-days/{date}/meal-copies"}
	copyPlan       = Operation{"copy-plan-into-intake", "POST", "/intake-days/{date}/plan-copies"}
	copyPlanDay    = Operation{"copy-plan-day-into-intake", "POST", "/intake-days/{date}/plan-day-copies"}

	saveCalorieEntry     = Operation{"save-intake-entry", "PUT", "/intake-days/{date}/entries/{id}"}
	changeFoodAmount     = Operation{"change-intake-food-amount", "PUT", "/intake-days/{date}/food-entries/{id}"}
	changeRecipeServings = Operation{"change-intake-recipe-servings", "PUT", "/intake-days/{date}/recipe-entries/{id}"}
	typeRecipeByHand     = Operation{"type-intake-recipe-entry-by-hand", "POST", "/intake-days/{date}/recipe-entries/{id}/calorie-entry"}
	moveIntakeEntry      = Operation{"move-intake-entry", "PUT", "/intake-days/{date}/entries/{id}/meal-type"}
	removeIntakeEntry    = Operation{"remove-intake-entry", "DELETE", "/intake-days/{date}/entries/{id}"}
	clearIntakeDay       = Operation{"clear-intake-day", "DELETE", "/intake-days/{date}/entries"}
)

const newFoodInput = `Fields:
  name     text
  basis    g or ml: what macros and the portion are measured in
  macros   per 100 g or 100 ml: calories, protein, carbs and fat, all four
  portion  optional; a named measure: name, and amount in g or ml, as basis says`

var (
	toMealType  = Param{Name: "meal-type", Kind: Positive, Required: true, Help: "The meal type's ID, from meal-types list"}
	dayEntry    = Param{Name: "entry", Kind: Positive, Required: true, Help: "The entry's ID, from intake get"}
	amountEaten = Param{Name: "amount", Kind: Decimal, Required: true, Help: "How much was eaten, above 0, in the unit"}
	servings    = Param{Name: "servings", Kind: Decimal, Required: true, Help: "Servings eaten, above 0; fractions allowed"}
	unitHelp    = "g or ml, as the food is measured, or the name of one of its portions"
	// calorieMacros go with a calorie entry's calories.
	calorieMacros = []Param{
		{Name: "protein", Kind: Decimal, Help: "g; counts as 0 when it was never given"},
		{Name: "carbs", Kind: Decimal, Help: "g; as protein"},
		{Name: "fat", Kind: Decimal, Help: "g; as protein"},
	}
)

// calorieFields are what is typed for a calorie entry, as options and as the
// API's fields.
var calorieFields = []string{"name", "calories", "protein", "carbs", "fat"}

var intakeEntryCommands = []Command{
	{
		Name:    "intake add-food",
		Summary: "Add an amount of a food or a Catalog product, and return the day.",
		Args:    []Param{dateArg},
		Options: []Param{
			toMealType,
			{Name: "food", Kind: Positive, Help: "The food's ID, from foods search; give this or --catalog-key"},
			{Name: "catalog-key", Help: "The key of a Catalog product, from foods search. It becomes one of the owner's foods, once"},
			amountEaten,
			{Name: "unit", Required: true, Help: unitHelp},
			requestKeyOption,
		},
		Examples: []string{
			"ziva-cli intake add-food 2026-03-14 --meal-type 1 --food 42 --amount 60 --unit g",
			"ziva-cli intake add-food 2026-03-14 --meal-type 1 --catalog-key off:5900000000004 --amount 2 --unit slice",
		},
		Uses: []Use{{addFoodEntry, []string{"date", requestKeyField, "mealTypeId", "foodId", "catalogKey", "amount", "unit"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := map[string]any{"mealTypeId": call.Number("meal-type"), "amount": call.Decimal("amount"), "unit": call.Text("unit")}
			if call.Has("food") == call.Has("catalog-key") {
				return nil, wrongUsage(call.command, "give one of --food and --catalog-key", "Find the food with `ziva-cli foods search`. For one that isn't there, use `ziva-cli intake add-new-food`.")
			}
			if call.Has("food") {
				body["foodId"] = call.Number("food")
			} else {
				body["catalogKey"] = call.Text("catalog-key")
			}
			return changeDay(ctx, call, addFoodEntry, body)
		},
	},
	{
		Name:    "intake add-new-food",
		Summary: "Create a food and add an amount of it, both or neither, and return the day.",
		Args:    []Param{dateArg},
		Options: []Param{toMealType, amountEaten, {Name: "unit", Required: true, Help: "g or ml, as basis says, or the portion's name"}, requestKeyOption},
		Input:   newFoodInput,
		Examples: []string{
			`printf '%s' '{"name":"Oat bar","basis":"g","macros":{"calories":420,"protein":8,"carbs":60,"fat":15},"portion":{"name":"bar","amount":40}}' | ziva-cli intake add-new-food 2026-03-14 --meal-type 4 --amount 1 --unit bar`,
			"ziva-cli intake add-new-food 2026-03-14 --meal-type 4 --amount 30 --unit g < food.json",
		},
		Uses: []Use{{addFoodEntry, []string{
			"date", requestKeyField, "mealTypeId", "amount", "unit", "newFood.name", "newFood.basis",
			"newFood.macros.calories", "newFood.macros.protein", "newFood.macros.carbs", "newFood.macros.fat",
			"newFood.portion.name", "newFood.portion.amount",
		}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			food, err := call.ReadObject()
			if err != nil {
				return nil, err
			}
			return changeDay(ctx, call, addFoodEntry, map[string]any{
				"mealTypeId": call.Number("meal-type"), "newFood": food, "amount": call.Decimal("amount"), "unit": call.Text("unit"),
			})
		},
	},
	{
		Name:    "intake add-recipe",
		Summary: "Add servings of a recipe, with its macros as they are now, and return the day.",
		Args:    []Param{dateArg},
		Options: []Param{
			toMealType, {Name: "recipe", Kind: Positive, Required: true, Help: "The recipe's ID, from recipes list"}, servings, requestKeyOption,
		},
		Examples: []string{"ziva-cli intake add-recipe 2026-03-14 --meal-type 3 --recipe 42 --servings 1.5"},
		Uses:     []Use{{addRecipeEntry, []string{"date", requestKeyField, "mealTypeId", "recipeId", "servings"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changeDay(ctx, call, addRecipeEntry, map[string]any{
				"mealTypeId": call.Number("meal-type"), "recipeId": call.Number("recipe"), "servings": call.Decimal("servings"),
			})
		},
	},
	{
		Name:    "intake add-calories",
		Summary: "Add something by its name and calories, with no food or recipe behind it, and return the day.",
		Args:    []Param{dateArg},
		Options: append(append([]Param{
			toMealType,
			{Name: "name", Required: true, Help: "What was eaten"},
			{Name: "calories", Kind: Decimal, Required: true, Help: "kcal"},
		}, calorieMacros...), requestKeyOption),
		Examples: []string{`ziva-cli intake add-calories 2026-03-14 --meal-type 2 --name "Sandwich" --calories 450 --protein 20`},
		Uses:     []Use{{addCalorieEntry, append([]string{"date", requestKeyField, "mealTypeId"}, calorieFields...)}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			body := givenCalorieFields(call)
			body["mealTypeId"] = call.Number("meal-type")
			return changeDay(ctx, call, addCalorieEntry, body)
		},
	},
	{
		Name:     "intake list-recent",
		Summary:  "List what was last added in a meal type, each food, recipe or name once, newest first, at most 20.",
		Options:  []Param{toMealType},
		Examples: []string{"ziva-cli intake list-recent --meal-type 1"},
		Uses:     []Use{{listRecent, []string{"mealTypeId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return call.ReadList(ctx, listRecent, map[string]string{"mealTypeId": call.Text("meal-type")}, nil, "entries")
		},
	},
	{
		Name:    "intake add-recent",
		Summary: "Add an earlier entry again in the same amount, from its food or recipe as it is now, and return the day.",
		Args:    []Param{dateArg},
		Options: []Param{
			toMealType, {Name: "entry", Kind: Positive, Required: true, Help: "The earlier entry's ID, from intake list-recent"}, requestKeyOption,
		},
		Examples: []string{"ziva-cli intake add-recent 2026-03-14 --meal-type 1 --entry 310"},
		Uses:     []Use{{addRecentEntry, []string{"date", requestKeyField, "mealTypeId", "entryId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			day, err := changeDay(ctx, call, addRecentEntry, map[string]any{"mealTypeId": call.Number("meal-type"), "entryId": call.Number("entry")})
			if isStatus(err, http.StatusNotFound) {
				return nil, &Error{
					Code: codeNotFound, Status: http.StatusNotFound, Details: map[string]any{"entryId": call.Number("entry")},
					Message: fmt.Sprintf("there is no intake entry %d; nothing was added", call.Number("entry")),
					Fix:     "Take the ID from `ziva-cli intake list-recent`.",
				}
			}
			return day, err
		},
	},
	{
		Name:     "intake copy-day",
		Summary:  "Copy all entries of another date onto this one, after what is there, and return this day.",
		Args:     []Param{dateArg},
		Options:  []Param{{Name: "from", Kind: Date, Required: true, Help: "The date to copy"}, requestKeyOption},
		Examples: []string{"ziva-cli intake copy-day 2026-03-14 --from 2026-03-13"},
		Uses:     []Use{{copyIntakeDay, []string{"date", requestKeyField, "fromDate"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changeDay(ctx, call, copyIntakeDay, map[string]any{"fromDate": call.Text("from")})
		},
	},
	{
		Name:    "intake copy-meal",
		Summary: "Copy one meal type's entries from a date onto this one, after what is there, and return this day.",
		Args:    []Param{dateArg},
		Options: []Param{
			toMealType,
			{Name: "from", Kind: Date, Required: true, Help: "The date to copy from; it may be the same date when the meal types differ"},
			{Name: "from-meal-type", Kind: Positive, Required: true, Help: "The ID of the meal type to copy"},
			requestKeyOption,
		},
		Examples: []string{"ziva-cli intake copy-meal 2026-03-14 --meal-type 2 --from 2026-03-13 --from-meal-type 3"},
		Uses:     []Use{{copyIntakeMeal, []string{"date", requestKeyField, "mealTypeId", "fromDate", "fromMealTypeId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changeDay(ctx, call, copyIntakeMeal, map[string]any{
				"mealTypeId": call.Number("meal-type"), "fromDate": call.Text("from"), "fromMealTypeId": call.Number("from-meal-type"),
			})
		},
	},
	{
		Name:    "intake copy-plan",
		Summary: "Copy a whole plan, its first day onto this date and each next day onto the next date, and return the first date's day.",
		Args:    []Param{dateArg},
		Options: []Param{{Name: "plan", Kind: PlanID, Required: true, Help: "The plan's ID from plans list, or current"}, requestKeyOption},
		Examples: []string{
			"ziva-cli intake copy-plan 2026-03-09 --plan 3",
			"ziva-cli intake copy-plan 2026-03-09 --plan current",
		},
		Uses: []Use{currentPlanUse, {copyPlan, []string{"date", requestKeyField, "planId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			planID, err := call.Plan(ctx, "plan")
			if err != nil {
				return nil, err
			}
			return changeDay(ctx, call, copyPlan, map[string]any{"planId": planID})
		},
	},
	{
		Name:    "intake copy-plan-day",
		Summary: "Copy the meals of one plan day onto a date, after what is there, and return the intake day.",
		Args:    []Param{dateArg},
		Options: []Param{
			{Name: "plan", Kind: PlanID, Required: true, Help: "The plan's ID from plans list, or current"},
			{Name: "day", Kind: Positive, Required: true, Help: "The ID of the plan day, from plans get"},
			requestKeyOption,
		},
		Examples: []string{"ziva-cli intake copy-plan-day 2026-03-14 --plan current --day 17"},
		Uses:     []Use{currentPlanUse, {copyPlanDay, []string{"date", requestKeyField, "planId", "dayId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			planID, err := call.Plan(ctx, "plan")
			if err != nil {
				return nil, err
			}
			return changeDay(ctx, call, copyPlanDay, map[string]any{"planId": planID, "dayId": call.Number("day")})
		},
	},
	{
		Name:     "intake set-amount",
		Summary:  "Change the amount of a food entry, counted from its own copy of the food, and return the day.",
		Args:     []Param{dateArg},
		Options:  []Param{dayEntry, amountEaten, {Name: "unit", Help: "Default: the entry's unit. " + unitHelp}},
		Examples: []string{"ziva-cli intake set-amount 2026-03-14 --entry 311 --amount 80"},
		Uses:     []Use{{getIntakeDay, []string{"date"}}, {changeFoodAmount, []string{"date", "id", "amount", "unit"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			entry, err := readEntry(ctx, call)
			if err != nil {
				return nil, err
			}
			if entry.Food == nil {
				return nil, entry.unfit(call)
			}
			unit := entry.Food.Unit
			if call.Has("unit") {
				unit = call.Text("unit")
			}
			return changeEntry(ctx, call, changeFoodAmount, map[string]any{"amount": call.Decimal("amount"), "unit": unit})
		},
	},
	{
		Name:     "intake set-servings",
		Summary:  "Change the servings of a recipe entry, counted from its own copy of the macros, and return the day.",
		Args:     []Param{dateArg},
		Options:  []Param{dayEntry, servings},
		Examples: []string{"ziva-cli intake set-servings 2026-03-14 --entry 312 --servings 2"},
		Uses:     []Use{{getIntakeDay, []string{"date"}}, {changeRecipeServings, []string{"date", "id", "servings"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			entry, err := readEntry(ctx, call)
			if err != nil {
				return nil, err
			}
			if entry.Recipe == nil {
				return nil, entry.unfit(call)
			}
			return changeEntry(ctx, call, changeRecipeServings, map[string]any{"servings": call.Decimal("servings")})
		},
	},
	{
		Name:    "intake edit-calories",
		Summary: "Change the given parts of a calorie entry, keep the others, and return the day.",
		Args:    []Param{dateArg},
		Options: append([]Param{
			dayEntry,
			{Name: "name", Help: "The new name"},
			{Name: "calories", Kind: Decimal, Help: "kcal; an entry copied from a placeholder needs them to count"},
		}, calorieMacros...),
		Examples: []string{"ziva-cli intake edit-calories 2026-03-14 --entry 313 --calories 500"},
		Uses:     []Use{{getIntakeDay, []string{"date"}}, {saveCalorieEntry, append([]string{"date", "id"}, calorieFields...)}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			given := givenCalorieFields(call)
			if len(given) == 0 {
				return nil, wrongUsage(call.command, "nothing to change: give --name, --calories, --protein, --carbs or --fat", "Follow the usage. See `ziva-cli intake edit-calories --help`.")
			}
			entry, err := readEntry(ctx, call)
			if err != nil {
				return nil, err
			}
			if entry.Kind != "calorie" {
				return nil, entry.unfit(call)
			}
			body, err := pickFields(entry.document, calorieFields)
			if err != nil {
				return nil, fmt.Errorf("reading the entry to edit: %w", err)
			}
			for field, value := range given {
				if body[field], err = json.Marshal(value); err != nil {
					return nil, err
				}
			}
			return changeEntry(ctx, call, saveCalorieEntry, body)
		},
	},
	{
		Name:    "intake type-calories",
		Summary: "Turn a recipe entry with unknown macros into a calorie entry of the same name, and return the day.",
		Args:    []Param{dateArg},
		Options: append([]Param{
			dayEntry,
			{Name: "calories", Kind: Decimal, Required: true, Help: "kcal of everything eaten, not of one serving"},
			{Name: "name", Help: "Default: the recipe's name"},
		}, calorieMacros...),
		Examples: []string{"ziva-cli intake type-calories 2026-03-14 --entry 314 --calories 600"},
		Uses:     []Use{{getIntakeDay, []string{"date"}}, {typeRecipeByHand, append([]string{"date", "id"}, calorieFields...)}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			entry, err := readEntry(ctx, call)
			if err != nil {
				return nil, err
			}
			if entry.Recipe == nil || entry.Recipe.PerServing != nil {
				return nil, entry.unfit(call)
			}
			body := givenCalorieFields(call)
			if !call.Has("name") {
				body["name"] = entry.Name
			}
			return changeEntry(ctx, call, typeRecipeByHand, body)
		},
	},
	{
		Name:     "intake move-entry",
		Summary:  "Move an entry to another meal type of the same date, and return the day.",
		Args:     []Param{dateArg},
		Options:  []Param{dayEntry, toMealType},
		Examples: []string{"ziva-cli intake move-entry 2026-03-14 --entry 311 --meal-type 4"},
		Uses:     []Use{{moveIntakeEntry, []string{"date", "id", "mealTypeId"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changeEntry(ctx, call, moveIntakeEntry, map[string]any{"mealTypeId": call.Number("meal-type")})
		},
	},
	{
		Name:     "intake remove-entry",
		Summary:  "Remove one entry, and return the day. Needs no --yes.",
		Args:     []Param{dateArg},
		Options:  []Param{dayEntry},
		Examples: []string{"ziva-cli intake remove-entry 2026-03-14 --entry 311"},
		Uses:     []Use{{removeIntakeEntry, []string{"date", "id"}}},
		Run: func(ctx context.Context, call *Call) (any, error) {
			return changeEntry(ctx, call, removeIntakeEntry, nil)
		},
	},
	{
		Name:    "intake clear-day",
		Summary: "Remove every entry of a date, in every meal type; its goal stays. Needs --yes.",
		Args:    []Param{dateArg},
		Options: withDeleteOptions(),
		Examples: []string{
			"ziva-cli intake clear-day 2026-03-14 --dry-run",
			"ziva-cli intake clear-day 2026-03-14 --yes",
		},
		Uses: []Use{{getIntakeDay, []string{"date"}}, {clearIntakeDay, []string{"date"}}},
		Run: runDelete(readDayClearing, func(ctx context.Context, call *Call) error {
			_, err := changeDay(ctx, call, clearIntakeDay, nil)
			return err
		}),
	},
}

// changeDay sends a change of the date the command names.
func changeDay(ctx context.Context, call *Call, operation Operation, body any) (any, error) {
	return call.Send(ctx, operation, map[string]string{"date": call.Text("date")}, body)
}

// changeEntry sends a change of the entry the command names.
func changeEntry(ctx context.Context, call *Call, operation Operation, body any) (any, error) {
	day, err := call.Send(ctx, operation, map[string]string{"date": call.Text("date"), "id": call.Text("entry")}, body)
	if isStatus(err, http.StatusNotFound) {
		return nil, noSuchEntry(call)
	}
	return day, err
}

func noSuchEntry(call *Call) *Error {
	date, entry := call.Text("date"), call.Number("entry")
	return &Error{
		Code: codeNotFound, Details: map[string]any{"date": date, "entryId": entry},
		Message: fmt.Sprintf("%s has no intake entry %d; nothing was changed", date, entry),
		Fix:     fmt.Sprintf("Read the day with `ziva-cli intake get %s`. An entry is found only on its own date.", date),
	}
}

// givenCalorieFields returns the calorieFields that were given as options.
func givenCalorieFields(call *Call) map[string]any {
	given := map[string]any{}
	for _, field := range calorieFields {
		switch {
		case !call.Has(field):
		case field == "name":
			given[field] = call.Text(field)
		default:
			given[field] = call.Decimal(field)
		}
	}
	return given
}

// savedDay is what the commands read from an intake day before they change it.
type savedDay struct {
	MealTypes []struct {
		Entries []json.RawMessage
	} `json:"mealTypes"`
}

type savedEntry struct {
	ID   int64
	Kind string
	Name string
	Food *struct{ Unit string }
	// Recipe has no PerServing when the recipe's macros were unknown.
	Recipe *struct {
		PerServing json.RawMessage `json:"perServing"`
	}
	document json.RawMessage
}

func readDay(ctx context.Context, call *Call) (savedDay, error) {
	var day savedDay
	data, err := call.Send(ctx, getIntakeDay, map[string]string{"date": call.Text("date")}, nil)
	if err != nil {
		return day, err
	}
	if err := json.Unmarshal(data, &day); err != nil {
		return day, fmt.Errorf("reading the intake day: %w", err)
	}
	return day, nil
}

// readEntry reads the entry the command names.
func readEntry(ctx context.Context, call *Call) (savedEntry, error) {
	day, err := readDay(ctx, call)
	if err != nil {
		return savedEntry{}, err
	}
	for _, mealType := range day.MealTypes {
		for _, document := range mealType.Entries {
			entry := savedEntry{document: document}
			if err := json.Unmarshal(document, &entry); err != nil {
				return savedEntry{}, fmt.Errorf("reading an intake entry: %w", err)
			}
			if entry.ID == call.Number("entry") {
				return entry, nil
			}
		}
	}
	return savedEntry{}, noSuchEntry(call)
}

// unfit refuses an entry of a kind that the command can't change, and names the
// command that can.
func (e savedEntry) unfit(call *Call) *Error {
	kind, command := "a calorie entry", "edit-calories"
	switch {
	case e.Food != nil:
		kind, command = "a food entry", "set-amount"
	case e.Recipe != nil && e.Recipe.PerServing != nil:
		kind, command = "a recipe entry with known macros", "set-servings"
	case e.Recipe != nil:
		kind, command = "a recipe entry with unknown macros", "set-servings` or `ziva-cli intake type-calories"
	}
	return wrongUsage(call.command, "entry "+strconv.FormatInt(e.ID, 10)+" is "+kind+"; nothing was changed", "Change it with `ziva-cli intake "+command+"`.")
}

func readDayClearing(ctx context.Context, call *Call) (Deletion, error) {
	day, err := readDay(ctx, call)
	if err != nil {
		return Deletion{}, err
	}
	entries := 0
	for _, mealType := range day.MealTypes {
		entries += len(mealType.Entries)
	}
	return Deletion{
		Record:  map[string]any{"type": "intake-day", "date": call.Text("date")},
		Effects: map[string]any{"entries": entries},
	}, nil
}
