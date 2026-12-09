"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { cn } from "@harbinger/ui/lib/utils";

import { isCurrentPage } from "@/lib/current-page";

// One of the header's links (a ghost button, its look passed in as className), marked as the page you're on when it is
// that page or heads its section (isCurrentPage): aria-current="page", the label in the text's own color, and a 2px bar
// of the brand's color under it, Acid being the brand's color for what's current. The bar is drawn over the button's
// padding, so marking a link moves nothing. The only part of the header that runs in the browser: it needs the path.
export function NavLink({ href, className, children }: { href: string; className?: string; children: ReactNode }) {
  const current = isCurrentPage(usePathname(), href);
  return (
    <Link
      href={href}
      aria-current={current ? "page" : undefined}
      className={cn(
        className,
        "relative",
        current && "text-foreground after:absolute after:inset-x-2.5 after:bottom-1 after:h-0.5 after:bg-brand",
      )}
    >
      {children}
    </Link>
  );
}
