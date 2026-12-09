import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { tailwind } from "@harbinger/config/eslint.tailwind";

// Next's rules (React, hooks, accessibility, Core Web Vitals) and its TypeScript set, with Tailwind's (web/config).
// shadcn's InputOTP and Chart are imported through ours, which keep within the Content-Security-Policy: InputOTP is
// given the nonce, and Chart sets its colors without a style element.
export default defineConfig([
  ...nextVitals,
  ...nextTs,
  tailwind("app/global.css"),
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
          ],
        },
      ],
    },
  },
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", ".source/**"]),
]);
