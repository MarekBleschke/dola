// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import { useGroceryDeviceState } from "./groceryDeviceState";

beforeEach(() => localStorage.clear());

it("keeps the saved view and cart moves when another route opens a list", () => {
  localStorage.setItem("grocery-view-mode", "recipe");
  localStorage.setItem("grocery-cart-moves", JSON.stringify({ 7: [11], 8: [22] }));
  const first = renderHook(() => useGroceryDeviceState(7));
  expect(first.result.current.viewMode).toBe("recipe");
  expect([...first.result.current.moved]).toEqual([11]);
  act(() => {
    first.result.current.setViewMode("custom");
    first.result.current.saveMoved([11, 12]);
  });
  first.unmount();
  const reopened = renderHook(() => useGroceryDeviceState(7));
  expect(reopened.result.current.viewMode).toBe("custom");
  expect([...reopened.result.current.moved]).toEqual([11, 12]);
  const otherList = renderHook(() => useGroceryDeviceState(8));
  expect([...otherList.result.current.moved]).toEqual([22]);
});
