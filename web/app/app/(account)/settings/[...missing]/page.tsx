import type { Metadata } from "next";
import { notFound } from "next/navigation";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

// It never renders, only calls notFound(): nothing to check for an instant navigation.
export const instant = false;

// Any address under your settings that matches no page: the settings' 404 (not-found.tsx beside the layout), inside
// their sidebar, so you carry on from where you are.
export default function Missing(): never {
  notFound();
}
