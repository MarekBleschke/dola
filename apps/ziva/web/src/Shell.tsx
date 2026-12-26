import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, matchPath, useLocation } from "react-router";
import { VersionLabel } from "./VersionLabel";
import { OfflineStrip } from "./offline/offline";
import { keepOfflineCopyOnceInUse } from "./offline/offlineCopy";
import { useGroceryLists } from "./groceries/groceryLists";
import { fetchRecipes, recipesKey } from "./recipes/recipeList";
import { fetchFoods, foodsKey } from "./foods/foods";

function WarmOfflineReads() {
  useGroceryLists();
  useQuery({ queryKey: recipesKey, queryFn: fetchRecipes });
  useQuery({ queryKey: [...foodsKey, ""], queryFn: () => fetchFoods() });
  return null;
}

export function Shell() {
  const { pathname } = useLocation();
  const warmOfflineReads = matchPath({ path: "/intake", end: false }, pathname) !== null;
  useEffect(keepOfflineCopyOnceInUse, []);
  return (
    <div className="min-h-dvh bg-surface pb-36">
      <header className="mx-auto max-w-3xl px-4 pt-4 sm:pt-6">
        <Link to="/intake" className="rounded text-xl font-semibold tracking-tight hover:text-muted focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ui-content">ziva</Link>
      </header>
      {warmOfflineReads && <WarmOfflineReads />}
      <Outlet />
      <footer className="mx-auto mt-10 max-w-3xl px-4"><VersionLabel /></footer>
      <OfflineStrip />
    </div>
  );
}
