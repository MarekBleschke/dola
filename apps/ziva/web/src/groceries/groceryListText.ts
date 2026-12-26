import { formatAmount } from "../numbers";
import { buildCartRows, buildGroceryView, type GroceryItem, type GroceryViewMode, type GroceryViewRow } from "./groceryViews";

// On the device, the list as it shows it (shownGroceryList.ts): items with
// waiting changes applied, waiting adds among them, refused adds left out.
export type GroceryListTextInput = { name: string; items: GroceryItem[]; mode: GroceryViewMode };

function line(name: string, amount?: string, mark = "") {
  return `- ${mark}${name}${amount ? ` ${amount}` : ""}`;
}

// A row's amount as the app shows it: its recipe share in By recipe, otherwise
// the item's amount.
function amountOf({ item, amountLabel }: GroceryViewRow) {
  if (amountLabel) return amountLabel;
  return item.amount === undefined ? undefined : formatAmount(item.amount, item.unit);
}

// Whether there is anything to share or copy.
export function hasItems({ items }: GroceryListTextInput) {
  return items.length > 0;
}

// A grocery list as plain text: its name, the items to buy in the view mode
// shown on this device, then the checked items in cart order. Each section is
// separated by a blank line; the cart is left out when nothing is checked.
export function groceryListText({ name, items, mode }: GroceryListTextInput): string {
  const groups = buildGroceryView(items, mode).map(group => ({ title: group.title, lines: group.rows.filter(row => !row.item.checked).map(row => line(row.item.name, amountOf(row))) }));
  const sections = [[name]];
  for (const group of groups) {
    if (group.lines.length) sections.push([...(group.title ? [group.title] : []), ...group.lines]);
  }
  const cart = buildCartRows(items);
  if (cart.length) sections.push(["In the cart", ...cart.map(row => line(row.item.name, amountOf(row), "[x] "))]);
  return sections.map(section => section.join("\n")).join("\n\n");
}
