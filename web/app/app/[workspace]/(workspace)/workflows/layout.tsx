import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// A workspace's workflows, the form for a new one, and each run's page: with toasts for what a row's action did,
// mounted here once.
export default function WorkflowsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-5xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
