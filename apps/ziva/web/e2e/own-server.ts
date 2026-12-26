import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { fileURLToPath } from "node:url";
import { test as base } from "@playwright/test";

// Starts ziva and resolves once it serves. The URL comes from the process's own
// log, so it can't be another server's; ziva logs it once it has the port and
// its database. By default the system picks a free port.
export async function startZiva(binary: string, database: string, address = "127.0.0.1:0") {
  const environment: NodeJS.ProcessEnv = { ...process.env, ZIVA_DB: database };
  delete environment.ZIVA_CATALOG;
  const server = spawn(binary, ["--addr", address], { env: environment, stdio: ["ignore", "ignore", "pipe"] });
  const closed = once(server, "close");

  let log = "";
  let timer: NodeJS.Timeout | undefined;
  const announced = new Promise<string>((resolve) => {
    // Reads on after the URL, so that ziva never blocks on a full pipe.
    server.stderr.setEncoding("utf8").on("data", (chunk: string) => {
      log += chunk;
      const url = /msg="ziva is running" url=(\S+) /.exec(log)?.[1];
      if (url) resolve(url);
    });
  });
  try {
    const url = await Promise.race([
      announced,
      closed.then(([code, signal]) => {
        throw new Error(`ziva exited before it was serving (${signal ?? `code ${code}`}):\n${log}`);
      }),
      new Promise<never>((_, reject) => {
        timer = setTimeout(() => reject(new Error(`ziva did not start in 10 seconds:\n${log}`)), 10_000);
      }),
    ]);
    return { url, stop: async () => { server.kill(); await closed; } };
  } catch (error) {
    server.kill("SIGKILL");
    throw error;
  } finally {
    clearTimeout(timer);
  }
}

// The Catalog adapter's Go test fixture, also used here as the test Catalog.
const catalogFixture = fileURLToPath(new URL("../../internal/mealprep/catalog/testdata/catalog.sql", import.meta.url));

// Writes the tiny test Catalog to path.
export function writeTestCatalog(path: string) {
  const db = new DatabaseSync(path);
  try {
    db.exec(readFileSync(catalogFixture, "utf8"));
  } finally {
    db.close();
  }
}

// Gives each test a ziva binary and a database of its own, for tests that change
// what the other specs read from the shared server. With test.use({ catalog:
// true }) the server also has the test Catalog, at its default path beside the
// database; otherwise it has none.
export const test = base.extend<{ catalog: boolean; binary: string; database: string; ziva: { url: string; database: string } }>({
  catalog: [false, { option: true }],
  binary: fileURLToPath(new URL("../../bin/ziva", import.meta.url)),
  ziva: async ({ binary, catalog }, provide) => {
    const parent = process.env.ZIVA_E2E_DIR;
    if (!parent) throw new Error("ZIVA_E2E_DIR is not set");
    const dir = mkdtempSync(join(parent, "test-"));
    const database = join(dir, "ziva.db");
    if (catalog) writeTestCatalog(join(dir, "catalog.sqlite"));
    const { url, stop } = await startZiva(binary, database);
    await provide({ url, database });

    await stop();
  },
  baseURL: async ({ ziva }, provide) => {
    await provide(ziva.url);
  },
  database: async ({ ziva }, provide) => {
    await provide(ziva.database);
  },
  // Playwright intercepts a page's requests only once it has a route. If the first
  // one is set while the service worker is taking control of the open page, the
  // page's later requests can bypass every route and reach ziva (issue 306). A route
  // that matches nothing, set before the page opens, has interception on from the
  // start. It is on the page because one on the context would also intercept in the
  // starting service worker, whose requests then bypass the routes set later.
  page: async ({ page }, provide) => {
    await page.route("**/matches-no-request", (route) => route.fallback());
    await provide(page);
  },
});

// Puts meals of a meal type into a plan, straight in the database, because the
// test is about something other than building plans.
export function addMeals(database: string, mealType: string, count: number) {
  const db = new DatabaseSync(database);
  try {
    const { id: planId } = db
      .prepare(`INSERT INTO mealprep_plans (name) VALUES ('Week') RETURNING id`)
      .get() as { id: number };
    const { id: dayId } = db
      .prepare(`INSERT INTO mealprep_plan_days (plan_id, position, label) VALUES (?, 0, 'Monday') RETURNING id`)
      .get(planId) as { id: number };
    const insert = db.prepare(`
      INSERT INTO mealprep_plan_meals (day_id, position, meal_type_id, placeholder_name, servings)
      SELECT ?, ?, id, 'Toast', 1 FROM mealprep_meal_types WHERE name = ?`);
    for (let position = 0; position < count; position++) {
      insert.run(dayId, position, mealType);
    }
  } finally {
    db.close();
  }
}
