import { preferenceCookieName } from "@harbinger/config";

/** The cookie the theme chosen is kept in, shared by every site of an environment (ThemeSync writes it). */
export const themeCookieName = preferenceCookieName("theme");

/**
 * The theme someone chose, read from their theme cookie, for the server to put on <html> as its class: light or dark,
 * so the page's first frame is that choice before any script runs. Auto, or no choice yet, is undefined: <html> gets
 * no class, and globals.css follows the system's own setting (prefers-color-scheme), never a guessed default.
 */
export function chosenTheme(cookie: string | undefined): "light" | "dark" | undefined {
  return cookie === "light" || cookie === "dark" ? cookie : undefined;
}
