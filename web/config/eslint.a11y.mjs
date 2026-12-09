import jsxA11y from "eslint-plugin-jsx-a11y";

// jsx-a11y's strict rules, all errors so `make lint` fails on them: what can be told about accessibility from the JSX
// alone (alt text, labels, roles and their ARIA, interactive elements a keyboard can reach). In the apps, Next's own
// config has already registered the plugin, under its own copy, and turned on a handful of its rules as warnings:
// `registered` uses that one, since ESLint refuses a second, and these rules replace Next's. shadcn's files (web/ui's
// components/ui) are never linted, so never edited for it: what they need is wrapped.
//
// Two are off, as they can't see the content of an element passed as a component's `render` prop (Base UI's way of
// making a menu item a link, <DropdownMenuItem render={<a href={docs} />}>Docs</DropdownMenuItem>), and would flag
// every one. The axe scan (web/a11y) checks the same thing in the page itself: every link and heading has a name.
// no-autofocus waits for where autofocus belongs to be settled, in its own change.
export function a11y({ registered = false } = {}) {
  return {
    files: ["**/*.{ts,tsx}"],
    ...(registered ? {} : { plugins: { "jsx-a11y": jsxA11y } }),
    rules: {
      ...jsxA11y.flatConfigs.strict.rules,
      "jsx-a11y/anchor-has-content": "off",
      "jsx-a11y/heading-has-content": "off",
      "jsx-a11y/no-autofocus": "off",
    },
  };
}
