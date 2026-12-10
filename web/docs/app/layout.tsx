import type { Metadata, Viewport } from "next";
import { cookies, headers } from "next/headers";
import { connection } from "next/server";

import { comingSoon, cookieDomain, nonceHeader } from "@harbinger/config";
import { browserAnalytics } from "@harbinger/config/analytics";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";

import { Analytics } from "@harbinger/ui/lib/analytics-react";
import { CSPProvider } from "@harbinger/ui/components/csp-provider";
import { ErrorEnvironment } from "@harbinger/ui/components/error-state";
import { NavigationProgress } from "@harbinger/ui/components/navigation-progress";
import { SkipLink } from "@harbinger/ui/components/skip-link";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { TooltipProvider } from "@harbinger/ui/components/ui/tooltip";
import { pageColors } from "@harbinger/ui/lib/brand";
import { brandCookieName, chosenBrand } from "@harbinger/ui/lib/brands";
import { fontVariables } from "@harbinger/ui/lib/fonts";
import { chosenTheme, themeCookieName } from "@harbinger/ui/lib/theme";

import { Footer } from "@/components/site/footer";
import { Header } from "@/components/site/header";
import { siteMetadata } from "@/lib/metadata";
import { urls } from "@/lib/site";

import "./global.css";

// The site's defaults (lib/metadata.ts), every address resolved against this environment's own: read as the page is
// served, never at build time, since one image runs in every environment.
export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return siteMetadata(urls().docs);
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

// Every page renders as it's served: which sections show depends on the environment this server runs in (lib/team.ts),
// and one image runs in every environment.
export const dynamic = "force-dynamic";

// The brand is on <html> from the server too (lib/brands): the default, or on a machine of your own the one the
// preview cookie names. The theme chosen, light or dark, is on <html> from the server, read from its cookie, so the
// first frame is that choice before any script runs; auto puts nothing there, and the CSS follows the system
// (ThemeProvider).
// suppressHydrationWarning: the theme's script sets <html>'s class again before React hydrates. The theme's
// inline scripts carry this response's nonce (proxy.ts), or its Content-Security-Policy refuses them, and so do the
// scripts and styles components write themselves (CSPProvider). Analytics start once the page is idle
// (@harbinger/ui/lib/analytics-react), with the settings read here as the page is served: none when the request carries Global Privacy
// Control.
export default async function Layout({ children }: LayoutProps<"/">) {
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
            <ErrorEnvironment appEnv={process.env.APP_ENV}>
              <TooltipProvider>
                {/* Coming soon, the page alone: no header, no sections, nothing to find the docs by. */}
                {comingSoon(process.env) ? (
                  <ComingSoon />
                ) : (
                  <>
                    <Header />
                    {/* Grows to fill the screen, so the footer always sits at the bottom of it however short the page. */}
                    <div className="flex flex-1 flex-col">{children}</div>
                    <Footer />
                  </>
                )}
              </TooltipProvider>
            </ErrorEnvironment>
          </CSPProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
