import { dirname, join } from "node:path";
import { expect } from "@playwright/test";
import { startZiva, test } from "./own-server";

test("a ziva whose port is taken by another ziva fails to start, and never uses the other one", async ({ ziva, binary }) => {
  const database = join(dirname(ziva.database), "other.db");

  await expect(startZiva(binary, database, new URL(ziva.url).host)).rejects.toThrow(/exited before it was serving[^]*address already in use/);
});
