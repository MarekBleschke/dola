import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Food } from "./foodForm";
import { findScannedBarcode, type CatalogProduct, type FoodBarcode } from "./foods";
import { resolveScan } from "./foodScan";

vi.mock("./foods", () => ({ findScannedBarcode: vi.fn() }));

const oats: Food = { id: 3, revision: 1, name: "Płatki", basis: "g", macros: { calories: 372, protein: 13.5, carbs: 58.7, fat: 7 }, barcode: "05900259000002", portions: [] };
const gouda: CatalogProduct = { key: "off:5901234123457", name: "Ser żółty Gouda", foodName: "Ser żółty Gouda (Mlekovita)", brand: "Mlekovita", basis: "g", macros: { calories: 350, protein: 26, carbs: 1, fat: 27 }, barcode: "05901234123457", portions: [] };

function found(body: Partial<FoodBarcode>) {
  vi.mocked(findScannedBarcode).mockResolvedValue({ barcode: "05900259000002", source: "none", ...body });
}

beforeEach(() => vi.resetAllMocks());

describe("resolveScan", () => {
  it("opens the Food that has the barcode", async () => {
    found({ source: "food", food: oats });

    expect(await resolveScan("5900259000002")).toEqual({ kind: "food", food: oats });
    expect(await resolveScan("5900259000002", { catalog: false })).toEqual({ kind: "food", food: oats });
  });

  it("keeps a whole Catalog product as it is, for something saved later to copy", async () => {
    found({ barcode: gouda.barcode, source: "catalog", product: gouda });

    expect(await resolveScan("5901234123457")).toEqual({ kind: "product", product: gouda });
  });

  it("opens a new food with the barcode filled in when nobody knows it", async () => {
    found({ barcode: "05900000000099", source: "none" });

    expect(await resolveScan("5900000000099")).toEqual({
      kind: "new", seed: { barcode: "05900000000099" }, note: "No food or Catalog product has the barcode 05900000000099. Enter the food by hand.",
    });
  });

  it("opens a new food with the name and barcode when the Catalog lacks some macros", async () => {
    found({ barcode: "05900000000028", source: "catalog", product: { ...gouda, key: "off:5900000000028", name: "Ser żółty plastry", foodName: "Ser żółty plastry (Mlekovita)", barcode: "05900000000028", incomplete: true } });

    expect(await resolveScan("5900000000028")).toEqual({
      kind: "new", seed: { barcode: "05900000000028", name: "Ser żółty plastry (Mlekovita)" },
      note: "The Catalog lacks some of this product's macros. Enter them from the package.",
    });
  });

  describe("without the Catalog, as in the Food library", () => {
    it("opens a new food with a Catalog product's name and barcode, copying nothing", async () => {
      found({ barcode: gouda.barcode, source: "catalog", product: gouda });

      expect(await resolveScan("5901234123457", { catalog: false })).toEqual({
        kind: "new", seed: { barcode: "05901234123457", name: "Ser żółty Gouda (Mlekovita)" },
        note: "None of your foods has the barcode 05901234123457. Enter the food from the package.",
      });
    });

    it("opens a new food with the barcode filled in when no Food has it", async () => {
      found({ barcode: "05900000000099", source: "none" });

      expect(await resolveScan("5900000000099", { catalog: false })).toEqual({
        kind: "new", seed: { barcode: "05900000000099" }, note: "None of your foods has the barcode 05900000000099. Enter the food from the package.",
      });
    });
  });
});
