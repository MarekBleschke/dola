import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { InlineDelete, TrashIcon } from ".";

function setUp() {
  const onDelete = vi.fn();
  render(<InlineDelete label="Delete: Rent" icon={<TrashIcon />} question="Delete?" confirmLabel="Yes, delete Rent" cancelLabel="Keep Rent" onDelete={onDelete} />);
  fireEvent.click(screen.getByRole("button", { name: "Delete: Rent" }));
  return onDelete;
}

it("asks on the spot, with the focus on the answer that changes nothing", () => {
  const onDelete = setUp();
  expect(screen.getByRole("group", { name: "Delete?" })).toBeVisible();
  expect(screen.getAllByRole("button").map((button) => button.getAttribute("aria-label"))).toEqual(["Yes, delete Rent", "Keep Rent"]);
  expect(screen.getByRole("button", { name: "Keep Rent" })).toHaveFocus();
  expect(onDelete).not.toHaveBeenCalled();
});

it("the check deletes", () => {
  const onDelete = setUp();
  fireEvent.click(screen.getByRole("button", { name: "Yes, delete Rent" }));
  expect(onDelete).toHaveBeenCalledOnce();
  expect(screen.queryByRole("group")).toBeNull();
});

it("the × keeps the item and puts the focus back", () => {
  const onDelete = setUp();
  fireEvent.click(screen.getByRole("button", { name: "Keep Rent" }));
  expect(onDelete).not.toHaveBeenCalled();
  expect(screen.getByRole("button", { name: "Delete: Rent" })).toHaveFocus();
});

it("Escape keeps the item, and keeps the key from a popup around it", () => {
  const onDelete = setUp();
  expect(fireEvent.keyDown(screen.getByRole("button", { name: "Keep Rent" }), { key: "Escape" })).toBe(false);
  expect(onDelete).not.toHaveBeenCalled();
  expect(screen.getByRole("button", { name: "Delete: Rent" })).toHaveFocus();
});

it("without an icon, the button shows its label", () => {
  render(<InlineDelete label="Delete" question="Delete?" confirmLabel="Yes" cancelLabel="No" onDelete={vi.fn()} disabled />);
  expect(screen.getByRole("button", { name: "Delete" })).toHaveTextContent("Delete");
  expect(screen.getByRole("button", { name: "Delete" })).toBeDisabled();
});
