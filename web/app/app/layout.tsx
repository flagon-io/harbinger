import type { Metadata, Viewport } from "next";
import { cookies, headers } from "next/headers";
import { connection } from "next/server";

import { loadEnvironment, nonceHeader, siteUrls } from "@harbinger/config";
import { browserAnalytics } from "@harbinger/config/analytics";

import { Analytics } from "@harbinger/ui/lib/analytics-react";
import { CSPProvider } from "@harbinger/ui/components/csp-provider";
import { SkipLink } from "@harbinger/ui/components/skip-link";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { pageColors } from "@harbinger/ui/lib/brand";
import { brandCookieName, chosenBrand } from "@harbinger/ui/lib/brands";
import { fontVariables } from "@harbinger/ui/lib/fonts";
import { chosenTheme, themeCookieName } from "@harbinger/ui/lib/theme";

import "./globals.css";

const name = "Harbinger";

// The app's defaults, every address resolved against this environment's app: read as the page is served, never at
// build time, since one image runs in every environment. A page's title is its own; the template adds the name.
export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return {
    metadataBase: new URL(siteUrls(loadEnvironment(process.env)).app),
    title: { default: name, template: `%s · ${name}` },
    applicationName: name,
  };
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

// The signed-in product's root, as www's is the site's (web/www/app/layout.tsx), and for the same reasons: the brand
// and the chosen theme on <html> from the server, so the first frame is that choice before any script runs; each page
// rendered per request, from the top, for its Content-Security-Policy's nonce (proxy.ts), which `instant = false`
// says; and analytics once the page is idle, every word masked in session replay, since every page here is someone's
// own.
export const instant = false;

export default async function RootLayout({ children }: LayoutProps<"/">) {
  const nonce = (await headers()).get(nonceHeader) ?? undefined;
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
        <ThemeProvider nonce={nonce}>
          <CSPProvider nonce={nonce}>
            <Analytics settings={browserAnalytics(process.env)} maskAllText />
            {children}
          </CSPProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
