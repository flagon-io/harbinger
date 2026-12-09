import { defineConfig, globalIgnores } from "eslint/config";
import tseslint from "typescript-eslint";

import { a11y } from "@harbinger/config/eslint.a11y";
import { tailwind } from "@harbinger/config/eslint.tailwind";

// @harbinger/ui is shadcn's components as its CLI writes them, and ours beside them. Ours follow the Tailwind and
// jsx-a11y rules every web package shares; shadcn's are left exactly as written, so `shadcn add --overwrite` updates
// them cleanly (README.md). TypeScript's parser reads them.
export default defineConfig([
  globalIgnores(["src/components/ui/", "src/hooks/", "src/lib/utils.ts", "src/lib/highlighter.tsx"]),
  {
    files: ["src/**/*.{ts,tsx}"],
    languageOptions: { parser: tseslint.parser },
    ...tailwind("src/styles/globals.css"),
  },
  { ...a11y(), files: ["src/**/*.{ts,tsx}"] },
]);
