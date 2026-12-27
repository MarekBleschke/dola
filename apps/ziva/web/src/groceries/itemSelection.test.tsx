// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { expect, it } from "vitest";
import { useItemSelection } from "./itemSelection";

it("toggles items that can be selected and ignores the rest", () => {
  const { result } = renderHook(() => useItemSelection([1, 2, 3]));
  act(() => { result.current.toggle(3); result.current.toggle(1); result.current.toggle(9); });
  expect([...result.current.selected].sort()).toEqual([1, 3]);
  act(() => result.current.toggle(3));
  expect([...result.current.selected]).toEqual([1]);
  act(() => result.current.clear());
  expect(result.current.selected.size).toBe(0);
});

it("drops an item that can no longer be selected, and it stays out when it comes back", () => {
  const { result, rerender } = renderHook(({ selectable }) => useItemSelection(selectable), { initialProps: { selectable: [1, 2, 3] } });
  act(() => { result.current.toggle(1); result.current.toggle(2); });
  // 2 is removed or checked on another device.
  rerender({ selectable: [1, 3] });
  expect([...result.current.selected]).toEqual([1]);
  rerender({ selectable: [1, 2, 3] });
  expect([...result.current.selected]).toEqual([1]);
});
