"use client";

import { type ComponentType, createElement, lazy, type ReactNode, Suspense } from "react";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";
import { cn } from "@harbinger/ui/lib/utils";

// Each example's own chunk, loaded when a page shows it, never with the JavaScript every page loads first
// (examples.ts). Made once per name and kept, so each render of a preview is the same component, never a new one.
const examples = new Map<string, ComponentType>();
function example(name: string): ComponentType {
  let found = examples.get(name);
  if (!found) {
    found = lazy(() => import("./examples").then((m) => m.loadExample(name)));
    examples.set(name, found);
  }
  return found;
}

// A live example and its source, a tab each (Design system > Components). A page writes only the example's name;
// lib/remark-previews.ts adds its source, highlighted as the child and as text to copy, and the example itself is
// loaded from the same file. It renders in the page, not a frame, so it follows the site's theme and its portals (a
// dialog, a toast) open over the page as they would in the product. `not-prose` keeps the page's own type off it.
export function ComponentPreview({
  name,
  title,
  source = "",
  align = "center",
  children,
}: {
  /** the example: examples/<name>.tsx */
  name: string;
  /** a name for it over the tabs, in a grid of variants */
  title?: string;
  /** set by the plugin: the example's source, to copy */
  source?: string;
  /** where the example sits: centered (a control), or from the top left (a page's worth, a table) */
  align?: "center" | "start";
  /** set by the plugin: the example's source, highlighted */
  children?: ReactNode;
}) {
  return (
    <Tabs defaultValue="preview" className="gap-3" render={<figure />}>
      <div className="flex items-center gap-2">
        {title && <figcaption className="text-sm font-medium text-foreground">{title}</figcaption>}
        <TabsList variant="line" className="ms-auto">
          <TabsTrigger value="preview">Preview</TabsTrigger>
          <TabsTrigger value="code">Code</TabsTrigger>
        </TabsList>
        <CopyButton value={source} label="Copy the example's code" variant="ghost" size="icon-sm" />
      </div>
      <TabsContent
        value="preview"
        className={cn(
          // An example is never wider than its box (*:max-w-full): code in it scrolls on a phone, as it would in the product.
          "flex min-h-32 w-full flex-wrap gap-4 rounded-xl border bg-background p-4 text-sm not-prose *:max-w-full not-in-data-[slot=variants]:min-h-56 not-in-data-[slot=variants]:p-6 sm:not-in-data-[slot=variants]:p-10",
          align === "center" ? "items-center justify-center" : "flex-col items-stretch",
        )}
      >
        <Suspense fallback={<Spinner data-preview-loading className="m-auto text-muted-foreground" />}>
          {createElement(example(name))}
        </Suspense>
      </TabsContent>
      <TabsContent value="code" className="min-w-0 *:mt-0 *:max-h-120">
        {children}
      </TabsContent>
    </Tabs>
  );
}
