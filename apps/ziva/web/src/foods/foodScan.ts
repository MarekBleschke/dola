import type { Food, FoodForm } from "./foodForm";
import { findScannedBarcode, type CatalogProduct } from "./foods";

// What a scanned barcode opens: a food, a Catalog product kept as it is, or a
// new food to fill in, with a note saying why.
export type ScanResult =
  | { kind: "food"; food: Food }
  | { kind: "product"; product: CatalogProduct }
  | { kind: "new"; seed: Partial<FoodForm>; note: string };

// Looks a barcode up in the Food library, then the Catalog, and otherwise asks for a
// new food with the barcode filled in. Nothing is copied: a whole Catalog
// product is kept as it is, for something saved later to copy. Without the
// Catalog, as in the Food library, a product only lends its name to the new
// food.
export async function resolveScan(code: string, { catalog = true } = {}): Promise<ScanResult> {
  const found = await findScannedBarcode(code);
  if (found.source === "food" && found.food) return { kind: "food", food: found.food };
  const product = found.source === "catalog" ? found.product : undefined;
  if (!catalog) {
    return { kind: "new", seed: { barcode: found.barcode, ...(product && { name: product.foodName }) }, note: `None of your foods has the barcode ${found.barcode}. Enter the food from the package.` };
  }
  if (product && !product.incomplete) return { kind: "product", product };
  if (product) return { kind: "new", seed: { barcode: found.barcode, name: product.foodName }, note: "The Catalog lacks some of this product's macros. Enter them from the package." };
  return { kind: "new", seed: { barcode: found.barcode }, note: `No food or Catalog product has the barcode ${found.barcode}. Enter the food by hand.` };
}
