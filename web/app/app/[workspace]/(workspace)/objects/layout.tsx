import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// A workspace's objects, and each object's own page: workspace pages, as wide as a table of records reads well, and
// with toasts for what a form or a row's action did, mounted here once.
export default function ObjectsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-5xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
