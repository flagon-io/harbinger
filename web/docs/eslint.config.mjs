import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { a11y } from "@harbinger/config/eslint.a11y";
import { tailwind } from "@harbinger/config/eslint.tailwind";

// Next's rules (React, hooks, Core Web Vitals) and its TypeScript set, with Tailwind's and jsx-a11y's strict set
// (web/config). shadcn's InputOTP and Chart are imported through ours, which keep within the Content-Security-Policy:
// InputOTP is given the nonce, and Chart sets its colors without a style element. Code is highlighted in the brand's
// theme (components/code), never shadcn's generic one (lib/highlighter).
export default defineConfig([
  ...nextVitals,
  ...nextTs,
  tailwind("app/global.css"),
  a11y({ registered: true }),
  {
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "@harbinger/ui/components/ui/input-otp",
              message: "Import from @harbinger/ui/components/input-otp, which passes the nonce.",
            },
            {
              name: "@harbinger/ui/components/ui/chart",
              message: "Import from @harbinger/ui/components/chart, which sets the colors without a style element.",
            },
            {
              name: "@harbinger/ui/lib/highlighter",
              message: "Show code with @harbinger/ui/components/code, which highlights it in the brand's theme.",
            },
          ],
        },
      ],
    },
  },
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", ".source/**"]),
]);
