import { DeletePopup, IconButton, List, Menu, Message, MoreIcon, PlusIcon, Row, SummaryCard, TextLink } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate, useParams } from "react-router";
import { formatSummaryNumber } from "../numbers";
import { useOfflineStatus } from "../offline/offline";
import { ZivaPage } from "../ZivaPage";
import {
  createRecipeBook,
  bookContents,
  deleteRecipeBook,
  fetchRecipeBook,
  recipeBookKey,
  recipeBookPath,
  recipeBooksKey,
  recipeBooksPath,
  recipeCountLabel,
  removeRecipeFromBook,
  removeVariantGroupFromBook,
  renameRecipeBook,
  type RecipeBookSummary,
} from "./recipeBookData";
import { Library } from "./Library";
import { BookNameSheet, useRecipeBook, useRecipeBooks } from "./RecipeBookParts";
import { fetchRecipes, recipesKey, type RecipeSummary } from "./recipeList";
import { RecipeViews } from "./RecipeViews";
import { GroupRow, useVariantGroups } from "./VariantGroups";

// Every recipe book, one row each.
export function RecipeBooks() {
  const [creating, setCreating] = useState(false);
  const { offline } = useOfflineStatus();
  const navigate = useNavigate();
  const books = useRecipeBooks();
  return <ZivaPage title="Recipes">
    <RecipeViews current="books" />
    <SummaryCard label="Recipe book count" figure={books.data ? formatSummaryNumber(books.data.length) : null}
      actions={<IconButton kind="main" label="New book" icon={<PlusIcon />} disabled={offline} onClick={() => setCreating(true)} />} />
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {creating && <BookNameSheet title="New recipe book" action="Create book" onSave={createRecipeBook} onClose={() => setCreating(false)} />}
    {books.isPending && <Message kind="status">Loading recipe books…</Message>}
    {books.isError && <Message kind="error">Couldn't load the recipe books.</Message>}
    {books.data?.length === 0 && <Message kind="empty">No recipe books yet. Create one with + to collect recipes, such as Weeknight dinners.</Message>}
    {books.data && books.data.length > 0 && <List label="Recipe books">
      {books.data.map((book) => <Row key={book.id} name={book.name} detail={recipeCountLabel(book.recipeCount)}
        link={{ href: recipeBookPath(book.id), onNavigate: navigate }} />)}
    </List>}
  </ZivaPage>;
}

// One recipe book's own screen.
export function RecipeBook() {
  const { id } = useParams();
  const { offline } = useOfflineStatus();
  const { book, isError, missing } = useRecipeBook(Number(id));
  return <ZivaPage title={book?.name ?? (missing ? "Recipe book not found" : "Recipe book")} actions={book && <BookActions key={book.id} book={book} />}>
    <RecipeViews current="books" />
    {!book && !missing && !isError && <Message kind="status">Loading recipe book…</Message>}
    {isError && <Message kind="error">Couldn't load the recipe book.</Message>}
    {missing && <Message kind="error">Recipe book not found.</Message>}
    {book && offline && <Message kind="status">Editing needs the server.</Message>}
    {book && <BookRecipes key={book.id} book={book} />}
  </ZivaPage>;
}

// Something to take out of a book, how it is done and what to say after it.
type Removal = { name: string; remove: () => Promise<void>; done: string };

// What a book holds, as the library's own list shows it. The only actions are
// the book's: a group and its recipes are changed in All recipes.
function BookRecipes({ book }: { book: RecipeBookSummary }) {
  const { offline } = useOfflineStatus();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const removal = useMutation({
    mutationFn: ({ remove }: Removal) => remove(),
    // After a failure too, as what was to be removed may be gone.
    onSettled: () => queryClient.invalidateQueries({ queryKey: recipeBooksKey }),
  });
  const filed = useQuery({ queryKey: recipeBookKey(book.id), queryFn: () => fetchRecipeBook(book.id) });
  const recipes = useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  const groups = useVariantGroups();
  if (!filed.data || !recipes.data || !groups.data) {
    if (filed.isError || recipes.isError || groups.isError) return <Message kind="error">Couldn't load the book's recipes.</Message>;
    return <Message kind="status">{offline ? "This book's recipes aren't on this device. Showing them needs the server." : "Loading the book's recipes…"}</Message>;
  }
  const { recipeIds, variantGroupIds } = filed.data;
  const contents = bookContents(filed.data, recipes.data, groups.data);
  const outcome = <>
    {removal.isSuccess && <Message kind="status">{removal.variables.done}</Message>}
    {removal.isError && <Message kind="error">{removal.error.message}</Message>}
  </>;
  if (contents.groups.length + contents.grouped.length + contents.individual.length === 0) {
    // One of the saved reads may be older than the others.
    if (recipeIds.length + variantGroupIds.length > 0 && (filed.isFetching || recipes.isFetching || groups.isFetching)) return <Message kind="status">Loading the book's recipes…</Message>;
    return <>
      {outcome}
      <Message kind="empty" actions={<TextLink href="/recipes" onNavigate={navigate}>Choose a recipe</TextLink>}>
        No recipes in this book yet. Open a recipe or variant group in All recipes and use Add to recipe book.
      </Message>
    </>;
  }
  // Not in red and with no question: nothing is deleted, and it can be added back.
  const rowMenu = (item: Removal) => <Menu label={`More for ${item.name}`} icon={<MoreIcon />} actions={[
    { label: "Remove from this book", onSelect: () => removal.mutate(item), disabled: offline || removal.isPending },
  ]} />;
  // A variant that is here only through its group leaves with the group.
  const recipeActions = ({ id, name, variantGroup }: RecipeSummary) => recipeIds.includes(id) && rowMenu({
    name,
    remove: () => removeRecipeFromBook(book.id, id),
    done: variantGroup && variantGroupIds.includes(variantGroup.id)
      ? `${name} is no longer added on its own. It stays in this book through ${variantGroup.name}.`
      : `Removed ${name} from this book. It stays in All recipes.`,
  });
  return <>
    {outcome}
    <Library contents={contents} bookId={book.id} recipeActions={recipeActions}
      groupRow={(shown) => <GroupRow {...shown} bookId={book.id} emptyHint="Add recipes to it in All recipes." variantActions={recipeActions}
        actions={rowMenu({
          name: shown.group.name,
          remove: () => removeVariantGroupFromBook(book.id, shown.group.id),
          done: `Removed ${shown.group.name} from this book. It stays in All recipes.`,
        })} />} />
  </>;
}

function BookActions({ book }: { book: RecipeBookSummary }) {
  const [action, setAction] = useState<"rename" | "delete">();
  const { offline } = useOfflineStatus();
  const close = () => setAction(undefined);
  return <>
    <Menu label={`More for ${book.name}`} icon={<MoreIcon />} actions={[
      { label: "Rename", onSelect: () => setAction("rename"), disabled: offline },
      { label: "Delete", kind: "danger", onSelect: () => setAction("delete"), disabled: offline },
    ]} />
    {action === "rename" && <BookNameSheet title={`Rename ${book.name}`} name={book.name} action="Rename" onSave={(name) => renameRecipeBook(book.id, name)} onClose={close} />}
    {action === "delete" && <DeleteBookSheet book={book} onClose={close} />}
  </>;
}

function DeleteBookSheet({ book, onClose }: { book: RecipeBookSummary; onClose: () => void }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { offline } = useOfflineStatus();
  const remove = useMutation({
    mutationFn: () => deleteRecipeBook(book.id),
    onSuccess: () => {
      // In place of the deleted book's screen, so that Back doesn't reopen it.
      void navigate(recipeBooksPath, { replace: true });
      void queryClient.invalidateQueries({ queryKey: recipeBooksKey });
    },
  });
  return <DeletePopup title={`Delete ${book.name}?`} closeLabel="Close" deleteLabel="Delete book" cancelLabel="Cancel"
    onClose={onClose} onDelete={() => remove.mutate()} disabled={offline || remove.isPending}>
    <p>Its recipes and variant groups are kept in All recipes. This can't be undone.</p>
    {offline && <Message kind="status">Deleting needs the server.</Message>}
    {remove.isError && <Message kind="error">{remove.error.message}</Message>}
  </DeletePopup>;
}
