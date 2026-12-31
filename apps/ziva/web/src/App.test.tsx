// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { expect, test } from "vitest";
import { App } from "./App";

test.each(["/intake", "/plans", "/recipes", "/groceries", "/food-library"])("%s has no app name above the menu", (path) => {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );

  expect(screen.getByRole("navigation", { name: "Sections" })).toBeInTheDocument();
  expect(screen.queryByText("ziva")).not.toBeInTheDocument();
});
