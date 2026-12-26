import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { ValueButton } from ".";

it("says its label and value, and does what a tap asks for", () => {
  const onClick = vi.fn();
  render(<ValueButton label="Balance: Savings" value="£1,250.00" onClick={onClick} />);
  const button = screen.getByRole("button", { name: "Balance: Savings £1,250.00" });
  fireEvent.click(button, { detail: 1 });
  expect(onClick).toHaveBeenCalledOnce();
  expect(button).toHaveFocus();
});

it("shows a dash for a missing value, and keeps the focus while it is off", () => {
  const onClick = vi.fn();
  render(<ValueButton label="Balance" value={null} disabled onClick={onClick} />);
  const button = screen.getByRole("button");
  expect(button).toHaveTextContent(/^Balance –$/);
  button.focus();
  fireEvent.click(button);
  expect(onClick).not.toHaveBeenCalled();
  expect(button).toHaveFocus();
});
