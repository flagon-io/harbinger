import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { tailwind } from "@harbinger/config/eslint.tailwind";

// Next's rules (React, hooks, accessibility, Core Web Vitals) and its TypeScript set, with Tailwind's (web/config).
export default defineConfig([
  ...nextVitals,
  ...nextTs,
  tailwind("app/global.css"),
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", ".source/**"]),
]);
