import type { ComponentType } from "react";

// Every example under examples/, a chunk each: the bundler makes the map of them from this one import. This module is
// itself loaded only once a page shows a preview (preview.tsx), so neither the map nor any example is in the
// JavaScript every page loads first.
export function loadExample(name: string): Promise<{ default: ComponentType }> {
  return import(`../../examples/${name}.tsx`);
}
