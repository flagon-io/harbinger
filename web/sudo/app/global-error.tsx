"use client";

import { GlobalErrorPage } from "@harbinger/ui/components/global-error-page";

import "./globals.css";

// When the root layout itself fails: GlobalErrorPage brings its own document, faces and theme, over this stylesheet.
export default GlobalErrorPage;
