import type { Metadata, Viewport } from "next";
import { headers } from "next/headers";
import { connection } from "next/server";

import { loadEnvironment, nonceHeader, siteUrls } from "@harbinger/config";

import { CSPProvider } from "@harbinger/ui/components/csp-provider";
import { SkipLink } from "@harbinger/ui/components/skip-link";
import { ThemeProvider } from "@harbinger/ui/components/theme-provider";
import { pageColors } from "@harbinger/ui/lib/brand";
import { fontVariables } from "@harbinger/ui/lib/fonts";

import { siteMetadata } from "@/lib/metadata";

import "./globals.css";

// The site's defaults (lib/metadata.ts), every address resolved against this environment's own: read as the page is
// served, never at build time, since one image runs in every environment.
export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return siteMetadata(siteUrls(loadEnvironment(process.env)).www);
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

// Each part of the app brings its own frame: the site's header ((site)/layout.tsx), a workspace's sidebar
// ([workspace]/(workspace)/layout.tsx), the same account menu in both.
// Each page's content carries id="content", which the skip link, first on every page, points at.
//
// suppressHydrationWarning: the theme's class is set on <html> before React hydrates (ThemeProvider), so the server's
// markup and the browser's differ there on purpose.
//
// Every page is rendered per request, from the top: its Content-Security-Policy has a nonce of its own (proxy.ts),
// which every script on the page must carry, and a shell prerendered at build couldn't. So the layout reads the request
// before anything renders, and `instant = false` says no part of the page is static. Next puts the nonce on its own
// scripts; the theme's are ours to pass it to, and CSPProvider hands it to the components that write their own.
export const instant = false;

export default async function RootLayout({ children }: LayoutProps<"/">) {
  const nonce = (await headers()).get(nonceHeader) ?? undefined;
  return (
    <html lang="en" className={fontVariables} suppressHydrationWarning>
      <body className="flex min-h-svh flex-col">
        <SkipLink />
        <ThemeProvider nonce={nonce}>
          <CSPProvider nonce={nonce}>{children}</CSPProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
