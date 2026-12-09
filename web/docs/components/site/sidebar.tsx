"use client";

import type * as PageTree from "fumadocs-core/page-tree";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { cn } from "@harbinger/ui/lib/utils";

import { useShareMenuPages } from "./menu-pages";

// A section's pages: its folders as groups, each under its name, and its pages as links. The current page is the
// brand's color on a tint of it (Design system > Baselines).
export function SidebarNav({ nodes, onNavigate }: { nodes: PageTree.Node[]; onNavigate?: () => void }) {
  const pathname = usePathname();
  return (
    <nav aria-label="Pages" className="flex flex-col gap-6 text-sm">
      <Group nodes={nodes} pathname={pathname} onNavigate={onNavigate} />
    </nav>
  );
}

// A page's sidebar, at its left from md up, and handed to the phone's menu (menu-pages.ts) so it lists the same pages.
export function PageSidebar({ section, nodes }: { section: string; nodes: PageTree.Node[] }) {
  useShareMenuPages(section, nodes);
  return <SidebarNav nodes={nodes} />;
}

function Group({ nodes, pathname, onNavigate }: { nodes: PageTree.Node[]; pathname: string; onNavigate?: () => void }) {
  // A heading (a separator's, or a folder's) opens a new run of pages, so its item takes the space above it, except at
  // the top of the list. On the item, not the heading: the heading is always its item's first child.
  const items: { key: string; heading: boolean; content: ReactNode }[] = [];
  for (const node of nodes) {
    if (node.type === "page") {
      items.push({
        key: node.url,
        heading: false,
        content: <PageLink node={node} current={node.url === pathname} onNavigate={onNavigate} />,
      });
    } else if (node.type === "separator") {
      items.push({
        key: node.$id ?? String(node.name),
        heading: true,
        content: <p className="px-3 pb-1 font-semibold text-foreground">{node.name}</p>,
      });
    } else {
      items.push({
        key: node.$id ?? String(node.name),
        heading: true,
        content: (
          <div className="flex flex-col">
            <p className="px-3 pb-1 font-semibold text-foreground">{node.name}</p>
            {node.index && <PageLink node={node.index} current={node.index.url === pathname} onNavigate={onNavigate} />}
            <Group nodes={node.children} pathname={pathname} onNavigate={onNavigate} />
          </div>
        ),
      });
    }
  }
  return (
    <ul className="flex flex-col gap-0.5">
      {items.map((item) => (
        <li key={item.key} className={cn(item.heading && "mt-4 first:mt-0")}>
          {item.content}
        </li>
      ))}
    </ul>
  );
}

function PageLink({ node, current, onNavigate }: { node: PageTree.Item; current: boolean; onNavigate?: () => void }) {
  return (
    <Link
      href={node.url}
      onClick={onNavigate}
      aria-current={current ? "page" : undefined}
      className={cn(
        "flex min-h-11 items-center rounded-lg px-3 py-1.5 text-muted-foreground transition-colors hover:text-foreground md:min-h-9",
        current && "bg-brand-tint text-brand hover:text-brand",
      )}
    >
      {node.name}
    </Link>
  );
}
