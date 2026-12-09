import betterTailwindcss from "eslint-plugin-better-tailwindcss";

// The Tailwind rules every web app lints with, all errors so `make lint` fails on them: classes in their canonical
// form (max-w-88, never max-w-[22rem]; Tailwind's own canonicalization, so the editor's suggestions agree), and none
// unknown, conflicting, duplicated or deprecated. Their order is Prettier's (prettier-plugin-tailwindcss).
// `entryPoint` is the app's stylesheet: Tailwind v4 has no config file, so that's where the plugin reads the theme.
export function tailwind(entryPoint) {
  return {
    files: ["**/*.{ts,tsx}"],
    plugins: { "better-tailwindcss": betterTailwindcss },
    settings: { "better-tailwindcss": { entryPoint } },
    rules: {
      "better-tailwindcss/enforce-canonical-classes": "error",
      "better-tailwindcss/no-unknown-classes": "error",
      "better-tailwindcss/no-conflicting-classes": "error",
      "better-tailwindcss/no-duplicate-classes": "error",
      "better-tailwindcss/no-deprecated-classes": "error",
    },
  };
}
