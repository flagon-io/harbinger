import type { ReactNode } from "react";

// The OpenAPI document's text is markdown, and all it uses inline is `code`.
export function Inline({ text }: { text: string }) {
  const parts: ReactNode[] = text.split("`").map((part, i) =>
    i % 2 === 1 ? (
      <code key={i} className="rounded-sm bg-muted px-1 py-0.5 font-mono text-[0.875em] text-foreground">
        {part}
      </code>
    ) : (
      part
    ),
  );
  return <>{parts}</>;
}
