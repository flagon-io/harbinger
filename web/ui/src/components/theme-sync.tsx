"use client";

import { useTheme } from "next-themes";
import { useEffect } from "react";

import { preferenceCookie } from "@harbinger/config";

// Writes the theme chosen here to the cookie every site of this install reads (ThemeProvider), on cookieDomain, which
// the server read from the install's settings, or this host alone without one.
export function ThemeSync({ cookieDomain }: { cookieDomain?: string }) {
  const { theme } = useTheme();
  useEffect(() => {
    if (theme) {
      document.cookie = preferenceCookie("theme", theme, cookieDomain, location.protocol === "https:");
    }
  }, [theme, cookieDomain]);
  return null;
}
