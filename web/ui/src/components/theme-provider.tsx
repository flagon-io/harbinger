import { ThemeProvider as NextThemesProvider } from "next-themes";
import type { ReactNode } from "react";

import { ThemeSync } from "@harbinger/ui/components/theme-sync";
import { themeCookieName } from "@harbinger/ui/lib/theme";

// Light, dark or auto, auto the default: until someone picks, the page follows the system, and changes with it.
// next-themes puts `.light` or `.dark` (and color-scheme) on <html> from an inline script, but that script sits in the
// body, and a streamed page can paint its first frame before the body's scripts have run. So the first frame never
// waits on it: with no class, globals.css follows the system (prefers-color-scheme), which is auto; and an explicit
// choice is on <html> from the server, which reads it from the cookie below (chosenTheme in lib/theme.ts, in each
// root layout). Both hold with JavaScript off. <html> needs suppressHydrationWarning, since the script changes its
// class before React hydrates. Colors don't animate while it switches.
//
// next-themes keeps the choice in localStorage, which is each site's own. The choice is also kept in a cookie on the
// install's shared domain (ThemeSync, on cookieDomain from @harbinger/config, which the layout reads and passes here),
// shared by www, the app, the docs and every workspace's subdomain; the script below copies it into localStorage
// before next-themes' script reads it, so a choice made on one site holds on the others from their first paint.
//
// Both scripts are inline, so both carry the response's nonce, or its Content-Security-Policy refuses them
// (contentSecurityPolicy in @harbinger/config): the layout reads it from the request (nonceHeader) and passes it here.
const adopt = `try{var m=document.cookie.match(/(?:^|; )${themeCookieName}=([^;]*)/);if(m)localStorage.setItem("theme",decodeURIComponent(m[1]))}catch(e){}`;

export function ThemeProvider({
  children,
  nonce,
  cookieDomain,
}: {
  children: ReactNode;
  nonce?: string;
  cookieDomain?: string;
}) {
  return (
    <>
      <script nonce={nonce} dangerouslySetInnerHTML={{ __html: adopt }} />
      <NextThemesProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange nonce={nonce}>
        <ThemeSync cookieDomain={cookieDomain} />
        {children}
      </NextThemesProvider>
    </>
  );
}
