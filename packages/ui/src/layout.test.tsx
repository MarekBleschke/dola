import { createEvent, fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { EditableValue, List, ListSection, MenuBar, Message, NavigationLink, PlusIcon, Row, SummaryCard, TextLink } from ".";
import { englishAmount } from "../catalogue/formats";

const links = [{ label: "Budget", href: "/budget", isCurrent: true }, { label: "Bills", href: "/bills" }];

it("the menu bar marks the current link, and hands a plain press to the app", () => {
  const onNavigate = vi.fn();
  render(<MenuBar label="Screens" links={links} onNavigate={onNavigate} />);
  expect(screen.getByRole("navigation", { name: "Screens" })).toBeVisible();
  expect(screen.getByRole("link", { current: "page" })).toHaveTextContent("Budget");
  const press = createEvent.click(screen.getByRole("link", { name: "Bills" }), { button: 0 });
  fireEvent(screen.getByRole("link", { name: "Bills" }), press);
  expect(press.defaultPrevented).toBe(true);
  expect(onNavigate).toHaveBeenCalledExactlyOnceWith("/bills");
});

it.each(["ctrlKey", "metaKey", "shiftKey", "altKey"])("the browser keeps a menu press with %s, such as for a new tab", (key) => {
  const onNavigate = vi.fn();
  render(<MenuBar label="Screens" links={links} onNavigate={onNavigate} />);
  const link = screen.getByRole("link", { name: "Bills" });
  const press = createEvent.click(link, { button: 0, [key]: true });
  // Stops jsdom from following the link, after React has seen the press.
  let kept: boolean | undefined;
  window.addEventListener("click", (event) => { kept = !event.defaultPrevented; event.preventDefault(); }, { once: true });
  fireEvent(link, press);
  expect(kept).toBe(true);
  expect(onNavigate).not.toHaveBeenCalled();
});

it("a disabled menu bar opens nothing, and says so, but keeps the focus", () => {
  const onNavigate = vi.fn();
  const { rerender } = render(<MenuBar label="Screens" links={links} onNavigate={onNavigate} />);
  const link = screen.getByRole("link", { name: "Bills" });
  expect(link).not.toHaveAttribute("aria-disabled");
  link.focus();
  rerender(<MenuBar label="Screens" links={links} onNavigate={onNavigate} disabled />);
  for (const each of screen.getAllByRole("link")) expect(each).toHaveAttribute("aria-disabled", "true");
  expect(link).toHaveFocus();
  const press = createEvent.click(link, { button: 0 });
  fireEvent(link, press);
  expect(press.defaultPrevented).toBe(true);
  expect(onNavigate).not.toHaveBeenCalled();
});

it("a disabled menu bar without a router doesn't follow its links either", () => {
  render(<MenuBar label="Screens" links={links} disabled />);
  const link = screen.getByRole("link", { name: "Bills" });
  const press = createEvent.click(link, { button: 0 });
  fireEvent(link, press);
  expect(press.defaultPrevented).toBe(true);
});

it("a link in a text hands a plain press to the app, and leaves the others to the browser", () => {
  const onNavigate = vi.fn();
  const { rerender } = render(<TextLink href="/bills" onNavigate={onNavigate}>Bills</TextLink>);
  const link = screen.getByRole("link", { name: "Bills" });
  const press = createEvent.click(link, { button: 0 });
  fireEvent(link, press);
  expect(press.defaultPrevented).toBe(true);
  expect(onNavigate).toHaveBeenCalledExactlyOnceWith("/bills");

  // While it is switched off it opens nothing, and keeps its place.
  rerender(<TextLink href="/bills" onNavigate={onNavigate} disabled>Bills</TextLink>);
  expect(link).toHaveAttribute("aria-disabled", "true");
  const other = createEvent.click(link, { button: 0 });
  fireEvent(link, other);
  expect(other.defaultPrevented).toBe(true);
  expect(onNavigate).toHaveBeenCalledOnce();
});

it("tapping a row's name runs the app's action, and speaks its own label with the detail", () => {
  const onOpen = vi.fn();
  render(<List><Row name="Rent" openLabel="Edit: Rent" detail="Due on the 10th" onOpen={onOpen} value="£1.00" /></List>);
  const name = screen.getByRole("button", { name: "Edit: Rent" });
  expect(name).toHaveAccessibleDescription("Due on the 10th");
  fireEvent.click(screen.getByText("Rent"));
  expect(onOpen).toHaveBeenCalledOnce();
});

it("a mark ends the detail, is spoken with it, and is tapped with the name", () => {
  const onOpen = vi.fn();
  render(<List>
    <Row name="Holiday" openLabel="Edit: Holiday" detail="Every month" detailMark={{ icon: <PlusIcon />, text: "Savings" }} onOpen={onOpen} />
    <Row name="Car" openLabel="Edit: Car" detailMark={{ icon: <PlusIcon />, text: "Repairs" }} onOpen={onOpen} />
  </List>);
  expect(screen.getByRole("button", { name: "Edit: Holiday" })).toHaveAccessibleDescription("Every month · Savings");
  expect(screen.getByRole("button", { name: "Edit: Car" })).toHaveAccessibleDescription("Repairs");
  expect(screen.getAllByRole("button")).toHaveLength(2);
  expect(screen.queryByRole("link")).not.toBeInTheDocument();
});

it("a row whose opening is switched off says so, and keeps the focus", () => {
  const onOpen = vi.fn();
  const { rerender } = render(<List><Row name="Rent" openLabel="Edit: Rent" onOpen={onOpen} /></List>);
  const name = screen.getByRole("button", { name: "Edit: Rent" });
  expect(name).not.toHaveAttribute("aria-disabled");
  name.focus();
  rerender(<List><Row name="Rent" openLabel="Edit: Rent" onOpen={onOpen} openDisabled /></List>);
  expect(name).toHaveFocus();
  expect(name).toHaveAttribute("aria-disabled", "true");
  fireEvent.click(name);
  expect(onOpen).not.toHaveBeenCalled();
});

it("a summary card shows a note under its figure", () => {
  render(<SummaryCard label="Set aside" figure="£5.00" note="Due this month: £3.00" />);
  expect(screen.getByRole("region", { name: "Set aside" })).toHaveTextContent("£5.00Due this month: £3.00");
});

it("a row without an action has no button, and shows only the parts it was given", () => {
  render(<List label="Bills"><Row name="Rent" /></List>);
  expect(screen.queryByRole("button")).toBeNull();
  expect(screen.getByRole("list", { name: "Bills" })).toHaveTextContent(/^Rent$/);
});

it("a missing value and a missing figure show as a dash", () => {
  render(<><List><Row name="Water" value={null} /></List><SummaryCard label="Left" figure={null} /></>);
  expect(screen.getByRole("listitem")).toHaveTextContent("Water–");
  expect(screen.getByRole("region", { name: "Left" })).toHaveTextContent("Left–");
});

it("a row shows a second value without a first", () => {
  render(<List><Row name="Water" secondValue="plan £30.00" /></List>);
  expect(screen.getByRole("listitem")).toHaveTextContent("Waterplan £30.00");
});

it("a row takes a value that is edited in place", () => {
  render(<List><Row name="Rent" value={<EditableValue label="Rent" value={5} format={englishAmount} check={() => undefined} onSave={vi.fn()} />} /></List>);
  fireEvent.click(screen.getByRole("button", { name: "Rent 5.00" }));
  expect(screen.getByRole("textbox", { name: "Rent" })).toHaveFocus();
});

it("a section is named by its title", () => {
  render(<ListSection title="Bills" notes="3 left" total="£30.00"><List><Row name="Rent" /></List></ListSection>);
  expect(screen.getByRole("region", { name: "Bills" })).toContainElement(screen.getByRole("listitem"));
  expect(screen.getByRole("heading", { name: "Bills" })).toBeVisible();
});

it("errors and statuses are announced, and an empty state isn't", () => {
  render(<><Message kind="error">Not saved</Message><Message kind="status">Saving…</Message><Message kind="empty">No bills yet</Message></>);
  expect(screen.getByRole("alert")).toHaveTextContent("Not saved");
  expect(screen.getByRole("status")).toHaveTextContent("Saving…");
  expect(screen.getByText("No bills yet").closest("[role]")).toBeNull();
});

it("a caution is announced too, and doesn't look like an error", () => {
  render(<><Message kind="error">Not saved</Message><Message kind="caution">Not checked yet</Message></>);
  const [error, caution] = screen.getAllByRole("alert");
  expect(caution).toHaveTextContent("Not checked yet");
  expect(caution?.querySelector(".text-ui-caution svg")).not.toBeNull();
  expect(caution?.querySelector(".text-ui-danger")).toBeNull();
  expect(error?.querySelector(".text-ui-danger svg")).not.toBeNull();
});

it("a status can stay on the page while it has nothing to say, so that the next one is announced", () => {
  const { rerender } = render(<Message kind="status" />);
  const status = screen.getByRole("status");
  expect(status).toBeEmptyDOMElement();
  rerender(<Message kind="status">Saved</Message>);
  expect(screen.getByRole("status")).toBe(status);
});

it("a navigation link keeps its address and announces the current view", () => {
  render(<NavigationLink href="/days/2026-12-18" current><span>Fri</span>{" "}<span>18</span><span className="sr-only">, today</span></NavigationLink>);
  const link = screen.getByRole("link", { name: "Fri 18, today" });
  expect(link).toHaveAttribute("href", "/days/2026-12-18");
  expect(link).toHaveAttribute("aria-current", "page");
});
