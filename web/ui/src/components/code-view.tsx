"use client";

import { useEffect, useRef, useState, type ReactNode, type RefObject } from "react";

import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockLine,
  CodeBlockTitle,
} from "@harbinger/ui/components/ui/code-block";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";
import { syntaxClass, type SyntaxToken } from "@harbinger/ui/lib/syntax";
import { cn } from "@harbinger/ui/lib/utils";

/** One body of code: its tab's name (when there are several), the text the copy button copies, and its lines. */
export type CodePane = { label: string; code: string; lines: ReactNode };

/**
 * The frame every code block in the design system shares, on shadcn's Code Block (its look is globals.css's
 * code-block-frame): a header with the block's title after the module's square, a tab for each pane when there are
 * several, and the copy button, which copies the pane that's showing and never sits over the code. The code scrolls
 * sideways in its own box, never the page; while it overflows, that box is a labeled region that takes focus, so the
 * arrow keys can scroll it, and one that fits is no tab stop. Highlighting happens before this: components/code.tsx
 * highlights on the server and hands it the lines, so it's the same for a client component's code.
 */
export function CodeView({
  title,
  panes,
  copy = true,
  className,
}: {
  /** what the code is, as the header's label shows it: "Request", "Response · 201", a language's name */
  title: string;
  panes: CodePane[];
  /** whether there's a copy button: off where the page already has one for the same code */
  copy?: boolean;
  className?: string;
}) {
  const [active, setActive] = useState(panes[0]?.label ?? "");
  const showing = panes.find((p) => p.label === active) ?? panes[0];
  const tabbed = panes.length > 1;

  const header = (
    <CodeBlockHeader>
      <CodeBlockTitle>{title}</CodeBlockTitle>
      {tabbed && (
        <TabsList variant="line" className="ms-auto h-10 gap-0 p-0">
          {panes.map((p) => (
            <TabsTrigger
              key={p.label}
              value={p.label}
              className="text-muted-foreground after:bg-brand data-active:text-foreground h-full flex-none rounded-none px-2.5 text-xs group-data-horizontal/tabs:after:bottom-0"
            >
              {p.label}
            </TabsTrigger>
          ))}
        </TabsList>
      )}
      {copy && showing && (
        <CodeBlockActions className={cn("my-0 me-0", tabbed && "ms-1")}>
          <CodeBlockCopyButton value={showing.code} />
        </CodeBlockActions>
      )}
    </CodeBlockHeader>
  );

  return (
    <CodeBlock className={cn("text-xs sm:text-sm", className)}>
      {tabbed ? (
        <Tabs value={active} onValueChange={(v) => setActive(String(v))} className="gap-0">
          {header}
          {panes.map((p) => (
            // No tab stop of its own: the code in it is one when it scrolls, and plain text to read when it fits.
            <TabsContent key={p.label} value={p.label} tabIndex={-1} className="min-w-0">
              <CodeScroll label={`${title}, ${p.label}`}>{p.lines}</CodeScroll>
            </TabsContent>
          ))}
        </Tabs>
      ) : (
        <>
          {header}
          {showing && (
            <div className="min-w-0">
              <CodeScroll label={title}>{showing.lines}</CodeScroll>
            </div>
          )}
        </>
      )}
    </CodeBlock>
  );
}

/** Highlighted lines (lib/highlight's tokens), each token in its role's color. */
export function CodeLines({ lines }: { lines: SyntaxToken[][] }) {
  return lines.map((line, i) => (
    <CodeBlockLine key={i}>
      {line.map((t, j) => (
        <span key={j} className={syntaxClass[t.role]}>
          {t.content}
        </span>
      ))}
    </CodeBlockLine>
  ));
}

function useOverflows(ref: RefObject<HTMLElement | null>): boolean {
  // Rendered as a region, so it scrolls by keyboard before the page runs; measured once it does, and on every resize.
  const [overflows, setOverflows] = useState(true);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setOverflows(el.scrollWidth > el.clientWidth);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    if (el.firstElementChild) observer.observe(el.firstElementChild);
    return () => observer.disconnect();
  }, [ref]);
  return overflows;
}

function CodeScroll({ label, children }: { label: string; children: ReactNode }) {
  const ref = useRef<HTMLPreElement>(null);
  const overflows = useOverflows(ref);
  return (
    <CodeBlockContent
      ref={ref}
      className="focus-visible:ring-ring/50 focus-visible:ring-3 focus-visible:ring-inset"
      {...(overflows ? { tabIndex: 0, role: "region", "aria-label": label } : { tabIndex: undefined })}
    >
      {children}
    </CodeBlockContent>
  );
}
