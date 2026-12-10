import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The Field service app's jobs, and each job's own page: workspace pages, in the app's own group, as wide as a list
// reads well, and with toasts for what a change did, mounted here once. The dispatch board is as wide as the page
// (dispatch/layout.tsx).
export default function JobsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
