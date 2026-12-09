import type { Metadata } from "next";
import { notFound } from "next/navigation";

export const metadata: Metadata = { title: "Page not found", robots: { index: false } };

// It never renders, only calls notFound(): nothing to check for an instant navigation.
export const instant = false;

// Any address under a workspace that matches no page: the workspace's 404 (not-found.tsx beside the layout), inside its
// sidebar and header, for its members only. The layout has already given anyone else the app's own 404, the same as
// for a workspace that doesn't exist.
export default function Missing(): never {
  notFound();
}
