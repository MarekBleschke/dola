// The parts of recipe books that other screens use too.
import { Button, Message, Popup, TextField, TextLink } from "@marekbleschke/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { useNavigate } from "react-router";
import { isApiError } from "../api/errors";
import { useOfflineStatus } from "../offline/offline";
import { useReloadHold } from "../useReloadHold";
import { fetchRecipeBooks, recipeBookPath, recipeBooksKey, type RecipeBook } from "./recipeBookData";

export function useRecipeBooks() {
  return useQuery({ queryKey: recipeBooksKey, queryFn: fetchRecipeBooks });
}

// One book out of the list, and whether there is none with that id. A saved
// list may be older than the book, so only a fresh one says it's missing.
export function useRecipeBook(id: number) {
  const { data, isError, isSuccess, isFetching } = useRecipeBooks();
  const book = data?.find((candidate) => candidate.id === id);
  return { book, isError, missing: !book && isSuccess && !isFetching };
}

// The way back to the book a recipe was opened from. name is undefined until
// the book is read.
export function BackToBook({ id, name = "recipe book" }: { id: number; name?: string }) {
  const navigate = useNavigate();
  return <div><TextLink href={recipeBookPath(id)} onNavigate={navigate}>{`Back to ${name}`}</TextLink></div>;
}

// Names a book, new or renamed. A name refused by the server, blank ones
// included, stays in the popup with the reason. onSaved learns the saved book.
export function BookNameSheet({ title, name = "", action, onSave, onSaved, onClose }: { title: string; name?: string; action: string; onSave: (name: string) => Promise<RecipeBook>; onSaved?: (book: RecipeBook) => void; onClose: () => void }) {
  const field = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [typed, setTyped] = useState(name);
  const { offline } = useOfflineStatus();
  const save = useMutation({
    mutationFn: () => onSave(typed.trim()),
    onSuccess: async (book) => {
      await queryClient.invalidateQueries({ queryKey: recipeBooksKey });
      onSaved?.(book);
      onClose();
    },
  });
  useReloadHold(typed !== name || save.isPending);
  const disabled = offline || save.isPending;
  const refused = isApiError(save.error, 409) || isApiError(save.error, 422);
  return <Popup title={title} closeLabel="Close" onClose={onClose} initialFocus={field}
    onSubmit={() => { if (!disabled) save.mutate(); }}
    actions={<><Button type="submit" kind="main" disabled={disabled}>{action}</Button><Button onClick={onClose}>Cancel</Button></>}>
    <TextField ref={field} label="Book name" value={typed} onChange={setTyped} disabled={disabled} error={refused ? save.error?.message : undefined} />
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {save.isError && !refused && <Message kind="error">{save.error.message}</Message>}
  </Popup>;
}
