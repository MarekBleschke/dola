import type { components } from "./schema";

type Problem = components["schemas"]["ErrorModel"];

// ApiError keeps the status of a failed request and says what went wrong.
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, problem: Pick<Problem, "detail" | "errors">) {
    super(problem.errors?.[0]?.message ?? problem.detail ?? "The server refused this.");
    this.status = status;
  }
}

export function isApiError(error: unknown, status: number) {
  return error instanceof ApiError && error.status === status;
}
