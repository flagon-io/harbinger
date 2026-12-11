import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The application records, and each record's own page: workspace pages, as wide as a list reads well, with toasts for
// what a correction did, mounted here once.
export default function ApplicationRecordsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
