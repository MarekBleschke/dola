import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export const api = createClient<paths>({ baseUrl: "/api" });

type Problem = components["schemas"]["ErrorModel"];

function isProblem(error: unknown): error is Problem {
  return typeof error === "object" && error !== null && "status" in error;
}

// What to tell the planner about a failed call: the server's own words when it
// answered with a problem, or fallback when it was never reached.
export function problemMessage(error: unknown, fallback: string) {
  if (!isProblem(error)) return fallback;
  const messages = error.errors?.flatMap(({ message }) => message ?? []) ?? [];
  return messages.length > 0 ? messages.join(" ") : (error.detail ?? fallback);
}
