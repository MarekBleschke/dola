import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { InlineConfirm, UndoIcon } from ".";

it("asks on the spot before it runs, and the × goes back without running", () => {
  const onConfirm = vi.fn();
  render(<InlineConfirm label="Undo: Lamp" icon={<UndoIcon />} question="Undo?" confirmLabel="Yes, undo Lamp" cancelLabel="Keep Lamp" onConfirm={onConfirm} />);
  fireEvent.click(screen.getByRole("button", { name: "Undo: Lamp" }));
  expect(screen.getByRole("group", { name: "Undo?" })).toBeVisible();
  expect(screen.getByRole("button", { name: "Keep Lamp" })).toHaveFocus();
  fireEvent.click(screen.getByRole("button", { name: "Keep Lamp" }));
  expect(onConfirm).not.toHaveBeenCalled();
  expect(screen.getByRole("button", { name: "Undo: Lamp" })).toHaveFocus();
  fireEvent.click(screen.getByRole("button", { name: "Undo: Lamp" }));
  fireEvent.click(screen.getByRole("button", { name: "Yes, undo Lamp" }));
  expect(onConfirm).toHaveBeenCalledOnce();
  expect(screen.queryByRole("group")).toBeNull();
});
