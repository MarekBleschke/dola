import { Button, Dropdown, List, Message, Row, TextField } from "@marekbleschke/ui";
import { useState, type ReactNode } from "react";
import type { components } from "../api/schema";
import { allTags } from "./libraryFilter";
import { bookContents, type RecipeBookSummary } from "./recipeBookData";
import { libraryContents, pickerRows, variantCountLabel, type PickerRow, type VariantGroup } from "./variantGroupData";
import { GroupMark, MacroLine, variantMacros } from "./VariantGroups";

// What the picker needs of a recipe: a recipe summary has it all.
type Pickable = { id: number; name: string; tags: string[]; macros?: components["schemas"]["Macros"] | null; variantGroup?: VariantGroup | null };

// The choice of no book. Books have ids from 1.
const everyRecipe = 0;

// The device's one recipe picker: a search box, tag chips and a list of recipes
// to tap, each variant group one row that opens to its variants. Given books, it
// can keep to one of them. The grocery list's "Add a recipe" and a plan meal's recipe both use it.
export function RecipePicker<Recipe extends Pickable>({ recipes, books = [], detail, leading, onPick }: {
  recipes: Recipe[];
  // The recipe books to choose one from, to pick among its recipes only.
  books?: RecipeBookSummary[];
  // A line under a recipe's name.
  detail?: (recipe: Recipe) => ReactNode;
  // Extra choices shown above the list, such as a placeholder.
  leading?: ReactNode;
  onPick: (recipe: Recipe) => void;
}) {
  const [search, setSearch] = useState("");
  const [pickedTag, setPickedTag] = useState<string>();
  const [pickedBook, setPickedBook] = useState<number>(everyRecipe);
  // Groups opened or closed by hand, until the search changes.
  const [toggled, setToggled] = useState<ReadonlyMap<number, boolean>>(new Map());
  const book = books.find(({ id }) => id === pickedBook);
  const contents = book ? bookContents(book, recipes, []) : libraryContents(recipes, []);
  const shown = [...contents.grouped, ...contents.individual];
  const tags = allTags(shown);
  const tag = pickedTag !== undefined && tags.includes(pickedTag) ? pickedTag : undefined;
  const rows = pickerRows(contents, search, tag);
  return <div className="shared-ui grid gap-3 text-ui-body text-ui-content">
    {books.length > 0 && <Dropdown label="Recipe book" value={book?.id ?? everyRecipe} onChange={setPickedBook}
      options={[{ value: everyRecipe, label: "All recipes" }, ...books.map(({ id, name }) => ({ value: id, label: name }))]} />}
    <TextField type="search" label="Search recipes" placeholder="Search recipes" hideLabel value={search}
      onChange={(value) => { setSearch(value); setToggled(new Map()); }} />
    {tags.length > 0 && <div role="group" aria-label="Filter by tag" className="flex flex-wrap gap-2">
      {tags.map((name) => <Button key={name} isPressed={name === tag} onClick={() => setPickedTag(name === tag ? undefined : name)}>{name}</Button>)}
    </div>}
    {leading}
    {rows.length === 0 ? <Message kind="empty">{book && shown.length === 0 ? "No recipes in this book yet." : "No recipes match."}</Message> : <List label="Recipes">{rows.map((row) => row.kind === "recipe"
      ? <Row key={`recipe ${row.recipe.id}`} name={row.recipe.name} detail={detail?.(row.recipe)} onOpen={() => onPick(row.recipe)} />
      : <PickerGroup key={`group ${row.group.id}`} row={row} open={toggled.get(row.group.id) ?? row.open}
          onToggle={(open) => setToggled(new Map(toggled).set(row.group.id, open))} onPick={onPick} />)}</List>}
  </div>;
}

// A group as one row with its name, variant count and macro ranges, that opens
// to its variants. A group with one variant picks it on tap. The intake food
// search shows its recipe hits' groups with it too.
export function PickerGroup<Recipe extends Omit<Pickable, "tags">>({ row, open, onToggle, onPick }: {
  row: Extract<PickerRow<Recipe>, { kind: "group" }>;
  open: boolean;
  onToggle: (open: boolean) => void;
  onPick: (recipe: Recipe) => void;
}) {
  const { group, variants, macros, highlighted } = row;
  const only = row.pickDirectly ? variants[0] : undefined;
  return <Row before={<GroupMark />} name={group.name} isExpanded={only ? undefined : open}
    onOpen={() => only ? onPick(only) : onToggle(!open)}
    detail={<>{only ? only.name : variantCountLabel(variants.length)} · <MacroLine ranges={macros} /></>}
    notes={open && !only && <List label={`Variants of ${group.name}`}>
      {variants.map((recipe) => <Row key={recipe.id} name={recipe.name} detail={variantMacros(recipe)}
        highlighted={highlighted.includes(recipe)} onOpen={() => onPick(recipe)} />)}
    </List>} />;
}
