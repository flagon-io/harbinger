import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// Sales: the pipeline's board, as wide as the page, so its stages sit side by side, and the deals' pages; with toasts
// for what a change did, mounted here once.
export default function SalesLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
