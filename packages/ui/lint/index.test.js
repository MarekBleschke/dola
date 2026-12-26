// @vitest-environment node
import { Linter } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";
import { sharedWidgetsOnly } from "./index.js";

// Lints one file of an app, as the app's own ESLint would.
function lint(code, severity = "error") {
  const parser = { files: ["**/*.tsx"], languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } } };
  return new Linter().verify(code, [parser, sharedWidgetsOnly(severity)], { filename: "screen.tsx" });
}

const problems = (code) => lint(code).filter(({ severity }) => severity === 2).map(({ line, message }) => ({ line, message }));

describe("raw controls", () => {
  it.each(["button", "input", "select", "textarea", "dialog"])("rejects <%s>, and says where to look", (name) => {
    const found = problems(`export const A = () => <div>\n<${name} /></div>;`);
    expect(found).toEqual([{ line: 2, message: expect.stringContaining(`<${name}>`) }]);
    expect(found[0].message).toContain("@marekbleschke/ui");
    expect(found[0].message).toContain("docs/ui-guide.md");
  });

  it("accepts the library's widgets and other elements", () => {
    expect(problems('import { Button } from "@marekbleschke/ui";\nexport const A = () => <form><label>Name</label><Button>Save</Button></form>;')).toEqual([]);
  });
});

describe("imports", () => {
  it.each([
    'import { Dialog } from "@base-ui/react/dialog";',
    'import * as ui from "@base-ui/react";',
    'import { Select } from "@base-ui-components/react/select";',
    'import { DndContext } from "@dnd-kit/core";',
    'import type { DragEndEvent } from "@dnd-kit/core";',
    'import "@dnd-kit/sortable";',
    'export { CSS } from "@dnd-kit/utilities";',
    'export * from "@dnd-kit/core";',
    'export const load = () => import("@dnd-kit/core");',
    'export type Sensor = import("@dnd-kit/core").Sensor;',
  ])("rejects %s", (code) => {
    expect(problems(code)).toEqual([{ line: 1, message: expect.stringContaining("docs/ui-guide.md") }]);
  });

  it("accepts other packages", () => {
    expect(problems('import { useState } from "react";\nexport * from "./dnd-kit";\nexport const load = (name: string) => import(name);')).toEqual([]);
  });
});

it("finds nothing when it is off", () => {
  expect(lint('import "@dnd-kit/core";\nexport const A = () => <button />;', "off")).toEqual([]);
});

describe("exceptions", () => {
  const raw = "export const A = () => <button />;";
  const reason = "The camera needs its own control";

  it.each([
    ["the next line", `// eslint-disable-next-line shared-ui/only-shared-widgets -- ${reason}\n${raw}`],
    ["its own line", `${raw} // eslint-disable-line shared-ui/only-shared-widgets -- ${reason}`],
    ["a whole file", `/* eslint-disable shared-ui/only-shared-widgets -- ${reason} */\n${raw}`],
    ["every rule", `/* eslint-disable -- ${reason} */\n${raw}`],
  ])("accepts one with a reason, for %s", (_, code) => {
    expect(problems(code)).toEqual([]);
  });

  it.each([
    ["the next line", `// eslint-disable-next-line shared-ui/only-shared-widgets\n${raw}`],
    ["its own line", `${raw} // eslint-disable-line shared-ui/only-shared-widgets`],
    ["a whole file", `/* eslint-disable shared-ui/only-shared-widgets */\n${raw}`],
    ["the next line and every rule", `// eslint-disable-next-line\n${raw}`],
    ["its own line and every rule", `${raw} // eslint-disable-line`],
    ["a whole file and every rule", `/* eslint-disable */\n${raw}`],
    ["several rules", `// eslint-disable-next-line no-var, shared-ui/only-shared-widgets\n${raw}`],
    ["a reason of dashes only", `// eslint-disable-next-line shared-ui/only-shared-widgets -- --\n${raw}`],
    ["the rule set in a comment", `/* eslint shared-ui/only-shared-widgets: off */\n${raw}`],
  ])("rejects one without a reason, for %s", (_, code) => {
    expect(problems(code)).toEqual([{ line: 1, message: expect.stringContaining("reason") }]);
  });

  it("asks for no reason where another rule is disabled", () => {
    expect(problems("// eslint-disable-next-line no-var\nexport var a = 1;")).toEqual([]);
  });

  it("asks for none while it is off", () => {
    expect(lint(`/* eslint-disable shared-ui/only-shared-widgets */\n${raw}`, "off").filter(({ severity }) => severity === 2)).toEqual([]);
  });
});
