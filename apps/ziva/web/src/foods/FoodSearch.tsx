import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { BarcodeIcon, Button, IconButton, List, ListSection, Message, PopupTop, Row, StatusPill, TextField } from "@marekbleschke/ui";
import { useState, type ReactNode } from "react";
import { problemMessage } from "../api/client";
import type { components } from "../api/schema";
import { formatMacro } from "../numbers";
import type { Food, FoodForm } from "./foodForm";
import { fetchFoods, foodSearchKey, searchFoods, type CatalogProduct } from "./foods";
import { resolveScan, type ScanResult } from "./foodScan";
import { findRecipes, intakeRecipesKey } from "../intake/intakeData";
import type { IntakeRecipe } from "../intake/recipeEntryForm";
import { matchedRows } from "../recipes/variantGroupData";
import { PickerGroup } from "../recipes/RecipePicker";
import { FoodSheet } from "./FoodSheet";
import { useOfflineStatus } from "../offline/offline";
import { ScanSheet } from "./ScanSheet";

type ApiProblem = components["schemas"]["ErrorModel"];

// catalogMissing says the Catalog was to be searched but is not installed.
type Found = { foods: Food[]; products: CatalogProduct[]; catalogMissing: boolean };

// Foods matching search, then Catalog products when withCatalog is set.
async function find(search: string, withCatalog: boolean): Promise<Found> {
  if (!withCatalog) return { foods: await fetchFoods(search), products: [], catalogMissing: false };
  const found = await searchFoods(search);
  return {
    foods: found.results.flatMap((result) => result.food ? [result.food] : []),
    products: found.results.flatMap((result) => result.product ? [result.product] : []),
    catalogMissing: !found.catalogInstalled,
  };
}

export type FoodSection = "foods" | "recipes" | "catalog";

const sectionNames: Record<FoodSection, string> = { foods: "Foods", recipes: "Recipes", catalog: "Catalog" };
const searchLabels: Record<FoodSection, string> = { foods: "Search foods", recipes: "Search recipes", catalog: "Search the Catalog" };

// Searches foods, recipes and the Catalog one at a time, as the user chooses.
type Sections = {
  open: FoodSection;
  onOpen: (section: FoodSection) => void;
  onPickRecipe: (recipe: IntakeRecipe) => void;
  // Above the foods until something is searched for.
  suggestions?: ReactNode;
};

// The one Food search: a search box with a scan button, which stay at the top
// of a popup, Foods, then Catalog products. onPick gets a picked or scanned
// food of mine, or the new food a barcode nobody has leads to. Given
// onPickProduct, the Catalog is searched too, and a picked or scanned product
// goes there as it is, for a save to copy later. Without it, as in the Food
// library, only Foods are searched, and a scanned product only starts a new
// food. Given sections, it finds my recipes too, and shows one kind at a time.
export function FoodSearch({ onPick, onPickProduct, sections }: { onPick: (food: Food) => void; onPickProduct?: (product: CatalogProduct) => void; sections?: Sections }) {
  const { offline } = useOfflineStatus();
  const [search, setSearch] = useState("");
  const section = sections?.open;
  const searched = search.trim();
  const showsFoods = section === undefined || section === "foods";
  // Foods search it too: it knows other names of the foods copied from it.
  const withCatalog = onPickProduct !== undefined;
  const showsCatalog = withCatalog && (section === undefined || section === "catalog");
  // The server searches the Catalog from two letters on.
  const tooShort = section === "catalog" && [...searched].length < 2;
  const found = useQuery({ queryKey: [...foodSearchKey(search), withCatalog ? "catalog" : "mine"], queryFn: () => find(search, withCatalog), placeholderData: keepPreviousData, enabled: section !== "recipes" });
  const recipes = useQuery({ queryKey: intakeRecipesKey(search), queryFn: () => findRecipes(search), placeholderData: keepPreviousData, enabled: section === "recipes" });
  const label = searchLabels[section ?? "foods"];
  const foods = found.data?.foods;
  const products = found.data?.products ?? [];
  const [scanning, setScanning] = useState(false);
  const [fresh, setFresh] = useState<{ seed: Partial<FoodForm>; note: string }>();
  const scan = useMutation<ScanResult, ApiProblem, string>({
    networkMode: "always",
    mutationFn: (code) => resolveScan(code, { catalog: withCatalog }),
    onSuccess: (result) => {
      if (result.kind === "product") onPickProduct?.(result.product);
      else if (result.kind === "food") onPick(result.food);
      else setFresh({ seed: result.seed, note: result.note });
    },
  });
  return <div className="shared-ui grid gap-3.5 text-ui-body text-ui-content">
    <PopupTop>
      <div className="flex items-center gap-1">
        <div className="min-w-0 flex-1"><TextField type="search" label={label} placeholder={label} hideLabel value={search} onChange={setSearch} /></div>
        <IconButton label="Scan barcode" icon={<BarcodeIcon size="large" />} disabled={offline || scan.isPending} onClick={() => { scan.reset(); setScanning(true); }} />
      </div>
      {sections && <div role="group" aria-label="Search in" className="grid grid-cols-3 gap-2">
        {(["foods", "recipes", "catalog"] as const).map((id) => <Button key={id} isPressed={id === section} onClick={() => sections.onOpen(id)}>{sectionNames[id]}</Button>)}
      </div>}
      {scan.isPending && <Message kind="status">Looking up the barcode…</Message>}
      {scan.isError && <Message kind="error">{problemMessage(scan.error, "Couldn't look up the barcode.")}</Message>}
    </PopupTop>
    {section !== "recipes" && !tooShort && <>
      {showsCatalog && found.data?.catalogMissing && <Message kind="status">No Catalog is installed, so search covers only your foods.</Message>}
      {found.isPending && <Message kind="status">Loading foods…</Message>}
      {found.isError && <Message kind="error">{offline ? "Foods need the server. Try again when you're online." : "Couldn't load the foods."}</Message>}
    </>}
    {showsFoods && <>
      {!searched && sections?.suggestions}
      {foods?.length === 0 && <Message kind="empty">{searched ? "No foods match." : "No foods yet."}</Message>}
      {foods && foods.length > 0 && <FoodHits titled={sections !== undefined} foods={foods} onPick={onPick} />}
    </>}
    {section === "recipes" && <>
      {recipes.isPending && <Message kind="status">Loading recipes…</Message>}
      {recipes.isError && <Message kind="error">Couldn't load the recipes.</Message>}
      {recipes.data?.length === 0 && <Message kind="empty">{searched ? "No recipes match." : "No recipes yet."}</Message>}
      {sections && recipes.data && recipes.data.length > 0 && <RecipeHits key={searched} recipes={recipes.data} onPick={sections.onPickRecipe} />}
    </>}
    {tooShort && <Message kind="empty">Type at least two letters to search the Catalog.</Message>}
    {section === "catalog" && !tooShort && found.data && !found.data.catalogMissing && products.length === 0 && (found.isPlaceholderData
      ? <Message kind="status">Searching the Catalog…</Message>
      : <Message kind="empty">{foods?.length ? "Nothing else matches. What you already have is under Foods." : "No products match."}</Message>)}
    {showsCatalog && !tooShort && products.length > 0 && <ListSection title="From the Catalog" notes="Saving adds the one you pick to your foods.">
      <List label="Catalog products">
        {products.map((product) => {
          const detail = [product.brand, `${formatMacro(product.macros.calories)} kcal per 100 ${product.basis}`, product.servingSize].filter(Boolean).join(" · ");
          return <Row key={product.key} name={product.name} openDisabled={offline} onOpen={() => onPickProduct(product)}
            detail={product.basic ? <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <StatusPill kind="ok">Basic food</StatusPill>
              <span>{detail}</span>
            </div> : detail} />;
        })}
      </List>
    </ListSection>}
    {scanning && <ScanSheet onClose={() => setScanning(false)} onCode={(code) => { setScanning(false); scan.mutate(code); }} />}
    {fresh && <FoodSheet key={fresh.seed.barcode} seed={fresh.seed} note={fresh.note} onSaved={onPick} onClose={() => setFresh(undefined)} />}
  </div>;
}

// The foods of mine that were found, under a title when other lists are near.
function FoodHits({ titled, foods, onPick }: { titled: boolean; foods: Food[]; onPick: (food: Food) => void }) {
  const list = <List label="Foods">
    {foods.map((food) => <Row key={food.id} name={food.name} onOpen={() => onPick(food)}
      detail={[
        `${formatMacro(food.macros.calories)} kcal per 100 ${food.basis}`,
        food.portions.map(({ name }) => name).join(", "),
        food.fromCatalog && "from the Catalog",
      ].filter(Boolean).join(" · ")} />)}
  </List>;
  return titled ? <ListSection title="Your foods">{list}</ListSection> : list;
}

// A variant group opens on variants whose own name matched. Manual choices
// last until the search changes.
function RecipeHits({ recipes, onPick }: { recipes: IntakeRecipe[]; onPick: (recipe: IntakeRecipe) => void }) {
  const [toggled, setToggled] = useState<ReadonlyMap<number, boolean>>(new Map());
  const rows = matchedRows(recipes.map((recipe) => ({ recipe, ownName: recipe.ownName })));
  return <List label="Recipes">
    {rows.map((row) => {
      if (row.kind === "recipe") {
        const { recipe } = row;
        return <Row key={`recipe ${recipe.id}`} name={recipe.name} onOpen={() => onPick(recipe)}
          detail={recipe.macros ? `${formatMacro(recipe.macros.calories)} kcal per serving` : "Unknown macros"} />;
      }
      return <PickerGroup key={`group ${row.group.id}`} row={row} open={toggled.get(row.group.id) ?? row.open}
        onToggle={(open) => setToggled(new Map(toggled).set(row.group.id, open))} onPick={onPick} />;
    })}
  </List>;
}
