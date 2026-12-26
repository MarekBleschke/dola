import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { expect, it, vi } from "vitest";
import { EditableValue, type NumberFormat } from ".";
import { englishAmount, polishAmount } from "../catalogue/formats";

// The app's own rules and words.
const check = (value: number | null | undefined) => value === undefined ? "Enter an amount, such as 12" : value === null ? "Enter an amount" : undefined;

function setUp({ format = englishAmount, start = 1200 as number | null, unit = undefined as string | undefined } = {}) {
  const onSave = vi.fn();
  function Example({ numbers }: { numbers: NumberFormat }) {
    const [value, setValue] = useState(start);
    return <EditableValue label="Rent" value={value} format={numbers} unit={unit} check={check} onSave={(next) => { setValue(next); onSave(next); }} />;
  }
  render(<Example numbers={format} />);
  return onSave;
}
const text = () => screen.getByRole("button");
const field = () => screen.getByRole("textbox", { name: "Rent" });
function edit(typed: string) {
  fireEvent.click(text());
  fireEvent.change(field(), { target: { value: typed } });
}

it("reads as text, and a tap opens the field with focus", () => {
  setUp({ unit: "zł" });
  expect(text()).toHaveAccessibleName("Rent 1,200.00 zł");
  expect(screen.queryByRole("textbox")).toBeNull();
  fireEvent.click(text());
  expect(field()).toHaveFocus();
  expect(field()).toHaveValue("1,200.00");
  expect(field()).toHaveAccessibleDescription("zł");
});

it("shows a dash, without the unit, for a missing value", () => {
  setUp({ start: null, unit: "zł" });
  expect(text()).toHaveTextContent(/^Rent –$/);
});

it.each([
  ["Polish", polishAmount, "2500,5", "2 500,50"],
  ["English", englishAmount, "2,500.5", "2,500.50"],
])("Enter saves a %s amount once and puts the focus back", (_, format, typed, shown) => {
  const onSave = setUp({ format });
  edit(typed);
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(onSave).toHaveBeenCalledExactlyOnceWith(2500.5);
  expect(text().textContent).toBe(`Rent ${shown}`);
  expect(text()).toHaveFocus();
});

it("leaving the field saves, and leaves the focus where it went", () => {
  const onSave = setUp();
  edit("80");
  fireEvent.blur(field());
  expect(onSave).toHaveBeenCalledExactlyOnceWith(80);
  expect(text()).not.toHaveFocus();
});

it("saves nothing when the value is the same", () => {
  const onSave = setUp();
  edit("1200");
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(onSave).not.toHaveBeenCalled();
  expect(text()).toHaveTextContent("1,200.00");
});

it("Escape undoes the edit and keeps the key from a popup around it", () => {
  const onSave = setUp();
  edit("80");
  expect(fireEvent.keyDown(field(), { key: "Escape" })).toBe(false);
  expect(onSave).not.toHaveBeenCalled();
  expect(text()).toHaveTextContent("1,200.00");
  expect(text()).toHaveFocus();
});

it.each(["Enter", "leaving"])("a wrong value keeps the field open with its error after %s, until it is corrected", (how) => {
  const onSave = setUp();
  const finish = () => how === "Enter" ? fireEvent.keyDown(field(), { key: "Enter" }) : fireEvent.blur(field());
  edit("12,,x");
  expect(field()).toBeValid();
  finish();
  expect(onSave).not.toHaveBeenCalled();
  expect(field()).toHaveValue("12,,x");
  expect(field()).toBeInvalid();
  expect(field()).toHaveAccessibleDescription("Enter an amount, such as 12");
  fireEvent.change(field(), { target: { value: "12" } });
  expect(field()).toBeValid();
  finish();
  expect(onSave).toHaveBeenCalledExactlyOnceWith(12);
});

it.each([[33.333, "33.33"], [null, ""]])("leaving %s untouched neither saves nor checks it", (start, text_) => {
  const onSave = setUp({ start });
  fireEvent.click(text());
  expect(field()).toHaveValue(text_);
  fireEvent.blur(field());
  expect(onSave).not.toHaveBeenCalled();
  expect(screen.queryByRole("textbox")).toBeNull();
});

it("Enter doesn't submit the form around it", () => {
  render(<EditableValue label="Rent" value={1} format={englishAmount} check={check} onSave={vi.fn()} />);
  fireEvent.click(text());
  expect(fireEvent.keyDown(field(), { key: "Enter" })).toBe(false);
});

it("never saves a text that can't be read, even when the check misses it", () => {
  const onSave = vi.fn();
  render(<EditableValue label="Rent" value={1} format={englishAmount} check={() => undefined} onSave={onSave} />);
  edit("x");
  fireEvent.blur(field());
  expect(onSave).not.toHaveBeenCalled();
  expect(field()).toBeInvalid();
});

it("a disabled value doesn't open, and says so", () => {
  render(<EditableValue label="Rent" value={1} format={englishAmount} check={check} onSave={vi.fn()} disabled />);
  expect(text()).toHaveAttribute("aria-disabled", "true");
  fireEvent.click(text());
  expect(screen.queryByRole("textbox")).toBeNull();
});

it("keeps the focus after Enter while the app switches values off to save", () => {
  function Saving() {
    const [saved, setSaved] = useState(1);
    return <EditableValue label="Rent" value={saved} format={englishAmount} check={check} onSave={(next) => setSaved(next ?? 0)} disabled={saved !== 1} />;
  }
  render(<Saving />);
  edit("80");
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(text()).toHaveAttribute("aria-disabled", "true");
  expect(text()).toHaveFocus();
});

it("a field that is open stays open, with its text, when values are switched off", () => {
  const onSave = vi.fn();
  const value = (disabled: boolean) => <EditableValue label="Rent" value={1} format={englishAmount} check={check} onSave={onSave} disabled={disabled} />;
  const { rerender } = render(value(false));
  edit("80");
  rerender(value(true));
  expect(field()).toHaveValue("80");
  fireEvent.blur(field());
  expect(onSave).toHaveBeenCalledExactlyOnceWith(80);
});

it("a field opened before a newer value came in saves only what was changed in it", () => {
  const onSave = vi.fn();
  const value = (amount: number) => <EditableValue label="Rent" value={amount} format={englishAmount} check={check} onSave={onSave} />;
  const { rerender } = render(value(1));
  fireEvent.click(text());
  rerender(value(7));
  fireEvent.blur(field());
  expect(onSave).not.toHaveBeenCalled();
  expect(text()).toHaveTextContent("7.00");

  // Typing the same number again changes nothing either.
  rerender(value(1));
  edit("1");
  rerender(value(7));
  fireEvent.keyDown(field(), { key: "Enter" });
  expect(onSave).not.toHaveBeenCalled();

  rerender(value(1));
  edit("2");
  rerender(value(7));
  fireEvent.blur(field());
  expect(onSave).toHaveBeenCalledExactlyOnceWith(2);
});

it("leaving the field with a press waits for its end, so that nothing moves under the pointer", () => {
  const onSave = setUp();
  edit("80");
  fireEvent.mouseDown(document.body);
  fireEvent.blur(field());
  expect(field()).toHaveValue("80");
  expect(onSave).not.toHaveBeenCalled();
  fireEvent.mouseUp(document.body);
  expect(onSave).toHaveBeenCalledExactlyOnceWith(80);
  expect(text()).toHaveTextContent("80.00");

  edit("x");
  fireEvent.mouseDown(document.body);
  fireEvent.blur(field());
  expect(field()).toBeValid();
  fireEvent.mouseUp(document.body);
  expect(field()).toBeInvalid();
});

it.each(["dragEnd", "contextMenu"] as const)("a press that ends in %s leaves the field too", (end) => {
  const onSave = setUp();
  edit("80");
  fireEvent.mouseDown(document.body);
  fireEvent.blur(field());
  fireEvent[end](document.body);
  expect(onSave).toHaveBeenCalledExactlyOnceWith(80);
});

it("says when its text is wrong, and when it no longer is", () => {
  const onWrong = vi.fn();
  const { unmount } = render(<EditableValue label="Rent" value={1} format={englishAmount} check={check} onSave={vi.fn()} onWrong={onWrong} />);
  edit("x");
  expect(onWrong).not.toHaveBeenCalled();
  fireEvent.blur(field());
  expect(onWrong.mock.calls).toEqual([[true]]);
  fireEvent.change(field(), { target: { value: "12" } });
  expect(onWrong.mock.calls).toEqual([[true], [false]]);
  fireEvent.change(field(), { target: { value: "12x" } });
  fireEvent.keyDown(field(), { key: "Escape" });
  expect(onWrong.mock.calls).toEqual([[true], [false], [true], [false]]);
  edit("x");
  fireEvent.blur(field());
  unmount();
  expect(onWrong.mock.calls.slice(4)).toEqual([[true], [false]]);
});
