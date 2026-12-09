"use client";

import { usePathname } from "next/navigation";

import { cn } from "@harbinger/ui/lib/utils";

/** The longest path shown in full: past it, the start and an ellipsis, so a pasted wall of text can't fill the page. */
export const pathLimit = 80;

/** A path as a 404 shows it: as the browser sent it (still percent-encoded), cut to pathLimit characters. */
export function shownPath(path: string): string {
  return path.length > pathLimit ? `${path.slice(0, pathLimit - 1)}…` : path;
}

/**
 * The address a 404 was asked for, in the code face, so the person can see what they typed or followed. React escapes
 * it as text; it's never a link, and never decoded, so nothing in it can pose as words of the page.
 */
export function RequestedPath({ className }: { className?: string }) {
  const path = usePathname();
  if (!path) return null;
  return (
    <p className={cn("text-muted-foreground max-w-full text-sm", className)}>
      Nothing is at{" "}
      <code className="bg-muted text-foreground inline-block max-w-full truncate rounded-sm px-1.5 py-0.5 align-bottom font-mono">
        {shownPath(path)}
      </code>
    </p>
  );
}
