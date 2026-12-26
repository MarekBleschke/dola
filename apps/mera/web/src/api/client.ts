import createClient from "openapi-fetch";
import type { paths } from "./schema.d";

export const client = createClient<paths>({ baseUrl: "/api", cache: "no-store" });
