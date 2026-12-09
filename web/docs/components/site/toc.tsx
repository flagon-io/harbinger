"use client";

import { AnchorProvider, type TableOfContents, TOCItem, useActiveAnchor } from "fumadocs-core/toc";
import { TextAlignStartIcon } from "lucide-react";

import { cn } from "@harbinger/ui/lib/utils";

import { SideScroll } from "./columns";

// "On this page": the page's headings, the one in view in the brand's color; a long list scrolls on its own.
export function Toc({ toc }: { toc: TableOfContents }) {
  if (toc.length === 0) return null;
  return (
    <AnchorProvider toc={toc} single>
      <SideScroll>
        <nav aria-label="On this page" className="flex flex-col gap-3 text-sm">
          <p className="flex items-center gap-2 font-medium text-foreground">
            <TextAlignStartIcon className="size-4" /> On this page
          </p>
          <Items toc={toc} />
        </nav>
      </SideScroll>
    </AnchorProvider>
  );
}

function Items({ toc }: { toc: TableOfContents }) {
  const active = useActiveAnchor();
  return (
    <ul className="flex flex-col gap-1">
      {toc.map((item) => (
        <li key={item.url} style={{ paddingInlineStart: `${Math.max(0, item.depth - 2) * 0.75}rem` }}>
          <TOCItem
            href={item.url}
            className={cn(
              "block py-1 text-muted-foreground transition-colors hover:text-foreground",
              active === item.url.slice(1) && "text-brand hover:text-brand",
            )}
          >
            {item.title}
          </TOCItem>
        </li>
      ))}
    </ul>
  );
}
