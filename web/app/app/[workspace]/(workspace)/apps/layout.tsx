import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

// What else reaches the workspace: the apps its members have let in, and, later, those installed on it. A workspace
// page, in the workspace's sidebar and header. As wide as a list reads well, and with toasts for what a row's actions
// did, mounted here once.
export default function AppsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>{children}</Toaster>
    </div>
  );
}
