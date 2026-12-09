import { ThemeProvider as NextThemesProvider } from "next-themes";
import type { ReactNode } from "react";

import { preferenceCookieName } from "@harbinger/config";

import { ThemeSync } from "./theme-sync";

// Light, dark or auto, auto the default: until someone picks, the page follows the system, and changes with it.
// next-themes puts `.dark` (and color-scheme) on <html> from a script that runs before the page paints, so there's
// never a flash of the wrong theme; <html> needs suppressHydrationWarning, since the server can't know the class.
// Colors don't animate while it switches.
//
// next-themes keeps the choice in localStorage, which is each site's own. The choice is also kept in a cookie on the
// environment's parent domain (ThemeSync), shared by www, the docs and every workspace's subdomain; the script below
// copies it into localStorage before next-themes' script reads it, so a choice made on one site holds on the others
// from their first paint.
//
// Both scripts are inline, so both carry the response's nonce, or its Content-Security-Policy refuses them
// (contentSecurityPolicy in @harbinger/config): the layout reads it from the request (nonceHeader) and passes it here.
const theme = preferenceCookieName("theme");
const adopt = `try{var m=document.cookie.match(/(?:^|; )${theme}=([^;]*)/);if(m)localStorage.setItem("theme",decodeURIComponent(m[1]))}catch(e){}`;

export function ThemeProvider({ children, nonce }: { children: ReactNode; nonce?: string }) {
  return (
    <>
      <script nonce={nonce} dangerouslySetInnerHTML={{ __html: adopt }} />
      <NextThemesProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange nonce={nonce}>
        <ThemeSync />
        {children}
      </NextThemesProvider>
    </>
  );
}
