import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { expect, it, vi } from "vitest";
import { Checkbox, ChipGroup, Dropdown, IconButton, MonthPicker, NumberField, PlusIcon, TextArea, TextField, type NumberFormat } from ".";
import { englishAmount, polishAmount } from "../catalogue/formats";

it("a text field reports what is typed", () => {
  const onChange = vi.fn();
  render(<><TextField label="Name" value="Rent" onChange={onChange} /><TextArea label="Notes" value="" onChange={onChange} /></>);
  fireEvent.change(screen.getByRole("textbox", { name: "Name" }), { target: { value: "Rent and bills" } });
  fireEvent.change(screen.getByRole("textbox", { name: "Notes" }), { target: { value: "Due\nMonday" } });
  expect(onChange.mock.calls).toEqual([["Rent and bills"], ["Due\nMonday"]]);
});

it("every field is described by its hint and its error", () => {
  const texts = { hint: "As on the bill", error: "Enter a value" };
  render(<>
    <TextField label="Name" value="" onChange={vi.fn()} {...texts} />
    <TextArea label="Notes" value="" onChange={vi.fn()} {...texts} />
    <NumberField label="Amount" value={null} format={englishAmount} onChange={vi.fn()} {...texts} />
    <Checkbox label="Paid" checked={false} onChange={vi.fn()} {...texts} />
    <Dropdown label="Category" value="home" onChange={vi.fn()} options={[{ value: "home", label: "Home" }]} {...texts} />
    <ChipGroup label="Months" values={[]} onChange={vi.fn()} options={[{ value: 1, label: "Jan" }]} {...texts} />
  </>);
  for (const field of [...screen.getAllByRole("textbox"), screen.getByRole("combobox", { name: "Category" }), ...screen.getAllByRole("checkbox")]) {
    expect(field).toBeInvalid();
    expect(field).toHaveAccessibleDescription("As on the bill Enter a value");
  }
});

it("a field without an error is valid", () => {
  render(<TextField label="Name" value="" onChange={vi.fn()} hint="As on the bill" />);
  expect(screen.getByRole("textbox")).toBeValid();
  expect(screen.getByRole("textbox")).toHaveAccessibleDescription("As on the bill");
});

it("a field can be marked as wrong without a text, when one message covers several", () => {
  render(<><NumberField label="January" value={null} format={englishAmount} onChange={vi.fn()} error /><TextField label="Name" value="" onChange={vi.fn()} error /></>);
  for (const field of screen.getAllByRole("textbox")) {
    expect(field).toBeInvalid();
    expect(field).not.toHaveAccessibleDescription();
  }
  expect(screen.queryByRole("alert")).toBeNull();
});

it("a text field stops at its longest length", () => {
  render(<TextField label="Name" value="" onChange={vi.fn()} maxLength={100} />);
  expect(screen.getByRole("textbox")).toHaveAttribute("maxlength", "100");
});

it("a checkbox reports its new state", () => {
  const onChange = vi.fn();
  render(<Checkbox label="Paid" checked={false} onChange={onChange} />);
  fireEvent.click(screen.getByRole("checkbox", { name: "Paid" }));
  expect(onChange).toHaveBeenCalledExactlyOnceWith(true);
});

function Amount({ format, start = null, unit, onChange }: { format: NumberFormat; start?: number | null; unit?: string; onChange?: (value: number | null | undefined) => void }) {
  const [value, setValue] = useState<number | null | undefined>(start);
  return <><NumberField label="Amount" value={value} format={format} unit={unit} onChange={(next) => { setValue(next); onChange?.(next); }} /><button onClick={() => setValue(7)}>Reset</button></>;
}

it.each([
  ["Polish", polishAmount, "1234,5", "1 234,50"],
  ["English", englishAmount, "1,234.5", "1,234.50"],
])("reads a %s amount as typed, and tidies it on leaving", (_, format, typed, tidied) => {
  const onChange = vi.fn();
  render(<Amount format={format} onChange={onChange} />);
  const field = screen.getByRole("textbox", { name: "Amount" });
  fireEvent.change(field, { target: { value: typed } });
  expect(onChange).toHaveBeenLastCalledWith(1234.5);
  expect(field).toHaveValue(typed);
  fireEvent.blur(field);
  expect(field).toHaveValue(tidied);
});

it("keeps text that isn't a number, and says so to the app", () => {
  const onChange = vi.fn();
  render(<Amount format={polishAmount} onChange={onChange} />);
  const field = screen.getByRole("textbox");
  fireEvent.change(field, { target: { value: "12,,5" } });
  fireEvent.blur(field);
  expect(onChange).toHaveBeenLastCalledWith(undefined);
  expect(field).toHaveValue("12,,5");
  fireEvent.change(field, { target: { value: "" } });
  expect(onChange).toHaveBeenLastCalledWith(null);
});

function Kept({ start }: { start?: string }) {
  const [typed, setTyped] = useState<string | undefined>(start);
  const [value, setValue] = useState<number | null | undefined>(undefined);
  return <NumberField label="Amount" value={value} format={polishAmount} onChange={setValue} typed={typed} onTyped={setTyped} />;
}

it("a number field whose app holds the typed text shows it again after being remounted", () => {
  const first = render(<Kept />);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "12,,5" } });
  fireEvent.blur(screen.getByRole("textbox"));
  const text = screen.getByRole("textbox") as HTMLInputElement;
  expect(text.value).toBe("12,,5");
  first.unmount();
  render(<Kept start="12,,5" />);
  expect(screen.getByRole("textbox")).toHaveValue("12,,5");
});

it("an app that holds the typed text is told when it is cleared on leaving a readable number", () => {
  const onTyped = vi.fn();
  render(<NumberField label="Amount" value={5} format={polishAmount} onChange={vi.fn()} typed="5" onTyped={onTyped} />);
  fireEvent.blur(screen.getByRole("textbox"));
  expect(onTyped).toHaveBeenLastCalledWith(undefined);
});

it("shows a value the app sets, and a dash in place of a missing one", () => {
  render(<Amount format={englishAmount} />);
  const field = screen.getByRole("textbox");
  expect(field).toHaveValue("");
  expect(field).toHaveAttribute("placeholder", "–");
  fireEvent.change(field, { target: { value: "abc" } });
  fireEvent.click(screen.getByRole("button", { name: "Reset" }));
  expect(field).toHaveValue("7.00");
});

it("a number's unit is part of its description", () => {
  render(<Amount format={polishAmount} start={10} unit="zł" />);
  expect(screen.getByRole("textbox", { name: "Amount" })).toHaveAccessibleDescription("zł");
});

it("a disabled field can't be used", () => {
  render(<>
    <TextField label="Name" value="" onChange={vi.fn()} disabled />
    <TextArea label="Notes" value="" onChange={vi.fn()} disabled />
    <NumberField label="Amount" value={null} format={englishAmount} onChange={vi.fn()} disabled />
    <Checkbox label="Paid" checked onChange={vi.fn()} disabled />
  </>);
  for (const field of [...screen.getAllByRole("textbox"), screen.getByRole("checkbox")]) expect(field).toBeDisabled();
});

const months = [{ value: 1, label: "Jan", spokenLabel: "January" }, { value: 2, label: "Feb", spokenLabel: "February" }, { value: 3, label: "Mar" }];

it("chips are a named group of checkboxes, and a press adds or removes one value", () => {
  const onChange = vi.fn();
  render(<ChipGroup label="Months" values={[2]} onChange={onChange} options={months} />);
  expect(screen.getByRole("group", { name: "Months" })).toContainElement(screen.getByRole("checkbox", { name: "January" }));
  expect(screen.getByRole("checkbox", { name: "February" })).toBeChecked();
  fireEvent.click(screen.getByText("Jan"));
  fireEvent.click(screen.getByText("Feb"));
  expect(onChange.mock.calls).toEqual([[[2, 1]], [[]]]);
});

it("chips keep a chosen value that isn't offered any more", () => {
  const onChange = vi.fn();
  render(<ChipGroup label="Months" values={[9, 2]} onChange={onChange} options={months} />);
  fireEvent.click(screen.getByRole("checkbox", { name: "February" }));
  expect(onChange).toHaveBeenLastCalledWith([9]);
});

it("disabled chips can't be used", () => {
  render(<ChipGroup label="Months" values={[]} onChange={vi.fn()} options={months} disabled />);
  for (const chip of screen.getAllByRole("checkbox")) expect(chip).toBeDisabled();
});

it("Enter in a number field runs its own action in place of sending the form", () => {
  const onEnter = vi.fn();
  render(<NumberField label="Amount" value={5} format={englishAmount} onChange={vi.fn()} onEnter={onEnter} actions={<IconButton label="Add" icon={<PlusIcon />} />} />);
  const field = screen.getByRole("textbox");
  expect(fireEvent.keyDown(field, { key: "5" })).toBe(true);
  expect(fireEvent.keyDown(screen.getByRole("button", { name: "Add" }), { key: "Enter" })).toBe(true);
  expect(onEnter).not.toHaveBeenCalled();
  // False when the browser is kept from its own action, which sends the form.
  expect(fireEvent.keyDown(field, { key: "Enter" })).toBe(false);
  expect(onEnter).toHaveBeenCalledOnce();
});

it("the month picker returns the month selected after stepping the year", () => {
  const onChange = vi.fn();
  render(<MonthPicker value="2026-03" onChange={onChange} field={{ label: "Bought in", hint: "Or later" }} />);
  const trigger = screen.getByRole("button", { name: "Bought in March 2026" });
  expect(trigger).toHaveAccessibleDescription("Or later");
  fireEvent.click(trigger);
  expect(screen.getByRole("button", { name: "March", pressed: true })).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Next year" }));
  fireEvent.click(screen.getByRole("button", { name: "November" }));
  expect(onChange.mock.calls).toEqual([["2027-11"]]);
});

it("the month picker clears an optional month, and keeps the focus", () => {
  const onChange = vi.fn();
  const field = { label: "Needed by", clearLabel: "Clear the month" };
  const { rerender } = render(<MonthPicker value="2027-05" onChange={onChange} field={field} />);
  const clear = screen.getByRole("button", { name: "Clear the month" });
  clear.focus();
  fireEvent.click(clear);
  expect(onChange.mock.calls).toEqual([[""]]);
  rerender(<MonthPicker value="" onChange={onChange} field={field} />);
  expect(screen.queryByRole("button", { name: "Clear the month" })).toBeNull();
  expect(screen.getByRole("button", { name: "Needed by Choose a month" })).toHaveFocus();
  rerender(<MonthPicker value="2027-05" onChange={onChange} disabled field={field} />);
  expect(screen.getByRole("button", { name: "Clear the month" })).toBeDisabled();
});

it("the month picker offers no way to clear unless asked", () => {
  render(<MonthPicker value="2027-05" onChange={vi.fn()} field={{ label: "Bought in" }} />);
  expect(screen.getAllByRole("button")).toHaveLength(1);
});

it("the month picker shows what is wrong, and can be switched off", () => {
  const { rerender } = render(<MonthPicker value="" onChange={vi.fn()} field={{ label: "Bought in", error: "Choose a month" }} />);
  expect(screen.getByRole("button", { name: "Bought in Choose a month" })).toBeInvalid();
  expect(screen.getByRole("alert")).toHaveTextContent("Choose a month");
  rerender(<MonthPicker value="" onChange={vi.fn()} disabled field={{ label: "Bought in" }} />);
  expect(screen.getByRole("button", { name: "Bought in Choose a month" })).toBeDisabled();
});

it("the month picker's arrows step to the month before and after, across years", () => {
  const onChange = vi.fn();
  const { rerender } = render(<MonthPicker withArrows value="2026-12" onChange={onChange} />);
  fireEvent.click(screen.getByRole("button", { name: "Previous month, November 2026" }));
  fireEvent.click(screen.getByRole("button", { name: "Next month, January 2027" }));
  rerender(<MonthPicker withArrows value="2027-01" onChange={onChange} />);
  fireEvent.click(screen.getByRole("button", { name: "Previous month, December 2026" }));
  expect(onChange.mock.calls).toEqual([["2026-11"], ["2027-01"], ["2026-12"]]);
});

it("the month picker's arrows are off with the picker, at the first and last month, and without a month", () => {
  const arrows = () => [/^Previous month/, /^Next month/].map((name) => (screen.getByRole("button", { name }) as HTMLButtonElement).disabled);
  const { rerender } = render(<MonthPicker withArrows value="2026-05" onChange={vi.fn()} />);
  expect(arrows()).toEqual([false, false]);
  rerender(<MonthPicker withArrows disabled value="2026-05" onChange={vi.fn()} />);
  expect(arrows()).toEqual([true, true]);
  rerender(<MonthPicker withArrows value="0001-01" onChange={vi.fn()} />);
  expect(arrows()).toEqual([true, false]);
  rerender(<MonthPicker withArrows value="9999-12" onChange={vi.fn()} />);
  expect(arrows()).toEqual([false, true]);
  rerender(<MonthPicker withArrows value="" onChange={vi.fn()} />);
  expect(arrows()).toEqual([true, true]);
  // Their names don't mention a month that can't be opened.
  expect(screen.getAllByRole("button").map((button) => button.textContent || button.ariaLabel)).toEqual(["Previous month", "Choose a month", "Next month"]);
});

it("between the month picker's arrows, only the month is the screen's heading", () => {
  render(<MonthPicker withArrows value="2026-05" onChange={vi.fn()} />);
  expect(screen.getByRole("heading", { level: 2, name: /^Choose a month, ?May 2026$/ })).toBeVisible();
});
