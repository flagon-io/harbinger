import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The Field service app's dispatch board: a workspace page, in the app's own group, as wide as the page for the day's
// board beside the jobs waiting for a visit, and with toasts for what a drop did, mounted here once.
export default function DispatchLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
