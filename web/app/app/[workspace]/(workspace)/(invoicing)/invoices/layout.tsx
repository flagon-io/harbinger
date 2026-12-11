import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The workspace's invoices, each one's page with its lines, payments and credits, and the form that makes one:
// workspace pages, in the Invoicing group, wide enough for the list's columns, with toasts for what a change did,
// mounted here once.
export default function InvoicesLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-6xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
