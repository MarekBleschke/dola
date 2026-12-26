import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { Button, IconButton, PlusIcon } from ".";

it("a button runs its action", () => {
  const onClick = vi.fn();
  render(<Button onClick={onClick}>Save</Button>);
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onClick).toHaveBeenCalledOnce();
});

it("a button submits its form only when asked to", () => {
  const onSubmit = vi.fn((event: { preventDefault: () => void }) => event.preventDefault());
  render(<form onSubmit={onSubmit}><Button>Cancel</Button><IconButton label="Add" icon={<PlusIcon />} /><Button type="submit">Save</Button></form>);
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  fireEvent.click(screen.getByRole("button", { name: "Add" }));
  expect(onSubmit).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(onSubmit).toHaveBeenCalledOnce();
});

it("a disabled button does nothing", () => {
  const onClick = vi.fn();
  render(<><Button disabled onClick={onClick}>Save</Button><IconButton disabled label="Add" icon={<PlusIcon />} onClick={onClick} /></>);
  for (const button of screen.getAllByRole("button")) fireEvent.click(button);
  expect(onClick).not.toHaveBeenCalled();
});

it("an icon button says whether what it opens is open", () => {
  render(<><IconButton label="Pick months" icon={<PlusIcon />} isExpanded={false} /><IconButton label="Pick days" icon={<PlusIcon />} isExpanded /><IconButton label="Add" icon={<PlusIcon />} /></>);
  expect(screen.getByRole("button", { expanded: false })).toHaveAccessibleName("Pick months");
  expect(screen.getByRole("button", { expanded: true })).toHaveAccessibleName("Pick days");
  expect(screen.getByRole("button", { name: "Add" })).not.toHaveAttribute("aria-expanded");
});

it("a button that chooses one of several says whether it is the chosen one", () => {
  render(<><Button isPressed={false}>March</Button><Button isPressed>April</Button><Button>Save</Button></>);
  expect(screen.getByRole("button", { pressed: false })).toHaveTextContent("March");
  expect(screen.getByRole("button", { pressed: true })).toHaveTextContent("April");
  expect(screen.getByRole("button", { name: "Save" })).not.toHaveAttribute("aria-pressed");
});

it("an icon adds nothing to a button's spoken name", () => {
  render(<><Button icon={<PlusIcon />}>New recipe</Button><IconButton label="Edytuj: Czynsz" icon={<PlusIcon />} /></>);
  expect(screen.getAllByRole("button").map((button) => button.getAttribute("aria-label") ?? button.textContent)).toEqual(["New recipe", "Edytuj: Czynsz"]);
  expect(screen.queryByRole("img")).toBeNull();
});

it("widgets can't be restyled, and an icon button needs a label", () => {
  // Checked by tsc: each line must be an error.
  // @ts-expect-error no className
  void <Button className="p-9">Save</Button>;
  // @ts-expect-error there is no style
  void <IconButton label="Add" icon={<PlusIcon />} style={{}} />;
  // @ts-expect-error no className
  void <PlusIcon className="size-9" />;
  // @ts-expect-error a label is required
  void <IconButton icon={<PlusIcon />} />;
});
