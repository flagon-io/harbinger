import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { a11y } from "@harbinger/config/eslint.a11y";
import { tailwind } from "@harbinger/config/eslint.tailwind";

// Next's rules (React, hooks, Core Web Vitals) and its TypeScript set, with Tailwind's and jsx-a11y's strict set
// (web/config), as the app's.
export default defineConfig([
  ...nextVitals,
  ...nextTs,
  tailwind("app/globals.css"),
  a11y({ registered: true }),
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts"]),
]);
