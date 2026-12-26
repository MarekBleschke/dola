import { NavigationLink } from "@marekbleschke/ui";
import { useLocation, useNavigate } from "react-router";
import { recipeBooksPath } from "./recipeBookData";

// The two views of Recipes. A book's own screen belongs to Recipe books, whose
// link is its way back.
export function RecipeViews({ current }: { current: "recipes" | "books" }) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  // The link of the current screen adds no step to the browser's history.
  const open = (href: string) => void navigate(href, { replace: href === pathname });
  return <nav aria-label="Recipe views" className="grid grid-cols-2 gap-1">
    <NavigationLink href="/recipes" current={current === "recipes"} onNavigate={open}>All recipes</NavigationLink>
    <NavigationLink href={recipeBooksPath} current={current === "books"} onNavigate={open}>Recipe books</NavigationLink>
  </nav>;
}
