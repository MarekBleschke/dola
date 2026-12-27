// @vitest-environment jsdom
import { renderHook } from "@testing-library/react";
import { expect, it } from "vitest";
import { useRequestKey } from "./useRequestKey";

// A form that submits content and gets an answer with a status, or loses it.
function form() {
  const { result, rerender } = renderHook(() => useRequestKey());
  return async (content: unknown, outcome: number | "lost") => {
    let sent = "";
    await result.current(content, async (header) => {
      sent = header["Request-Key"];
      if (outcome === "lost") throw new TypeError("Failed to fetch");
      return { response: new Response(null, { status: outcome }) };
    }).catch(() => undefined);
    rerender();
    return sent;
  };
}

it("keeps the key while the same content has no answer that settles it", async () => {
  const submit = form();
  const key = await submit({ name: "Dal" }, "lost");
  expect(key).not.toBe("");
  expect(await submit({ name: "Dal" }, 502)).toBe(key);
  expect(await submit({ name: "Dal" }, 201)).toBe(key);
});

it("makes a new key when the content changes", async () => {
  const submit = form();
  const key = await submit({ name: "Dal" }, "lost");
  expect(await submit({ name: "Red dal" }, "lost")).not.toBe(key);
});

it.each([[201, "it was saved"], [410, "what it saved is deleted"]])("makes a new key for the same content after a %i, as %s", async (status) => {
  const submit = form();
  const key = await submit({ name: "Dal" }, status);
  expect(await submit({ name: "Dal" }, 201)).not.toBe(key);
});
