import type { components } from "../api/schema";
import { formatAmount } from "../numbers";
export type GroceryItem = components["schemas"]["GroceryItem"];
export type GroceryViewMode = "az" | "recipe" | "custom";
export type GroceryViewRow = { key: string; item: GroceryItem; provenance: string; amountLabel?: string };
export type GroceryViewGroup = { title?: string; rows: GroceryViewRow[] };
// What a hand-added item shows instead of its recipes, and its group's title in By recipe.
export const handAdded = "Added by hand";
const byName = (a:GroceryItem,b:GroceryItem) => a.name.localeCompare(b.name,undefined,{sensitivity:"base"}) || a.id-b.id;

// A row for each item, naming the recipes it came from, and their plans when the
// list holds more than one plan. A recipe added on its own has no plan.
function rowsFor(items: GroceryItem[]) {
 const multiplePlans = new Set(items.flatMap(item=>item.shares.map(s=>s.planName).filter(Boolean))).size>1;
 return function row(item:GroceryItem):GroceryViewRow {
  const recipes=[...new Set(item.shares.map(s=>s.recipeName))];
  const provenance=recipes.map(name=>{
   const plans=[...new Set(item.shares.filter(s=>s.recipeName===name).map(s=>s.planName).filter(Boolean))];
   return multiplePlans&&plans.length?`${name} (${plans.join(", ")})`:name;
  }).join(", ") || handAdded;
  return {key:String(item.id),item,provenance};
 };
}

// Cart order: the item checked last
// first; items with no check time, checked before times were kept, after them;
// equal times and items without one by name, then id.
// cartOrder compares anything with a name and a check time, such as a waiting add.
export type CartEntry = { name: string; checkedAt?: string };
const checkTime = (entry: CartEntry) => entry.checkedAt === undefined ? undefined : Date.parse(entry.checkedAt);
export function cartOrder(a: CartEntry, b: CartEntry) {
 const at = checkTime(a), bt = checkTime(b);
 if (at !== undefined && bt !== undefined && at !== bt) return bt - at;
 if (at !== undefined && bt === undefined) return -1;
 if (at === undefined && bt !== undefined) return 1;
 return a.name.localeCompare(b.name,undefined,{sensitivity:"base"});
}
const inCartOrder = (a: GroceryItem, b: GroceryItem) => cartOrder(a, b) || a.id - b.id;

// The cart's rows, in cart order whatever the view mode. inCart picks the items
// in the cart; it defaults to the checked ones.
export function buildCartRows(items: GroceryItem[], inCart: (item: GroceryItem) => boolean = item => item.checked): GroceryViewRow[] {
 return items.filter(inCart).sort(inCartOrder).map(rowsFor(items));
}

// The items of a view's groups, in the order they are shown.
export function viewItems(groups: GroceryViewGroup[]): GroceryItem[] {
 return groups.flatMap(group => group.rows.map(row => row.item));
}

// The items in their custom order, including checked ones and those moved to the cart.
export function customOrderItems(items: GroceryItem[]): GroceryItem[] {
 return viewItems(buildGroceryView(items, "custom"));
}

// Copied recipe names identify groups; source records are deliberately irrelevant.
export function buildGroceryView(items: GroceryItem[], mode: GroceryViewMode): GroceryViewGroup[] {
 const row = rowsFor(items);
 const ordered=[...items].sort(byName);
 if(mode!=="recipe") return [{rows:(mode==="custom"?[...items].sort((a,b)=>a.position-b.position||a.id-b.id):ordered).map(row)}];
 const groups=new Map<string,GroceryViewRow[]>();
 for(const item of ordered){
  const names=[...new Set(item.shares.map(s=>s.recipeName))];
  for(const name of names.length?names:[handAdded]){
   const entry=row(item);
   entry.key=JSON.stringify([name,item.id]);
   if(names.length && item.amount!==undefined){
    const share=item.shares.filter(s=>s.recipeName===name).reduce((sum,s)=>sum+s.amount,0);
    entry.amountLabel=`${formatAmount(share,item.unit)} of ${formatAmount(item.amount,item.unit)}`;
   }
   groups.set(name,[...(groups.get(name)??[]),entry]);
  }
 }
 return [...groups].sort(([a],[b])=>a===handAdded?-1:b===handAdded?1:a.localeCompare(b)).map(([title,rows])=>({title,rows}));
}
