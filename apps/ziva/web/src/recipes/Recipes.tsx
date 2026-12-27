import { Button, IconButton, List, ListSection, Message, PlusIcon, Popup, Row, SummaryCard, TextField, TextLink } from "@marekbleschke/ui";
import { DraftNumberField } from "./DraftNumberField";
import { DescriptionField } from "./DescriptionField";
import { IngredientRows } from "./IngredientRows";
import { CustomIngredient } from "./CustomIngredient";
import { useRecipeDraft } from "./recipeAuthoring";
import { pickedRow, swappedRow, uncountedRow, type IngredientRow, type Macros, type RecipeDocument } from "./recipeDraft";
import type { Food } from "../foods/foodForm";
import type { CatalogProduct } from "../foods/foods";
import { FoodSearch } from "../foods/FoodSearch";
import { DeleteRecipe } from "./DeleteRecipe";
import { useOfflineStatus } from "../offline/offline";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate, useParams, useSearchParams } from "react-router";
import Markdown from "react-markdown";
import { fetchRecipe, fetchRecipes, isRecipeNotFound, recipesKey, servingsText } from "./recipeList";
import { formatAmount, formatMacro, formatSummaryNumber } from "../numbers";
import { RecipeToListSheet } from "../groceries/RecipeToList";
import { libraryContents } from "./variantGroupData";
import { DuplicateAsVariant, NewVariantGroup, useVariantGroups, VariantGroupField } from "./VariantGroups";
import { AddToBookSheet } from "./AddToBook";
import { Library } from "./Library";
import { LibraryGroupRow } from "./LibraryGroupRow";
import { addRecipeToBook, isInBook, recipeBookPath, recipePath } from "./recipeBookData";
import { BackToBook, useRecipeBook, useRecipeBooks } from "./RecipeBookParts";
import { RecipeViews } from "./RecipeViews";
import { ZivaPage } from "../ZivaPage";

export function Recipes() {
  const [creating, setCreating] = useState(false);
  const { offline } = useOfflineStatus();
  const recipes = useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  const library = recipes.data;
  const groups = useVariantGroups().data ?? [];
  return <ZivaPage title="Recipes">
    <RecipeViews current="recipes" />
    <SummaryCard label="Recipe count" figure={library ? formatSummaryNumber(library.length) : null}
      actions={<>
        <NewVariantGroup />
        <IconButton kind="main" label="New recipe" icon={<PlusIcon />} disabled={offline} onClick={() => setCreating(true)} />
      </>} />
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {creating && <RecipeSheet section="New recipe" onClose={() => setCreating(false)} />}
    {recipes.isPending && <Message kind="status">Loading recipes…</Message>}
    {recipes.isError && <Message kind="error">Couldn't load the recipes.</Message>}
    {library?.length === 0 && groups.length === 0 && <Message kind="empty">No recipes yet.</Message>}
    {library && (library.length > 0 || groups.length > 0) && <Library contents={libraryContents(library, groups)}
      groupRow={(shown) => <LibraryGroupRow {...shown} recipes={library} />} />}
  </ZivaPage>;
}

export function Recipe() {
  const [section, setSection] = useState<"Basics" | "Ingredients" | "Description">();
  const [addingToList, setAddingToList] = useState(false);
  const [addingToBook, setAddingToBook] = useState(false);
  // The book a recipe was last added to here, and which recipe that was, as the
  // screen stays when it moves on to a variant's copy.
  const [filed, setFiled] = useState<{ recipeId: number; bookName: string }>();
  const { offline } = useOfflineStatus();
  const { id } = useParams();
  // The book the recipe was opened from. One that is gone is left out, so
  // nothing leads back to it.
  const openedFrom = Number(useSearchParams()[0].get("book"));
  const { book, missing } = useRecipeBook(openedFrom);
  const bookId = missing ? undefined : openedFrom || undefined;
  const query = useQuery({ queryKey: ["recipe", Number(id)], queryFn: () => fetchRecipe(Number(id)), retry: (failures, error) => !isRecipeNotFound(error) && failures < 3 });
  const recipe = query.data;
  const title = recipe?.name ?? (query.isError && isRecipeNotFound(query.error) ? "Recipe not found" : "Recipe");
  return <ZivaPage title={title}>
    {bookId !== undefined && <BackToBook id={bookId} name={book?.name} />}
    {query.isPending && <Message kind="status">Loading recipe…</Message>}
    {query.isError && <Message kind="error">{isRecipeNotFound(query.error) ? "Recipe not found." : "Couldn't load the recipe."}</Message>}
    {recipe && <article className="grid gap-5">
      <SummaryCard label="Calories per serving" figure={recipe.macros ? `${formatSummaryNumber(recipe.macros.calories)} kcal` : null}
        note={servingsText(recipe.servings)} status={recipe.variantGroup && <span className="text-ui-small text-ui-muted">Variant in {recipe.variantGroup.name}</span>} />
      <div className="flex flex-wrap gap-2">
        <Button disabled={offline} onClick={() => setSection("Basics")}>Edit basics</Button>
        <Button onClick={() => setAddingToList(true)}>Add to grocery list</Button>
        <Button disabled={offline} onClick={() => setAddingToBook(true)}>Add to recipe book</Button>
        {recipe.variantGroup && <DuplicateAsVariant recipeId={recipe.id} recipeName={recipe.name} pathTo={(copyId) => recipePath(copyId, bookId)} />}
      </div>
      <InBooks recipe={recipe} />
      {filed?.recipeId === recipe.id && <Message kind="status">Added to {filed.bookName}.</Message>}
      {addingToBook && <AddToBookSheet file={(book) => addRecipeToBook(book, recipe.id)} onFiled={(book) => setFiled({ recipeId: recipe.id, bookName: book.name })} onClose={() => setAddingToBook(false)} />}
      {addingToList && <RecipeToListSheet recipe={recipe} onClose={() => setAddingToList(false)} />}
      {offline && <Message kind="status">Editing needs the server.</Message>}
      {recipe.tags.length > 0 && <ul role="list" aria-label="Tags" className="flex flex-wrap gap-2">{recipe.tags.map((tag) => <li key={tag} className="rounded-full bg-ui-tint px-2.5 py-1 text-ui-small">{tag}</li>)}</ul>}
      <ListSection title="Macros per serving">
        {recipe.macros ? <MacroList macros={recipe.macros} /> : <Message kind="status">Unknown. Plans count this recipe as nothing.</Message>}
        {recipe.macroOverride && <>
          <Message kind="status">Typed by hand, in place of the computed macros.</Message>
          <ComputedMacros computed={recipe.computed} />
        </>}
        <Message kind="status">{recipe.computed.counted} of {recipe.computed.total} ingredients counted</Message>
      </ListSection>
      <ListSection title="Ingredients">
        <div className="my-2"><Button disabled={offline} onClick={() => setSection("Ingredients")}>Edit ingredients</Button></div>
        {recipe.ingredients.length > 0 ? <List label="Ingredients">{recipe.ingredients.map((ingredient, index) => <Row key={index}
          name={`${formatAmount(ingredient.amount, ingredient.unit)} ${ingredient.name}`} detail={ingredient.food?.name}
          notes={ingredient.warning && <span className="text-ui-caution">{ingredient.warning}</span>} />)}</List> : <Message kind="empty">No ingredients yet.</Message>}
      </ListSection>
      <ListSection title="Description">
        <div className="my-2"><Button disabled={offline} onClick={() => setSection("Description")}>Edit description</Button></div>
        {recipe.description ? <div className="markdown"><Markdown>{recipe.description}</Markdown></div> : <Message kind="empty">No description yet.</Message>}
      </ListSection>
      <DeleteRecipe recipe={recipe} disabled={offline} returnTo={bookId === undefined ? "/recipes" : recipeBookPath(bookId)} />
      {section && <RecipeSheet key={`${recipe.id}-${section}`} recipe={recipe} section={section} onClose={() => setSection(undefined)} />}
    </article>}
  </ZivaPage>;
}

// The books the recipe is in, on its own or through its variant group, each a
// link. Nothing shows for a recipe in none.
function InBooks({ recipe }: { recipe: RecipeDocument }) {
  const navigate = useNavigate();
  const books = useRecipeBooks().data?.filter((book) => isInBook(book, recipe)) ?? [];
  if (books.length === 0) return null;
  return <div className="flex flex-wrap items-baseline gap-x-3 gap-y-2 text-ui-small">
    <span id="in-recipe-books" className="text-ui-muted">In recipe books</span>
    <ul role="list" aria-labelledby="in-recipe-books" className="contents">
      {books.map((book) => <li key={book.id}><TextLink href={recipeBookPath(book.id)} onNavigate={navigate}>{book.name}</TextLink></li>)}
    </ul>
  </div>;
}

function MacroList({ macros }: { macros: Macros }) {
  return <dl className="mt-3 grid grid-cols-2 gap-3">
    {([ ["Calories", macros.calories, "kcal"], ["Protein", macros.protein, "g"], ["Fat", macros.fat, "g"], ["Carbs", macros.carbs, "g"] ] as const).map(([name, value, unit]) => <div key={name}><dt className="text-ui-small text-ui-muted">{name}</dt><dd className="font-semibold tabular-nums">{formatMacro(value)} {unit}</dd></div>)}
  </dl>;
}

// The computed macros beside an override, for comparing the two.
function ComputedMacros({ computed }: { computed: RecipeDocument["computed"] }) {
  return <div role="group" aria-label="Computed from ingredients" className="mt-3 rounded-lg bg-ui-tint p-3">
    <p className="text-ui-label font-semibold">Computed from ingredients</p>
    {computed.macros ? <MacroList macros={computed.macros} /> : <p className="mt-1 text-ui-small text-ui-muted">Unknown: no ingredient is counted.</p>}
  </div>;
}

function RecipeSheet({ recipe, section, onClose }: { recipe?: RecipeDocument; section: "New recipe" | "Basics" | "Ingredients" | "Description"; onClose: () => void }) {
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const editor = useRecipeDraft(recipe, (document) => {
    onClose();
    if (!recipe) void navigate(recipePath(document.id));
  });
  const disabled = offline || editor.save.isPending || editor.latest.isPending;
  // The row whose food is being swapped.
  const [swapping, setSwapping] = useState<IngredientRow>();
  // How an ingredient is being added, if one is.
  const [adding, setAdding] = useState<"search" | "custom">();
  // The row last added by a search, whose amount takes the focus.
  const [picked, setPicked] = useState<number>();
  function add(found: Food | CatalogProduct) {
    const row = pickedRow(found);
    editor.addRow(row);
    setPicked(row.key);
    setAdding(undefined);
  }
  function addCustom(row: IngredientRow) {
    editor.addRow(row);
    setAdding(undefined);
  }
  function swap(replace: (row: IngredientRow) => IngredientRow) {
    if (!swapping) return;
    editor.change({ ingredients: editor.draft.ingredients.map((row) => row.key === swapping.key ? replace(row) : row) });
    setSwapping(undefined);
  }
  const fields = section === "New recipe" ? ["name"] as const : ["name", "servings", "calories", "protein", "fat", "carbs", "tags"] as const;
  const creating = section === "New recipe";
  return <Popup title={section} closeLabel="Close" onClose={onClose}
    onSubmit={() => { if (!disabled) editor.save.mutate(editor.draft); }}
    actions={<><Button type="submit" kind="main" disabled={disabled}>{creating ? "Create recipe" : "Save"}</Button><Button onClick={onClose}>Cancel</Button></>}>
    <fieldset disabled={disabled} className="min-w-0 space-y-4">
      {(section === "Basics" || creating) && fields.map((field) => {
        const Control = field === "name" || field === "tags" ? TextField : DraftNumberField;
        return <Control key={field} label={field === "name" ? "Recipe name" : field.charAt(0).toUpperCase() + field.slice(1)}
          value={editor.draft[field]} error={editor.problems[field]} onChange={(value) => editor.change({ [field]: value })} />;
      })}
      {section === "Basics" && <>
        <VariantGroupField disabled={disabled} value={editor.draft.variantGroupId} problem={editor.problems.variantGroupId} onChange={(variantGroupId) => editor.change({ variantGroupId })} />
        {editor.recipe && <ComputedMacros computed={editor.recipe.computed} />}
        <Button onClick={editor.clearMacros}>Restore computed macros</Button>
        <p className="text-ui-small text-ui-muted">Macros are per serving. Fill in all four to override the macros computed from the ingredients, or clear them to use the computed ones. Separate tags with commas.</p>
      </>}
      {section === "Ingredients" && <IngredientRows rows={editor.draft.ingredients} problems={editor.problems} onChange={(ingredients) => editor.change({ ingredients })} onAdd={editor.addRow} onSwap={(row) => setSwapping(row)} onSearch={() => setAdding("search")} onCustom={() => setAdding("custom")} focusRow={picked} />}
      {section === "Description" && <DescriptionField value={editor.draft.description} onChange={(description) => editor.change({ description })} />}
    </fieldset>
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {editor.changedElsewhere && <Message kind="error" actions={<Button disabled={disabled} onClick={() => editor.latest.mutate()}>Show the latest version</Button>}>
      This recipe changed elsewhere, so your changes weren't saved. The latest version replaces what you typed.
    </Message>}
    {editor.latestFailure && <Message kind="error">{editor.latestFailure}</Message>}
    {editor.deletedElsewhere && <Message kind="error">This recipe was deleted elsewhere, so your changes weren't saved.</Message>}
    {editor.failure && <Message kind="error">{editor.failure}</Message>}
    {swapping && <Popup title={`Swap the food for ${swapping.name.trim() || "the ingredient"}`} closeLabel="Close" onClose={() => setSwapping(undefined)} actions={<><Button onClick={() => swap(uncountedRow)}>Don't count</Button><Button onClick={() => setSwapping(undefined)}>Cancel</Button></>}>
      <FoodSearch onPick={(found) => swap((row) => swappedRow(row, found))} onPickProduct={(found) => swap((row) => swappedRow(row, found))} />
    </Popup>}
    {adding === "search" && <Popup title="Add ingredient" closeLabel="Close" onClose={() => setAdding(undefined)} actions={<Button onClick={() => setAdding(undefined)}>Cancel</Button>}>
      <FoodSearch onPick={add} onPickProduct={add} />
    </Popup>}
    {adding === "custom" && <Popup title="Custom ingredient" closeLabel="Close" onClose={() => setAdding(undefined)} actions={<Button onClick={() => setAdding(undefined)}>Cancel</Button>}>
      <CustomIngredient onAdd={addCustom} />
    </Popup>}
  </Popup>;
}
