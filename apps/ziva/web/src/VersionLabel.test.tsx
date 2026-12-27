// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { bundleVersion } from "./appVersion";
import { VersionLabel } from "./VersionLabel";

const checkForUpdate = vi.hoisted(() => vi.fn());
const watchingForUpdates = vi.hoisted(() => vi.fn());
vi.mock("./pwaUpdate", () => ({ checkForUpdate, watchingForUpdates }));
// openapi-fetch holds on to the fetch it found when the client was made, so the client is what gets replaced.
const get = vi.hoisted(() => vi.fn());
vi.mock("./api/client", () => ({ api: { GET: get } }));

function renderLabel() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <VersionLabel />
    </QueryClientProvider>,
  );
}

function serverSays(version: string) {
  get.mockResolvedValue({ data: { version }, response: { status: 200 } });
}

beforeEach(() => {
  checkForUpdate.mockClear();
  watchingForUpdates.mockReset().mockReturnValue(true);
  get.mockReset();
});

it("shows the bundle's version alone before the server has answered", () => {
  get.mockReturnValue(new Promise(() => undefined));
  renderLabel();
  expect(screen.getByText(`Version ${bundleVersion}`)).toBeInTheDocument();
  expect(checkForUpdate).not.toHaveBeenCalled();
});

it("shows only the bundle's version when the server runs the same one", async () => {
  serverSays(bundleVersion);
  renderLabel();
  await waitFor(() => expect(get).toHaveBeenCalled());
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(screen.getByText(`Version ${bundleVersion}`)).toBeInTheDocument();
  expect(screen.queryByText(/Server runs/)).not.toBeInTheDocument();
  expect(checkForUpdate).not.toHaveBeenCalled();
});

it("names the server's other version, promises the update while a worker is watched, and checks for it", async () => {
  serverSays("v9.9.9");
  renderLabel();
  expect(await screen.findByText(`Version ${bundleVersion} · Server runs v9.9.9. Will update automatically.`)).toBeInTheDocument();
  expect(checkForUpdate).toHaveBeenCalled();
});

it("asks for a reload when no worker is watched for updates", async () => {
  watchingForUpdates.mockReturnValue(false);
  serverSays("v9.9.9");
  renderLabel();
  expect(await screen.findByText(`Version ${bundleVersion} · Server runs v9.9.9. Reload to get it.`)).toBeInTheDocument();
  expect(screen.queryByText(/automatically/)).not.toBeInTheDocument();
});

it("stays quiet when the version request is refused", async () => {
  get.mockResolvedValue({ error: { status: 500, detail: "boom" }, response: { status: 500 } });
  renderLabel();
  await waitFor(() => expect(get).toHaveBeenCalled());
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(screen.getByText(`Version ${bundleVersion}`)).toBeInTheDocument();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  expect(screen.queryByText(/server runs|error|couldn/i)).not.toBeInTheDocument();
  expect(checkForUpdate).not.toHaveBeenCalled();
});

it("stays quiet when the server can't be reached", async () => {
  get.mockRejectedValue(new TypeError("Failed to fetch"));
  renderLabel();
  await waitFor(() => expect(get).toHaveBeenCalled());
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(screen.getByText(`Version ${bundleVersion}`)).toBeInTheDocument();
  expect(screen.queryByText(/server runs|error|couldn/i)).not.toBeInTheDocument();
  expect(checkForUpdate).not.toHaveBeenCalled();
});
