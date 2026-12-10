import type { ReactNode } from "react";

// The OpenAPI document's text is markdown, and all it uses inline is `code`, which breaks where it must, as the
// pages' own does, rather than widening a phone's page.
export function Inline({ text }: { text: string }) {
  const parts: ReactNode[] = text.split("`").map((part, i) =>
    i % 2 === 1 ? (
      <code key={i} className="rounded-sm bg-muted px-1 py-0.5 font-mono text-[0.875em] wrap-anywhere text-foreground">
        {part}
      </code>
    ) : (
      part
    ),
  );
  return <>{parts}</>;
}
