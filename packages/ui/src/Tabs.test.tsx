import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, test } from "vitest";
import { Tabs } from "./Tabs";

test("arrow keys select a tab and expose its labelled panel", async () => {
  render(<Tabs label="Recipe description" tabs={[
    { id: "write", label: "Write", content: "Draft" },
    { id: "preview", label: "Preview", content: "Rendered draft" },
  ]} />);
  const write = screen.getByRole("tab", { name: "Write", selected: true });
  expect(screen.getByRole("tabpanel", { name: "Write" })).toHaveTextContent("Draft");
  write.focus();
  fireEvent.keyDown(write, { key: "ArrowRight" });
  await waitFor(() => expect(screen.getByRole("tab", { name: "Preview", selected: true })).toHaveFocus());
  expect(screen.getByRole("tabpanel", { name: "Preview" })).toHaveTextContent("Rendered draft");
  expect(screen.queryByRole("tabpanel", { name: "Write" })).toBeNull();
});
