import { act, fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { Button, DeletePopup, EditableValue, MonthPicker, Popup, PopupOpened, PopupTop, TextField } from ".";
import { englishAmount } from "../catalogue/formats";

it("isn't sent while a value in it is wrong, and goes back to that value", () => {
  const onSubmit = vi.fn();
  render(
    <Popup title="Edit" closeLabel="Close" onClose={vi.fn()} onSubmit={onSubmit} actions={<Button type="submit">Save</Button>}>
      <EditableValue label="Paid" value={1} format={englishAmount} check={(value) => value === undefined ? "Enter an amount" : undefined} onSave={vi.fn()} />
    </Popup>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Paid 1.00" }));
  const field = screen.getByRole("textbox", { name: "Paid" });
  fireEvent.change(field, { target: { value: "4x" } });
  fireEvent.blur(field);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onSubmit).not.toHaveBeenCalled();
  expect(field).toHaveFocus();
  fireEvent.change(field, { target: { value: "4" } });
  fireEvent.blur(field);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onSubmit).toHaveBeenCalledOnce();
});

it("is sent on its own, not with a form it was opened from", () => {
  const outer = vi.fn();
  const onSubmit = vi.fn();
  render(<form onSubmit={outer}><Popup title="Edit" closeLabel="Close" onClose={vi.fn()} onSubmit={onSubmit} actions={<Button type="submit">Save</Button>} /></form>);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onSubmit).toHaveBeenCalledOnce();
  expect(outer).not.toHaveBeenCalled();
});

it("Escape closes only the top one of two popups side by side, wherever the focus is", () => {
  const [lower, upper] = [vi.fn(), vi.fn()];
  render(<><Popup title="Lower" closeLabel="Close" onClose={lower} /><Popup title="Upper" closeLabel="Close" onClose={upper} /></>);
  fireEvent.keyDown(document.body, { key: "Escape" });
  expect(lower).not.toHaveBeenCalled();
  expect(upper).toHaveBeenCalledOnce();
});

it("a deletion runs only when confirmed and enabled", () => {
  const [onDelete, onClose] = [vi.fn(), vi.fn()];
  const texts = { title: "Delete Week 12?", closeLabel: "Close", deleteLabel: "Delete", cancelLabel: "Cancel", onDelete, onClose };
  const { rerender } = render(<DeletePopup {...texts} disabled />);
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(onDelete).not.toHaveBeenCalled();
  expect(onClose).toHaveBeenCalledOnce();
  rerender(<DeletePopup {...texts} />);
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  expect(onDelete).toHaveBeenCalledOnce();
});

it("a form sent with Enter keeps the focus in the field", () => {
  render(<form onSubmit={(event) => event.preventDefault()}><TextField label="Name" value="" onChange={vi.fn()} /><Button type="submit">Save</Button></form>);
  const field = screen.getByRole("textbox");
  field.focus();
  // What a browser does for Enter: a click on the submit button that no pointer made.
  fireEvent.click(screen.getByRole("button", { name: "Save" }), { detail: 0 });
  expect(field).toHaveFocus();
});

it("tells the app while any popup is open, and how to close it", () => {
  const onGone = vi.fn();
  const onOpened = vi.fn<(close: () => void) => () => void>(() => onGone);
  render(<PopupOpened value={onOpened}><MonthPicker value="2046-05" onChange={vi.fn()} /></PopupOpened>);
  expect(onOpened).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button"));
  expect(onOpened).toHaveBeenCalledOnce();
  expect(onGone).not.toHaveBeenCalled();
  act(() => onOpened.mock.calls[0]?.[0]());
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(onGone).toHaveBeenCalledOnce();
});

it("shows its top above the rest, outside its form, and in place without a popup", () => {
  const { unmount } = render(<Popup title="Pick" closeLabel="Close" onClose={vi.fn()} onSubmit={vi.fn()}><p>Results</p><PopupTop><TextField label="Search" value="" onChange={vi.fn()} /></PopupTop></Popup>);
  const field = screen.getByRole("textbox", { name: "Search" });
  expect(field.compareDocumentPosition(screen.getByText("Results"))).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  expect(field.closest("form")).toBeNull();
  unmount();
  render(<main><PopupTop>In place</PopupTop></main>);
  expect(screen.getByRole("main")).toHaveTextContent("In place");
});
