"use client";

import type { ReactNode } from "react";

import { Separator } from "@harbinger/ui/components/ui/separator";
import { SidebarTrigger } from "@harbinger/ui/components/ui/sidebar";
import { tapSize } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";

// The page's header, inside the inset, the same in a workspace, its settings and yours: on a phone the button that
// opens the sidebar's sheet, then where you are (children, the breadcrumbs), and at the far end, always, your account
// (AccountButton, streamed in). On a desktop the sidebar collapses from its foot (CollapseButton). The breadcrumbs
// shrink and cut short before the account or the sidebar's button ever move, so neither is pushed off a phone's row.
// actions, before the account, are the page's own: a workspace's Search and Ask.
export function PageBar({
  account,
  actions,
  children,
}: {
  account: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <header className="flex h-header-row shrink-0 items-center gap-2 border-b px-4 md:px-6">
      <SidebarTrigger className={cn("-ms-2.5 md:hidden", tapSize)} />
      <Separator orientation="vertical" className="me-1 md:hidden data-vertical:h-4 data-vertical:self-center" />
      <div className="flex min-w-0 flex-1">{children}</div>
      <div className="flex shrink-0 items-center">
        {actions}
        {account}
      </div>
    </header>
  );
}
