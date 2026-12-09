import { Azeret_Mono, Big_Shoulders, Schibsted_Grotesk } from "next/font/google";

// Every brand's faces, loaded by next/font (self-hosted and preloaded), each into a variable named for its brand, which
// that brand's file in themes/ reads (--face-sans and the rest); so a brand's faces are its own choice, and two brands'
// can be loaded side by side. next/font needs each face loaded here, at the top of a module, so a new brand's faces are
// added here too. Put `fontVariables` on <html>.
//
// Flare: Schibsted Grotesk for text, the interface and the calm headings of reading surfaces; Big Shoulders, set in
// capitals, for marketing's headlines and the wordmark; Azeret Mono for code and IDs. Each is one variable file for
// every weight. Text and code swap in over a fallback whose metrics next/font adjusts to match, so nothing shifts.
// next/font has no metrics for Big Shoulders, and no system face is as condensed, so a headline or the wordmark drawn
// in a fallback would flash wide, then snap narrow: it waits for its own face instead (display: block, a moment at
// most, as it's preloaded and small).
const flareSans = Schibsted_Grotesk({ subsets: ["latin"], variable: "--font-flare-sans" });
const flareDisplay = Big_Shoulders({
  subsets: ["latin"],
  variable: "--font-flare-display",
  display: "block",
  adjustFontFallback: false,
  fallback: ["Arial Narrow", "sans-serif"],
});
const flareMono = Azeret_Mono({ subsets: ["latin"], variable: "--font-flare-mono" });

export const fontVariables = `${flareSans.variable} ${flareDisplay.variable} ${flareMono.variable}`;
