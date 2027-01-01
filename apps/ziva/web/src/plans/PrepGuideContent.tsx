import { Button, List, Message, Row, SortableList, SortableRow, StatusPill } from "@marekbleschke/ui";
import { useState, type ReactNode } from "react";
import Markdown from "react-markdown";
import type { components } from "../api/schema";
import { formatAmount, formatServings } from "../numbers";
import { inCookOrder } from "./cookOrder";
import type { Plan } from "./planData";
import { changePlan, type PlanChange } from "./planEdits";
import { sortTexts } from "./sortTexts";

type PlanView = components["schemas"]["PlanView"];
type GuideRecipe = PlanView["guide"]["recipes"][number];
type Warning = PlanView["warnings"][number];

// What lets the guide's rows be dragged into another cook order. Without it the guide
// is read-only, as it is on its own page and in the device's saved copy.
export type GuideEditing = { plan: Plan; onChange: (change: PlanChange) => Promise<Plan | null>; disabled: boolean };

function Warnings({ label, warnings }: { label: string; warnings: Warning[] }) {
  if (!warnings.length) return null;
  return <ul aria-label={label} role="list" className="grid gap-1">
    {warnings.map((warning, index) => <li key={index}><StatusPill kind="caution">{warning.message}</StatusPill></li>)}
  </ul>;
}

function servingsText(servings: number) {
  return `${formatServings(servings)} ${servings === 1 ? "serving" : "servings"}`;
}

function RecipeInstructions({ recipe, warnings }: { recipe: GuideRecipe; warnings: Warning[] }) {
  const [showIngredients, setShowIngredients] = useState(false);
  return <div className="grid gap-3 py-2">
    <Warnings label={`Warnings for ${recipe.name}`} warnings={warnings} />
    <div><Button isPressed={showIngredients} onClick={() => setShowIngredients(!showIngredients)}>
      Ingredients for {servingsText(recipe.totalServings)}
    </Button></div>
    {showIngredients && <ul aria-label={`Ingredients for ${recipe.name}`} role="list" className="grid gap-1">
      {recipe.ingredients.map((ingredient, index) => <li key={index}>{formatAmount(ingredient.amount, ingredient.unit)} {ingredient.name}</li>)}
    </ul>}
    <div className="markdown text-ui-body text-ui-content"><Markdown>{recipe.description}</Markdown></div>
  </div>;
}

// The read-only prep guide, on the plan page and on its own. On the plan page it also
// sets the cook order: its rows are dragged into the order the recipes are cooked in.
export function PrepGuideContent({ view, editing }: { view: PlanView; editing?: GuideEditing }) {
  const [open, setOpen] = useState<number | null>(null);
  const shown = editing ? inCookOrder(view.guide.recipes, editing.plan.cookOrder) : view.guide.recipes;
  const byId = new Map(shown.map(recipe => [recipe.recipeId, recipe]));

  function recipeRow(recipe: GuideRecipe): { name: string; isExpanded: boolean; onOpen: () => void; detail: ReactNode; notes: ReactNode } {
    const expanded = open === recipe.recipeId;
    return {
      name: `${recipe.number}. ${recipe.name}`,
      isExpanded: expanded,
      onOpen: () => setOpen(expanded ? null : recipe.recipeId),
      detail: <>{servingsText(recipe.totalServings)}{recipe.leftovers && <> <StatusPill kind="caution">Leftovers</StatusPill></>}</>,
      notes: expanded && <RecipeInstructions recipe={recipe} warnings={view.warnings.filter(warning => warning.location.recipeId === recipe.recipeId)} />,
    };
  }

  function reorder(ids: number[]) {
    if (!editing || editing.disabled) return;
    void editing.onChange(changePlan(latest => ({ ...latest, cookOrder: ids })));
  }

  return <div className="grid gap-3">
    <Warnings label="Plan warnings" warnings={view.warnings.filter(warning => warning.location.recipeId === undefined)} />
    {shown.length === 0 ? <Message kind="empty">No recipes in this plan.</Message> : editing
      ? <SortableList label="Recipes in cook order" ids={shown.map(recipe => recipe.recipeId)} disabled={editing.disabled}
          onReorder={reorder} onLift={() => setOpen(null)} texts={sortTexts("recipe", id => byId.get(id)?.name ?? "Recipe")}>
          {shown.map(recipe => <SortableRow key={recipe.recipeId} id={recipe.recipeId} gripLabel={`Move ${recipe.name}`} {...recipeRow(recipe)} />)}
        </SortableList>
      : <List label="Recipes in cook order">
          {shown.map(recipe => <Row key={recipe.recipeId} {...recipeRow(recipe)} />)}
        </List>}
  </div>;
}
