"use client";

import { ThemeToggle, useThemeChoice } from "@harbinger/ui/components/theme-toggle";

// What ThemeProvider keeps: the theme chosen, here read with useThemeChoice and changed with ThemeToggle. Only the
// browser knows it, so the server and the first render say nothing rather than something that may be wrong.
export default function ThemeProviderDemo() {
  const { theme } = useThemeChoice();
  return (
    <div className="flex items-center gap-3 rounded-lg border py-2 ps-4 pe-2">
      <p>
        {theme === null ? (
          "Reading the theme…"
        ) : (
          <>
            Chosen: <strong className="font-medium">{theme === "system" ? "auto" : theme}</strong>
          </>
        )}
      </p>
      <ThemeToggle size="icon-sm" />
    </div>
  );
}
