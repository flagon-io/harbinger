"use client";

import { useEffect } from "react";

import { ErrorState, errorReference } from "@harbinger/ui/components/error-state";
import { analytics } from "@harbinger/ui/lib/analytics";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { defaultBrand } from "@harbinger/ui/lib/brands";
import { fontVariables } from "@harbinger/ui/lib/fonts";

import "./globals.css";

// When the root layout itself fails: this replaces it, so it brings its own document, styles, faces and theme.
// Without it, Next.js serves its built-in page, painted from the OS's color scheme rather than the theme.
// What it caught is logged in the browser and reported to PostHog.
export default function GlobalError({ error, retry }: { error: unknown; retry: () => void }) {
  useEffect(() => {
    console.error(error);
    analytics.captureException(error);
  }, [error]);
  return (
    <html lang="en" className={fontVariables} data-brand={defaultBrand} suppressHydrationWarning>
      <body className="flex min-h-svh flex-col">
        <title>Something went wrong</title>
        <ThemeProvider>
          <ErrorState reference={errorReference(error)} onRetry={retry} />
        </ThemeProvider>
      </body>
    </html>
  );
}
