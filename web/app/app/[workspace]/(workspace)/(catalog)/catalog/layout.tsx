import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// A workspace's catalog, and each item's own page: workspace pages, among its operations, as wide as a list reads
// well, and with toasts for what a change did, mounted here once.
export default function CatalogLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
