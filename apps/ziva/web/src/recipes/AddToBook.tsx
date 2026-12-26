import { Button, List, Message, PlusIcon, Popup, Row } from "@marekbleschke/ui";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useOfflineStatus } from "../offline/offline";
import { createRecipeBook, recipeBooksKey, type RecipeBook } from "./recipeBookData";
import { BookNameSheet, useRecipeBooks } from "./RecipeBookParts";

// Picks the recipe book to file something in, or creates one for it. file does
// the filing, and onFiled learns the book once it is done.
export function AddToBookSheet({ file, onFiled, onClose }: { file: (bookId: number) => Promise<unknown>; onFiled: (book: RecipeBook) => void; onClose: () => void }) {
  const [creating, setCreating] = useState(false);
  const queryClient = useQueryClient();
  const { offline } = useOfflineStatus();
  const books = useRecipeBooks();
  const add = useMutation({
    mutationFn: (book: RecipeBook) => file(book.id),
    onSuccess: async (_, book) => {
      await queryClient.invalidateQueries({ queryKey: recipeBooksKey });
      onFiled(book);
      onClose();
    },
    // A book deleted elsewhere drops out of the choice.
    onError: () => void queryClient.invalidateQueries({ queryKey: recipeBooksKey }),
  });
  const disabled = offline || add.isPending;
  return <Popup title="Add to recipe book" closeLabel="Close" onClose={onClose}
    actions={<><Button icon={<PlusIcon size="small" />} disabled={disabled} onClick={() => setCreating(true)}>New book</Button><Button onClick={onClose}>Cancel</Button></>}>
    {books.isPending && <Message kind="status">Loading recipe books…</Message>}
    {books.isError && <Message kind="error">Couldn't load the recipe books.</Message>}
    {books.data?.length === 0 && <Message kind="empty">No recipe books yet. Create the first one.</Message>}
    {books.data && books.data.length > 0 && <List label="Recipe books">
      {books.data.map((book) => <Row key={book.id} name={book.name} openDisabled={disabled} onOpen={() => add.mutate(book)} />)}
    </List>}
    {offline && <Message kind="status">Editing needs the server.</Message>}
    {add.isError && <Message kind="error">{add.error.message}</Message>}
    {/* The new book is made first, so if filing in it then fails, it is there to pick. */}
    {creating && <BookNameSheet title="New recipe book" action="Create book" onSave={createRecipeBook} onSaved={(book) => add.mutate(book)} onClose={() => setCreating(false)} />}
  </Popup>;
}
