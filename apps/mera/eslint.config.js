import js from "@eslint/js";
import { sharedWidgetsOnly } from "@marekbleschke/ui/lint";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["web/dist", "web/playwright-report", "web/test-results", "web/src/api/schema.d.ts"] },
  js.configs.recommended,
  ...tseslint.configs.strict,
  reactHooks.configs.flat.recommended,
  { languageOptions: { globals: { ...globals.browser, ...globals.node } } },
  sharedWidgetsOnly("error"),
);
