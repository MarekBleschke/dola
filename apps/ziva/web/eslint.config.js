import js from "@eslint/js";
import { sharedWidgetsOnly } from "@marekbleschke/ui/lint";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist", "playwright-report", "test-results", "src/api/schema.d.ts"] },
  js.configs.recommended,
  ...tseslint.configs.strict,
  reactHooks.configs.flat.recommended,
  { languageOptions: { globals: globals.browser } },
  sharedWidgetsOnly("error"),
  {
    // ui holds generic pieces only: from outside its folder it may import the
    // API client and the app-wide files at the source root, nothing else.
    files: ["src/ui/**"],
    rules: {
      "no-restricted-imports": ["error", {
        patterns: [{ regex: "^\\.\\./(?!api/).*/", message: "ui may not import a feature folder or offline." }],
      }],
    },
  },
);
