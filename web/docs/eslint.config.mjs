import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";
import { tailwind } from "@harbinger/config/eslint.tailwind";

// Next's rules (React, hooks, accessibility, Core Web Vitals) and its TypeScript set, with Tailwind's (web/config).
// shadcn's InputOTP is imported through ours, which gives it the Content-Security-Policy's nonce.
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
          ],
        },
      ],
    },
  },
  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", ".source/**"]),
]);
