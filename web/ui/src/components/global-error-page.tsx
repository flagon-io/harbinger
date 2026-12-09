"use client";

import { ErrorBoundaryPage } from "@harbinger/ui/components/error-state";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { Wordmark } from "@harbinger/ui/components/wordmark";
import { defaultBrand } from "@harbinger/ui/lib/brands";
import { fontVariables } from "@harbinger/ui/lib/fonts";

/**
 * An app's global-error.tsx, for when its root layout itself fails: this replaces the layout, so it brings its own
 * document, faces, brand and theme, and the lockup over the error, so it's still plainly Harbinger. The app's file
 * imports its own stylesheet and renders this. Without the layout there's no environment to read, so it never shows
 * the error itself: only its reference (ErrorBoundaryPage).
 */
export function GlobalErrorPage({ error, retry }: { error: unknown; retry: () => void }) {
  return (
    <html lang="en" className={fontVariables} data-brand={defaultBrand} suppressHydrationWarning>
      <body className="flex min-h-svh flex-col">
        <title>Something went wrong · Harbinger</title>
        <ThemeProvider>
          <header className="flex justify-center px-4 pt-16">
            <a href="/" className="flex text-3xl">
              <Wordmark markColor="var(--mark)" />
            </a>
          </header>
          <ErrorBoundaryPage error={error} retry={retry} />
        </ThemeProvider>
      </body>
    </html>
  );
}
