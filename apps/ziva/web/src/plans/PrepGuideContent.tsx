import { Button, List, Message, Row, StatusPill } from "@marekbleschke/ui";
import { useState } from "react";
import Markdown from "react-markdown";
import type { components } from "../api/schema";
import { formatAmount, formatServings } from "../numbers";

type PlanView = components["schemas"]["PlanView"];
type GuideRecipe = PlanView["guide"]["recipes"][number];
type Warning = PlanView["warnings"][number];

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

// The read-only prep guide, on the plan page and on its own.
export function PrepGuideContent({ view }: { view: PlanView }) {
  const [open, setOpen] = useState<number | null>(null);
  return <div className="grid gap-3">
    <Warnings label="Plan warnings" warnings={view.warnings.filter(warning => warning.location.recipeId === undefined)} />
    {view.guide.recipes.length === 0 ? <Message kind="empty">No recipes in this plan.</Message> :
      <List label="Recipes in cook order">{view.guide.recipes.map(recipe => {
        const expanded = open === recipe.recipeId;
        return <Row key={recipe.recipeId} name={`${recipe.number}. ${recipe.name}`} isExpanded={expanded}
          onOpen={() => setOpen(expanded ? null : recipe.recipeId)}
          detail={<>{servingsText(recipe.totalServings)}{recipe.leftovers && <> <StatusPill kind="caution">Leftovers</StatusPill></>}</>}
          notes={expanded && <RecipeInstructions recipe={recipe} warnings={view.warnings.filter(warning => warning.location.recipeId === recipe.recipeId)} />} />;
      })}</List>}
  </div>;
}
