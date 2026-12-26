import type { QueryClient } from "@tanstack/react-query";
import { recipeBooksKey } from "./recipeBookData";
import { recipesKey } from "./recipeList";

// Reads the library again after its recipes or their variant groups changed.
// Recipe books go with it, as what they contain and count follows from both.
export async function refreshLibrary(queryClient: QueryClient) {
  await Promise.all([recipesKey, recipeBooksKey].map((queryKey) => queryClient.invalidateQueries({ queryKey })));
}
