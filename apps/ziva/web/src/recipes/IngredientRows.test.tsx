// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { IngredientRows } from "./IngredientRows";
import { fieldProblems, newRow } from "./recipeDraft";

const macros = { calories: 140, protein: 12.5, carbs: 0.7, fat: 9.7 };

function renderRows(problems: { location: string; message: string }[]) {
  const rows = [
    newRow({ amount: "1", unit: "pinch", name: "salt" }),
    newRow({ amount: "2", unit: "szt", name: "Jajko", custom: { macros } }),
  ];
  render(
    <QueryClientProvider client={new QueryClient()}>
      <IngredientRows rows={rows} problems={fieldProblems(problems, rows)} onChange={() => {}} onAdd={() => {}} />
    </QueryClientProvider>,
  );
}

function row(index: number) {
  const item = screen.getAllByRole("listitem")[index];
  if (!item) throw new Error(`no row ${index}`);
  return item;
}

test("a problem with a row's new food shows on that row", () => {
  renderRows([{ location: "ingredients[1].newFood.portion.amount", message: "Enter an amount above 0." }]);

  expect(within(row(1)).getByText("Enter an amount above 0.")).toBeTruthy();
  expect(within(row(0)).queryByText("Enter an amount above 0.")).toBeNull();
});

test("a row naming more than one food shows the problem on that row", () => {
  const message = "Choose one food: a food, a Catalog product or a new food, or Don't count.";
  renderRows([{ location: "ingredients[0].foodId", message }]);

  expect(within(row(0)).getByText(message)).toBeTruthy();
  expect(within(row(1)).queryByText(message)).toBeNull();
});
