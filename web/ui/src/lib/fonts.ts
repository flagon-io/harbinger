import { Cormorant_Garamond, Inter, JetBrains_Mono, Source_Serif_4 } from "next/font/google";

// The faces every site uses, loaded by next/font (self-hosted, no layout shift) into the variables globals.css reads:
// Inter for text, Source Serif 4 for titles, JetBrains Mono for code, and Cormorant Garamond SemiBold for the one word
// the wordmark sets (Wordmark). Put `fontVariables` on <html>.
const sans = Inter({ subsets: ["latin"], variable: "--font-sans-face" });
const display = Source_Serif_4({ subsets: ["latin"], variable: "--font-display-face" });
const mono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono-face" });
const wordmark = Cormorant_Garamond({ subsets: ["latin"], weight: "600", variable: "--font-wordmark-face" });

export const fontVariables = `${sans.variable} ${display.variable} ${mono.variable} ${wordmark.variable}`;
