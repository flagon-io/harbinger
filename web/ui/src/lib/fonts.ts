import { Azeret_Mono, Big_Shoulders, Schibsted_Grotesk } from "next/font/google";

// The faces every site uses, loaded by next/font (self-hosted and preloaded) into the variables globals.css reads:
// Schibsted Grotesk for text, the interface and the calm headings of reading surfaces; Big Shoulders, set in capitals,
// for marketing's headlines and the wordmark; Azeret Mono for code and IDs. Each is one variable file for every
// weight. Put `fontVariables` on <html>. The wordmark is Big Shoulders too, so it has no face of its own:
// --font-wordmark-face, set here, would give it one.
//
// Text and code swap in over a fallback whose metrics next/font adjusts to match, so nothing shifts. next/font has no
// metrics for Big Shoulders, and no system face is as condensed, so a headline or the wordmark drawn in a fallback
// would flash wide, then snap narrow: it waits for its own face instead (display: block, a moment at most, as it's
// preloaded and small).
const sans = Schibsted_Grotesk({ subsets: ["latin"], variable: "--font-sans-face" });
const display = Big_Shoulders({
  subsets: ["latin"],
  variable: "--font-display-face",
  display: "block",
  adjustFontFallback: false,
  fallback: ["Arial Narrow", "sans-serif"],
});
const mono = Azeret_Mono({ subsets: ["latin"], variable: "--font-mono-face" });

export const fontVariables = `${sans.variable} ${display.variable} ${mono.variable}`;
