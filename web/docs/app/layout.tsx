import type { Metadata, Viewport } from "next";
import { headers } from "next/headers";
import { connection } from "next/server";

import { comingSoon, nonceHeader } from "@harbinger/config";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";

import { CSPProvider } from "@harbinger/ui/components/csp-provider";
import { SkipLink } from "@harbinger/ui/components/skip-link";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { TooltipProvider } from "@harbinger/ui/components/ui/tooltip";
import { pageColors } from "@harbinger/ui/lib/brand";
import { fontVariables } from "@harbinger/ui/lib/fonts";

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

// suppressHydrationWarning: the theme's class is set on <html> before React hydrates (ThemeProvider). The theme's
// inline scripts carry this response's nonce (proxy.ts), or its Content-Security-Policy refuses them, and so do the
// scripts and styles components write themselves (CSPProvider).
export default async function Layout({ children }: LayoutProps<"/">) {
  const nonce = (await headers()).get(nonceHeader) ?? undefined;
  return (
    <html lang="en" className={fontVariables} suppressHydrationWarning>
      <body className="flex min-h-svh flex-col">
        <SkipLink />
        <ThemeProvider nonce={nonce}>
          <CSPProvider nonce={nonce}>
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
          </CSPProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
