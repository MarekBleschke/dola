import { expect, test } from "@playwright/test";

test("the build holds one copy of React and the UI library's styles", async ({ request }) => {
  const html = await (await request.get("/")).text();
  const assets = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((match) => match[1] ?? "");
  const read = async (extension: string) => (await Promise.all(
    assets.filter((asset) => asset.endsWith(extension)).map(async (asset) => (await request.get(asset)).text()),
  )).join("\n");

  // Each copy of React defines its internals once.
  const reacts = (await read(".js")).match(/__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE\s*=/g);
  expect(reacts).toHaveLength(1);

  const styles = await read(".css");
  // Used by the library's main button and by nothing in ziva.
  expect(styles).toContain(".bg-ui-main{");
  expect(styles).toContain(".min-h-ui-control{");
});
