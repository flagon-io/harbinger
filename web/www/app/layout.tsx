import type { Metadata, Viewport } from "next";
import { cookies, headers } from "next/headers";
import { connection } from "next/server";

import { cookieDomain, nonceHeader } from "@harbinger/config";
import { browserAnalytics } from "@harbinger/config/analytics";

import { ownUrl } from "@/lib/site";

import { Analytics } from "@harbinger/ui/lib/analytics-react";
import { CSPProvider } from "@harbinger/ui/components/csp-provider";
import { ErrorEnvironment } from "@harbinger/ui/components/error-state";
import { NavigationProgress } from "@harbinger/ui/components/navigation-progress";
import { SkipLink } from "@harbinger/ui/components/skip-link";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { pageColors } from "@harbinger/ui/lib/brand";
import { brandCookieName, chosenBrand } from "@harbinger/ui/lib/brands";
import { fontVariables } from "@harbinger/ui/lib/fonts";
import { chosenTheme, themeCookieName } from "@harbinger/ui/lib/theme";

import { siteMetadata } from "@harbinger/ui/lib/metadata";

import "./globals.css";

// The site's defaults (lib/metadata.ts), every address resolved against this environment's own: read as the page is
// served, never at build time, since one image runs in every environment.
export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return siteMetadata(ownUrl());
}

// The browser's own chrome in the page's background color, light or dark as the system is, and the schemes the page
// supports, so native controls match before the CSS loads.
export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: pageColors.light },
    { media: "(prefers-color-scheme: dark)", color: pageColors.dark },
  ],
  colorScheme: "light dark",
};

// The site brings its own frame ((site)/layout.tsx): its header and footer. The signed-in product is the app's
// (web/app), on a host of its own.
// Each page's content carries id="content", which the skip link, first on every page, points at.
//
// The brand is on <html> from the server too (lib/brands): the default, or on a machine of your own the one the
// preview cookie names. The theme chosen, light or dark, is on <html> from the server, read from its cookie, so the
// first frame is that choice before any script runs; auto puts nothing there, and the CSS follows the system
// (ThemeProvider).
// suppressHydrationWarning: the theme's script sets <html>'s class again before React hydrates, so the server's markup
// and the browser's can differ there on purpose.
//
// Every page is rendered per request, from the top: its Content-Security-Policy has a nonce of its own (proxy.ts),
// which every script on the page must carry, and a shell prerendered at build couldn't. So the layout reads the request
// before anything renders, and `instant = false` says no part of the page is static. Next puts the nonce on its own
// scripts; the theme's are ours to pass it to, and CSPProvider hands it to the components that write their own.
//
// Analytics start once the page is idle (@harbinger/ui/lib/analytics-react), with the settings read here as the page
// is served: none when the request carries Global Privacy Control.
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
        <ThemeProvider nonce={nonce} cookieDomain={cookieDomain(process.env)}>
          <CSPProvider nonce={nonce}>
            <Analytics settings={browserAnalytics(process.env, request)} />
            <ErrorEnvironment appEnv={process.env.APP_ENV}>{children}</ErrorEnvironment>
          </CSPProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
