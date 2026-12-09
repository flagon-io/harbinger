import { cn } from "cn";
import type { ComponentProps } from "react";

/**
 * Where something is loading: busy, and said once to a screen reader ("Loading…"). Inside go the shapes of what will
 * replace it (skeletons, which are empty and never read) and any of its words that are known already, such as a page's
 * title, which are read as they will be. Give it the classes of what replaces it, so everything inside sits where the
 * real thing will.
 */
export function LoadingRegion({ label = "Loading…", children, ...props }: ComponentProps<"div"> & { label?: string }) {
  return (
    <div aria-busy="true" data-slot="loading-region" {...props}>
      <span role="status" className="sr-only">
        {label}
      </span>
      {children}
    </div>
  );
}

/**
 * A line of text while it loads, exactly as tall as that line: inside the text's own element (a heading, a cell), or
 * given its classes (its size and leading), it takes that line's height, from the same font, and draws its bar inside
 * it. Its width is a class too (w-40, w-2/3). A span, so it goes wherever text does, a heading included; its bar is
 * drawn as Skeleton draws its own.
 */
export function SkeletonText({ className, ...props }: ComponentProps<"span">) {
  return (
    <span aria-hidden data-slot="skeleton-text" className={cn("relative block max-w-full", className)} {...props}>
      {/* A zero-width space: a line of the text's height, with nothing to see. */}
      &#8203;
      <span
        data-slot="skeleton"
        className="bg-muted absolute inset-x-0 top-1/2 h-[0.75em] -translate-y-1/2 animate-pulse rounded-md"
      />
    </span>
  );
}
