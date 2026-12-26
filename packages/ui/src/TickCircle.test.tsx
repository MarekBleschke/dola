import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { expect, test } from "vitest";
import { TickCircle } from "./Checkbox";

function CartItem() {
  const [checked, setChecked] = useState(false);
  return <TickCircle label="Bread in the cart" checked={checked} onChange={setChecked} />;
}

test("a tick circle toggles when clicked", () => {
  render(<CartItem />);
  const tick = screen.getByRole("checkbox", { name: "Bread in the cart" });
  expect(tick).not.toBeChecked();
  fireEvent.click(tick);
  expect(tick).toBeChecked();
  fireEvent.click(tick);
  expect(tick).not.toBeChecked();
});
