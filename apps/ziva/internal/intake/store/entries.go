// Package store keeps intake in the shared SQLite database. Its meal-type and
// Foods read ports query meal prep's tables directly, which is how intake reads
// them without importing meal prep's code. Recipes and plans are read, and
// Foods created, through meal prep's use cases in internal/command instead
// (ADR 0008). Adding entries, and every read it needs, joins the transaction its
// context carries (database.WithTx), so the entries, the Food they create and the
// request key are stored together.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/app"
	"github.com/MarekBleschke/dola/apps/ziva/internal/intake/domain"
	"github.com/MarekBleschke/dola/packages/database"
)

// Entries keeps intake entries in SQLite.
type Entries struct {
	db *sql.DB
}

// NewEntries returns the entry store over db.
func NewEntries(db *sql.DB) *Entries {
	return &Entries{db: db}
}

// EntriesOn returns a date's entries in the order they were added.
func (s *Entries) EntriesOn(ctx context.Context, date domain.Date) ([]domain.Entry, error) {
	return s.read(ctx, "the entries of "+string(date), `e.date = ?`, `ORDER BY e.id`, date)
}

// EntriesBetween returns the entries of the dates from from to to in the order
// they were added.
func (s *Entries) EntriesBetween(ctx context.Context, from, to domain.Date) ([]domain.Entry, error) {
	return s.read(ctx, fmt.Sprintf("the entries from %s to %s", from, to), `e.date BETWEEN ? AND ?`, `ORDER BY e.id`, from, to)
}

// Entry returns one entry of a date.
func (s *Entries) Entry(ctx context.Context, date domain.Date, id domain.EntryID) (domain.Entry, error) {
	entries, err := s.read(ctx, fmt.Sprintf("entry %d of %s", id, date), `e.date = ? AND e.id = ?`, `ORDER BY e.id`, date, id)
	if err != nil {
		return domain.Entry{}, err
	}
	if len(entries) == 0 {
		return domain.Entry{}, app.ErrEntryNotFound
	}
	return entries[0], nil
}

// read returns the entries that match where, in the order of tail, with the
// copies of their foods. what names them for errors.
func (s *Entries) read(ctx context.Context, what, where, tail string, args ...any) ([]domain.Entry, error) {
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT e.id, e.date, e.meal_type_id, e.kind, e.name, e.calories, e.protein, e.carbs, e.fat, e.plan_name,
		       f.food_id, f.basis, f.calories, f.protein, f.carbs, f.fat, f.amount, f.unit,
		       r.recipe_id, r.calories, r.protein, r.carbs, r.fat, r.servings
		FROM intake_entries e
		LEFT JOIN intake_food_entries f ON f.entry_id = e.id
		LEFT JOIN intake_recipe_entries r ON r.entry_id = e.id
		WHERE `+where+` `+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	entries := []domain.Entry{}
	foods := map[domain.EntryID]*domain.FoodEntry{}
	for rows.Next() {
		var entry domain.Entry
		var kind domain.EntryKind
		var name string
		var calories, protein, carbs, fat sql.NullFloat64
		var planName sql.NullString
		var foodID sql.NullInt64
		var basis, unit sql.NullString
		var per100 [4]sql.NullFloat64
		var amount sql.NullFloat64
		var recipeID sql.NullInt64
		var perServing [4]sql.NullFloat64
		var servings sql.NullFloat64
		err := rows.Scan(&entry.ID, &entry.Date, &entry.MealTypeID, &kind, &name,
			&calories, &protein, &carbs, &fat, &planName,
			&foodID, &basis, &per100[0], &per100[1], &per100[2], &per100[3], &amount, &unit,
			&recipeID, &perServing[0], &perServing[1], &perServing[2], &perServing[3], &servings)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", what, err)
		}
		entry.PlanName = planName.String
		switch kind {
		case domain.KindRecipe:
			entry.Recipe = &domain.RecipeEntry{RecipeID: domain.RecipeID(recipeID.Int64), Name: name, Servings: servings.Float64}
			if perServing[0].Valid {
				entry.Recipe.PerServing = &domain.Macros{
					Calories: perServing[0].Float64, Protein: perServing[1].Float64, Carbs: perServing[2].Float64, Fat: perServing[3].Float64,
				}
			}
		case domain.KindFood:
			entry.Food = &domain.FoodEntry{
				FoodID: domain.FoodID(foodID.Int64), Name: name, Basis: basis.String,
				Per100:   domain.Macros{Calories: per100[0].Float64, Protein: per100[1].Float64, Carbs: per100[2].Float64, Fat: per100[3].Float64},
				Portions: []domain.Portion{}, Amount: amount.Float64, Unit: unit.String,
			}
			foods[entry.ID] = entry.Food
		default:
			entry.Calorie = domain.CalorieEntry{
				Name: name, Calories: fromNull(calories),
				Protein: fromNull(protein), Carbs: fromNull(carbs), Fat: fromNull(fat),
			}
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	if len(foods) == 0 {
		return entries, nil
	}
	if err := s.readPortions(ctx, what, foods); err != nil {
		return nil, err
	}
	return entries, nil
}

// readPortions fills in the copied portions of the food entries in foods.
func (s *Entries) readPortions(ctx context.Context, what string, foods map[domain.EntryID]*domain.FoodEntry) error {
	ids := make([]any, 0, len(foods))
	marks := make([]string, 0, len(foods))
	for id := range foods {
		ids = append(ids, id)
		marks = append(marks, "?")
	}
	rows, err := connection(ctx, s.db).QueryContext(ctx, `
		SELECT entry_id, name, amount FROM intake_food_entry_portions
		WHERE entry_id IN (`+strings.Join(marks, ",")+`) ORDER BY entry_id, position`, ids...)
	if err != nil {
		return fmt.Errorf("reading the portions of %s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id domain.EntryID
		var portion domain.Portion
		if err := rows.Scan(&id, &portion.Name, &portion.Amount); err != nil {
			return fmt.Errorf("reading a portion of %s: %w", what, err)
		}
		if food := foods[id]; food != nil {
			food.Portions = append(food.Portions, portion)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading the portions of %s: %w", what, err)
	}
	return nil
}

// recentScan is how many of a meal type's latest entries are read to find the
// recently used ones.
const recentScan = 200

// LatestEntries returns the latest entries of mealType on any date, newest
// first.
func (s *Entries) LatestEntries(ctx context.Context, mealType domain.MealTypeID) ([]domain.Entry, error) {
	return s.read(ctx, fmt.Sprintf("the latest entries of meal type %d", mealType),
		`e.meal_type_id = ?`, fmt.Sprintf(`ORDER BY e.id DESC LIMIT %d`, recentScan), mealType)
}

// EntryByID returns the entry with id on whatever date it is.
func (s *Entries) EntryByID(ctx context.Context, id domain.EntryID) (domain.Entry, error) {
	entries, err := s.read(ctx, fmt.Sprintf("entry %d", id), `e.id = ?`, ``, id)
	if err != nil {
		return domain.Entry{}, err
	}
	if len(entries) == 0 {
		return domain.Entry{}, app.ErrEntryNotFound
	}
	return entries[0], nil
}

// AddEntries stores new entries in order, all or none, each with the copy of
// its food or recipe.
func (s *Entries) AddEntries(ctx context.Context, entries []domain.Entry) ([]domain.Entry, error) {
	added := make([]domain.Entry, 0, len(entries))
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		for _, entry := range entries {
			stored, err := insert(ctx, tx, entry)
			if err != nil {
				return err
			}
			added = append(added, stored)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return added, nil
}

// inTx runs write in one transaction, committed when it returns no error. In
// the transaction ctx carries, it joins that one instead, which commits or
// rolls back as a whole.
func (s *Entries) inTx(ctx context.Context, write func(tx *sql.Tx) error) (err error) {
	if tx, ok := database.TxFrom(ctx); ok {
		return write(tx)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("adding entries: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = write(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("adding entries: %w", err)
	}
	return nil
}

// insert adds one entry inside tx, with its food's or recipe's copy.
func insert(ctx context.Context, tx *sql.Tx, entry domain.Entry) (domain.Entry, error) {
	// Only a calorie entry fills in the typed columns.
	kind, c := entry.Kind(), domain.CalorieEntry{}
	if kind == domain.KindCalorie {
		c = entry.Calorie
	}
	planName := sql.NullString{String: entry.PlanName, Valid: entry.PlanName != ""}
	err := tx.QueryRowContext(ctx, `
		INSERT INTO intake_entries (date, meal_type_id, kind, name, calories, protein, carbs, fat, plan_name)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`,
		entry.Date, entry.MealTypeID, kind, entry.Name(), toNull(c.Calories), toNull(c.Protein), toNull(c.Carbs), toNull(c.Fat), planName,
	).Scan(&entry.ID)
	if isForeignKeyViolation(err) {
		return domain.Entry{}, app.ErrMealTypeNotFound
	}
	if err != nil {
		return domain.Entry{}, fmt.Errorf("adding an entry on %s: %w", entry.Date, err)
	}
	if f := entry.Food; kind == domain.KindFood {
		foodID := sql.NullInt64{Int64: int64(f.FoodID), Valid: f.FoodID != 0}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO intake_food_entries (entry_id, food_id, basis, calories, protein, carbs, fat, amount, unit)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			entry.ID, foodID, f.Basis, f.Per100.Calories, f.Per100.Protein, f.Per100.Carbs, f.Per100.Fat, f.Amount, f.Unit)
		if err != nil {
			return domain.Entry{}, fmt.Errorf("adding a food entry on %s: %w", entry.Date, err)
		}
		for position, portion := range f.Portions {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO intake_food_entry_portions (entry_id, position, name, amount) VALUES (?, ?, ?, ?)`,
				entry.ID, position, portion.Name, portion.Amount)
			if err != nil {
				return domain.Entry{}, fmt.Errorf("adding a food entry's portion on %s: %w", entry.Date, err)
			}
		}
	}
	if r := entry.Recipe; kind == domain.KindRecipe {
		recipeID := sql.NullInt64{Int64: int64(r.RecipeID), Valid: r.RecipeID != 0}
		var perServing [4]sql.NullFloat64
		if m := r.PerServing; m != nil {
			for i, value := range []float64{m.Calories, m.Protein, m.Carbs, m.Fat} {
				perServing[i] = sql.NullFloat64{Float64: value, Valid: true}
			}
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO intake_recipe_entries (entry_id, recipe_id, calories, protein, carbs, fat, servings)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			entry.ID, recipeID, perServing[0], perServing[1], perServing[2], perServing[3], r.Servings)
		if err != nil {
			return domain.Entry{}, fmt.Errorf("adding a recipe entry on %s: %w", entry.Date, err)
		}
	}
	return entry, nil
}

// UpdateCalorieEntry replaces what was typed for an entry.
func (s *Entries) UpdateCalorieEntry(ctx context.Context, date domain.Date, id domain.EntryID, entry domain.CalorieEntry) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `
		UPDATE intake_entries SET name = ?, calories = ?, protein = ?, carbs = ?, fat = ?
		WHERE id = ? AND date = ? AND kind = 'calorie'`,
		entry.Name, toNull(entry.Calories), toNull(entry.Protein), toNull(entry.Carbs), toNull(entry.Fat), id, date)
	return changedOne(result, err, "updating entry %d on %s", id, date)
}

// UpdateFoodAmount sets a food entry's amount and unit.
func (s *Entries) UpdateFoodAmount(ctx context.Context, date domain.Date, id domain.EntryID, amount float64, unit string) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `
		UPDATE intake_food_entries SET amount = ?, unit = ?
		WHERE entry_id = (SELECT id FROM intake_entries WHERE id = ? AND date = ? AND kind = 'food')`,
		amount, unit, id, date)
	return changedOne(result, err, "changing the amount of entry %d on %s", id, date)
}

// UpdateRecipeServings sets a recipe entry's servings.
func (s *Entries) UpdateRecipeServings(ctx context.Context, date domain.Date, id domain.EntryID, servings float64) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `
		UPDATE intake_recipe_entries SET servings = ?
		WHERE entry_id = (SELECT id FROM intake_entries WHERE id = ? AND date = ? AND kind = 'recipe')`,
		servings, id, date)
	return changedOne(result, err, "changing the servings of entry %d on %s", id, date)
}

// ReplaceRecipeEntry turns a recipe entry into a calorie entry, keeping its id
// and so its place in the day.
func (s *Entries) ReplaceRecipeEntry(ctx context.Context, date domain.Date, id domain.EntryID, entry domain.CalorieEntry) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("typing entry %d on %s by hand: %w", id, date, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	_, err = tx.ExecContext(ctx, `
		DELETE FROM intake_recipe_entries
		WHERE entry_id = (SELECT id FROM intake_entries WHERE id = ? AND date = ? AND kind = 'recipe')`, id, date)
	if err != nil {
		return fmt.Errorf("typing entry %d on %s by hand: %w", id, date, err)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE intake_entries SET kind = 'calorie', name = ?, calories = ?, protein = ?, carbs = ?, fat = ?
		WHERE id = ? AND date = ? AND kind = 'recipe'`,
		entry.Name, toNull(entry.Calories), toNull(entry.Protein), toNull(entry.Carbs), toNull(entry.Fat), id, date)
	if err = changedOne(result, err, "typing entry %d on %s by hand", id, date); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("typing entry %d on %s by hand: %w", id, date, err)
	}
	return nil
}

// MoveEntry gives an entry another meal type.
func (s *Entries) MoveEntry(ctx context.Context, date domain.Date, id domain.EntryID, mealType domain.MealTypeID) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `
		UPDATE intake_entries SET meal_type_id = ? WHERE id = ? AND date = ?`, mealType, id, date)
	if isForeignKeyViolation(err) {
		return app.ErrMealTypeNotFound
	}
	return changedOne(result, err, "moving entry %d on %s", id, date)
}

// RemoveEntry deletes an entry.
func (s *Entries) RemoveEntry(ctx context.Context, date domain.Date, id domain.EntryID) error {
	result, err := connection(ctx, s.db).ExecContext(ctx, `DELETE FROM intake_entries WHERE id = ? AND date = ?`, id, date)
	return changedOne(result, err, "removing entry %d on %s", id, date)
}

// ClearDay deletes every entry on date.
func (s *Entries) ClearDay(ctx context.Context, date domain.Date) error {
	if _, err := connection(ctx, s.db).ExecContext(ctx, `DELETE FROM intake_entries WHERE date = ?`, date); err != nil {
		return fmt.Errorf("clearing %s: %w", date, err)
	}
	return nil
}

// changedOne turns a write that found no entry into ErrEntryNotFound.
func changedOne(result sql.Result, err error, doing string, id domain.EntryID, date domain.Date) error {
	if err == nil {
		var changed int64
		changed, err = result.RowsAffected()
		if err == nil && changed == 0 {
			return app.ErrEntryNotFound
		}
	}
	if err != nil {
		return fmt.Errorf(doing+": %w", id, date, err)
	}
	return nil
}

func toNull(value *float64) sql.NullFloat64 {
	if value == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *value, Valid: true}
}

func fromNull(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	return &value.Float64
}

// isForeignKeyViolation also takes the code of a trigger failure, because that
// is how SQLite reports some foreign key failures.
func isForeignKeyViolation(err error) bool {
	var failure *sqlite.Error
	if !errors.As(err, &failure) {
		return false
	}
	return failure.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY || failure.Code() == sqlite3.SQLITE_CONSTRAINT_TRIGGER
}
