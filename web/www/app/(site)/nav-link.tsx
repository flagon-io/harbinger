"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { cn } from "@harbinger/ui/lib/utils";

import { isCurrentPage } from "@/lib/current-page";

// One of the header's links (a ghost button, its look passed in as className), marked as the page you're on when it is
// that page or heads its section (isCurrentPage): aria-current="page", drawn as a ghost button held in its hover state
// (the muted surface, the text's own color). The only part of the header that runs in the browser: it needs the path.
export function NavLink({ href, className, children }: { href: string; className?: string; children: ReactNode }) {
  const current = isCurrentPage(usePathname(), href);
  return (
    <Link
      href={href}
      aria-current={current ? "page" : undefined}
      className={cn(className, current && "bg-muted text-foreground")}
    >
      {children}
    </Link>
  );
}
