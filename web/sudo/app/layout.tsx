import type { Metadata, Viewport } from "next";
import { cookies, headers } from "next/headers";
import { connection } from "next/server";

import { nonceHeader } from "@harbinger/config";
import { CSPProvider } from "@harbinger/ui/components/csp-provider";
import { ErrorEnvironment } from "@harbinger/ui/components/error-state";
import { NavigationProgress } from "@harbinger/ui/components/navigation-progress";
import { SkipLink } from "@harbinger/ui/components/skip-link";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { pageColors } from "@harbinger/ui/lib/brand";
import { brandCookieName, chosenBrand } from "@harbinger/ui/lib/brands";
import { fontVariables } from "@harbinger/ui/lib/fonts";
import { chosenTheme, themeCookieName } from "@harbinger/ui/lib/theme";

import { sudoUrl } from "@/lib/session";

import "./globals.css";

// The console's address resolves every other (SUDO_PUBLIC_URL), read as the page is served, never at build time,
// since one image runs in every install. No page of it is for search, in any environment.
export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return {
    metadataBase: new URL(sudoUrl(process.env)),
    title: { default: "Operators' console", template: "%s · Harbinger operators" },
    applicationName: "Harbinger",
    robots: { index: false, follow: false },
  };
}

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: pageColors.light },
    { media: "(prefers-color-scheme: dark)", color: pageColors.dark },
  ],
  colorScheme: "light dark",
};

// The console's root, as the app's (web/app/app/layout.tsx): the brand and the chosen theme on <html> from the server,
// so the first frame is that choice before any script runs; each page rendered per request, for its
// Content-Security-Policy's nonce (proxy.ts), which `instant = false` says. No analytics: nothing an operator looks at
// leaves the install. The theme is the one the install's sites share, read from its cookie, and kept on this host
// alone when it's changed here.
export const instant = false;

export default async function RootLayout({ children }: LayoutProps<"/">) {
  const request = await headers();
  const nonce = request.get(nonceHeader) ?? undefined;
  const jar = await cookies();
  const theme = chosenTheme(jar.get(themeCookieName)?.value);
  const brand = chosenBrand(jar.get(brandCookieName)?.value, process.env.APP_ENV);
  return (
    <html
      lang="en"
      className={theme ? `${fontVariables} ${theme}` : fontVariables}
      data-brand={brand}
      suppressHydrationWarning
    >
      <body className="flex min-h-svh flex-col">
        <SkipLink />
        <NavigationProgress />
        <ThemeProvider nonce={nonce}>
          <CSPProvider nonce={nonce}>
            <ErrorEnvironment appEnv={process.env.APP_ENV}>{children}</ErrorEnvironment>
          </CSPProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
