"use client";

import { useTheme } from "next-themes";
import { useEffect } from "react";

import { preferenceCookie } from "@harbinger/config";

// Writes the theme chosen here to the cookie every site of this environment reads (ThemeProvider).
export function ThemeSync() {
  const { theme } = useTheme();
  useEffect(() => {
    if (theme) {
      document.cookie = preferenceCookie("theme", theme, location.hostname, location.protocol === "https:");
    }
  }, [theme]);
  return null;
}
