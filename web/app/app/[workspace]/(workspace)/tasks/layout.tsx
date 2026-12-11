import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// The signed-in member's own tasks and mentions: a workspace page, beside the Overview, as wide as a list reads well,
// with toasts for what a change did, mounted here once.
export default function MyTasksLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-3xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
